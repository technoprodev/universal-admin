// Package store reads and writes rows as the model describes them. Every
// table, column and permission is checked here, so no request can reach a
// table or column the model leaves out.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/technoprodev/universal-admin/internal/db"
	"github.com/technoprodev/universal-admin/internal/dbschema"
	"github.com/technoprodev/universal-admin/internal/model"
)

const (
	DefaultPerPage = 50
	MaxPerPage     = 500
	MaxBulk        = 1000
	MaxOptions     = 100
)

var (
	ErrNotFound  = errors.New("not found")
	ErrForbidden = errors.New("not allowed")
	// ErrDenied is the database refusing the logged-in account: it has no
	// right to read or change this table.
	ErrDenied = errors.New("the database account may not do this")
)

// ValidationError is a request the user can fix. Fields maps a column to
// what is wrong with it, for showing next to the input.
type ValidationError struct {
	Message string
	Fields  map[string]string
}

func (e *ValidationError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	keys := make([]string, 0, len(e.Fields))
	for k := range e.Fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = k + " " + e.Fields[k]
	}
	return strings.Join(parts, "; ")
}

func invalid(format string, a ...any) error {
	return &ValidationError{Message: fmt.Sprintf(format, a...)}
}

// ConflictError is a write the database refused because of other rows:
// a duplicate unique value, or rows that still point to the one deleted.
type ConflictError struct {
	Message string
	link    bool   // a foreign key refused it, rather than a unique key
	key     string // for a unique key: what the database calls it ("products.name", "products_name_key")
	rule    bool   // a CHECK refused it
	check   string // for a CHECK: its name, or SQLite's condition when it has none
}

func (e *ConflictError) Error() string { return e.Message }

type Store struct {
	db     *db.DB
	schema *dbschema.Schema
	Model  *model.Model
}

func New(d *db.DB, s *dbschema.Schema, m *model.Model) *Store {
	return &Store{db: d, schema: s, Model: m}
}

// Schema is the database's structure as read at start.
func (s *Store) Schema() *dbschema.Schema { return s.schema }

// Row is one record. Values holds raw column values; Labels holds the
// display text of relation columns ("Downtown" for outlet_id 1).
type Row struct {
	ID     any               `json:"id,omitempty"`
	Values map[string]any    `json:"values"`
	Labels map[string]string `json:"labels,omitempty"`
}

type ListParams struct {
	Page    int                        `json:"page"`
	PerPage int                        `json:"per_page"`
	Sort    *SortParam                 `json:"sort"`
	Search  string                     `json:"search"`
	Filters map[string]json.RawMessage `json:"filters"`
	// Parent narrows the list to rows pointing at one record, for the
	// related lists on a record's page.
	Parent *Parent `json:"parent"`
}

type SortParam struct {
	Column string `json:"column"`
	Desc   bool   `json:"desc"`
}

type Parent struct {
	Column string `json:"column"`
	Value  any    `json:"value"`
}

type ListResult struct {
	Rows    []Row `json:"rows"`
	Total   int64 `json:"total"`
	Page    int   `json:"page"`
	PerPage int   `json:"per_page"`
}

type Option struct {
	Value any    `json:"value"`
	Label string `json:"label"`
}

func (s *Store) table(name string) (*model.Table, *dbschema.Table, error) {
	t := s.Model.Table(name)
	if t == nil {
		return nil, nil, ErrNotFound
	}
	return t, s.schema.Table(name), nil
}

func (s *Store) kind(table, column string) dbschema.Kind {
	if t := s.schema.Table(table); t != nil {
		if c := t.Column(column); c != nil {
			return c.Kind
		}
	}
	return dbschema.KindString
}

// selection is the SELECT part of a table query: the table's columns plus
// one joined label per relation.
type selection struct {
	cols   []*model.Column
	labels []labelJoin
}

type labelJoin struct {
	column string
	alias  string
	rel    *model.Column
}

func (s *Store) selection(t *model.Table) selection {
	sel := selection{cols: t.Columns}
	for _, c := range t.Columns {
		if c.Relation != nil {
			sel.labels = append(sel.labels, labelJoin{column: c.Name, alias: "r" + strconv.Itoa(len(sel.labels)), rel: c})
		}
	}
	return sel
}

func (s *Store) writeSelect(q *db.Query, t *model.Table, sel selection) {
	q.Write("SELECT ")
	for i, c := range sel.cols {
		if i > 0 {
			q.Write(", ")
		}
		q.Write(s.column(t.Name, "b", c.Name))
	}
	for _, l := range sel.labels {
		q.Write(", ", s.column(l.rel.Relation.Table, l.alias, l.rel.Relation.Display))
	}
	s.writeFrom(q, t, sel)
}

// column is a column as a select reads it. A SQL Server GUID
// (uniqueidentifier) arrives as 16 bytes in its own order: read as its
// text, in lowercase as most apps write it.
func (s *Store) column(table, alias, name string) string {
	expr := alias + "." + s.db.Quote(name)
	if s.db.Driver == "sqlserver" {
		if t := s.schema.Table(table); t != nil {
			if c := t.Column(name); c != nil && c.SQLType == "uniqueidentifier" {
				return "LOWER(CONVERT(NVARCHAR(36), " + expr + "))"
			}
		}
	}
	return expr
}

// writeFrom writes the table and its label joins. The joins are many-to-one,
// so they never change how many rows there are.
func (s *Store) writeFrom(q *db.Query, t *model.Table, sel selection) {
	q.Write(" FROM ", s.db.Quote(t.Name), " b")
	for _, l := range sel.labels {
		r := l.rel.Relation
		q.Write(" LEFT JOIN ", s.db.Quote(r.Table), " ", l.alias, " ON ", l.alias, ".", s.db.Quote(r.Key), " = b.", s.db.Quote(l.column))
	}
}

func (s *Store) scanRows(rows *sql.Rows, t *model.Table, sel selection) ([]Row, error) {
	defer rows.Close()
	out := []Row{}
	n := len(sel.cols) + len(sel.labels)
	for rows.Next() {
		vals := make([]any, n)
		ptrs := make([]any, n)
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		r := Row{Values: map[string]any{}}
		for i, c := range sel.cols {
			r.Values[c.Name] = readValue(s.kind(t.Name, c.Name), vals[i])
		}
		for i, l := range sel.labels {
			if v := vals[len(sel.cols)+i]; v != nil {
				if r.Labels == nil {
					r.Labels = map[string]string{}
				}
				r.Labels[l.column] = fmt.Sprint(readValue(s.kind(l.rel.Relation.Table, l.rel.Relation.Display), v))
			}
		}
		if t.PrimaryKey != "" {
			r.ID = r.Values[t.PrimaryKey]
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// List returns one page of a table, filtered, searched and sorted.
func (s *Store) List(ctx context.Context, name string, p ListParams) (*ListResult, error) {
	t, _, err := s.table(name)
	if err != nil {
		return nil, err
	}
	if !t.Permissions.Read {
		return nil, ErrForbidden
	}
	page, perPage, err := pageParams(p)
	if err != nil {
		return nil, err
	}
	sel := s.selection(t)

	where := s.db.NewQuery()
	if err := s.writeWhere(where, t, sel, p); err != nil {
		return nil, err
	}

	count := s.db.NewQuery().Write("SELECT COUNT(*)")
	s.writeFrom(count, t, sel)
	count.Args = where.Args
	if where.SQL() != "" {
		count.Write(" WHERE ", where.SQL())
	}
	var total int64
	if err := s.db.SQL.QueryRowContext(ctx, count.SQL(), count.Args...).Scan(&total); err != nil {
		return nil, s.dbError(err)
	}

	q := s.db.NewQuery()
	s.writeSelect(q, t, sel)
	q.Args = where.Args
	if where.SQL() != "" {
		q.Write(" WHERE ", where.SQL())
	}
	order, err := s.orderBy(t, sel, p.Sort)
	if err != nil {
		return nil, err
	}
	q.Write(s.db.Page(order, perPage, (page-1)*perPage))
	rows, err := s.db.SQL.QueryContext(ctx, q.SQL(), q.Args...)
	if err != nil {
		return nil, s.dbError(err)
	}
	out, err := s.scanRows(rows, t, sel)
	if err != nil {
		return nil, s.dbError(err)
	}
	return &ListResult{Rows: out, Total: total, Page: page, PerPage: perPage}, nil
}

func pageParams(p ListParams) (page, perPage int, err error) {
	page, perPage = p.Page, p.PerPage
	if page < 1 {
		page = 1
	}
	if perPage == 0 {
		perPage = DefaultPerPage
	}
	if perPage < 1 || perPage > MaxPerPage {
		return 0, 0, invalid("per_page must be between 1 and %d", MaxPerPage)
	}
	return page, perPage, nil
}

// writeWhere adds the conditions without the WHERE keyword, joined by AND.
func (s *Store) writeWhere(q *db.Query, t *model.Table, sel selection, p ListParams) error {
	n := 0
	and := func() {
		if n > 0 {
			q.Write(" AND ")
		}
		n++
	}
	col := func(c string) string { return "b." + s.db.Quote(c) }

	if p.Parent != nil {
		c := t.Column(p.Parent.Column)
		if c == nil || c.Relation == nil {
			return invalid("parent: %q is not a relation column", p.Parent.Column)
		}
		v, err := writeValue(s.kind(t.Name, c.Name), p.Parent.Value)
		if err != nil || v == nil {
			return invalid("parent value: %v", err)
		}
		and()
		q.Write(col(c.Name), " = ").Arg(v)
	}

	if search := strings.TrimSpace(p.Search); search != "" {
		var cols []string
		for _, c := range t.Columns {
			if c.Filter == "contains" {
				cols = append(cols, s.asText(col(c.Name)))
			}
		}
		for _, l := range sel.labels {
			cols = append(cols, s.asText(l.alias+"."+s.db.Quote(l.rel.Relation.Display)))
		}
		if len(cols) > 0 {
			and()
			q.Write("(")
			for i, c := range cols {
				if i > 0 {
					q.Write(" OR ")
				}
				q.Write(c, " ", s.db.Like(), " ").Arg("%" + db.EscapeLike(search) + "%").Write(s.db.LikeEscapeClause())
			}
			q.Write(")")
		}
	}

	names := make([]string, 0, len(p.Filters))
	for k := range p.Filters {
		names = append(names, k)
	}
	sort.Strings(names) // stable SQL, easier to read in logs
	for _, name := range names {
		raw := p.Filters[name]
		c := t.Column(name)
		if c == nil && strings.Contains(name, ".") {
			// A column across links (outlets.city), as a grouped view's row
			// opens its group: the rows whose link chain reaches one of the values.
			if err := s.writePathFilter(q, t, name, raw, and); err != nil {
				return err
			}
			continue
		}
		if c == nil {
			return invalid("filters: no column %q", name)
		}
		kind := s.kind(t.Name, c.Name)
		bad := func(want string) error { return invalid("filters.%s: expected %s", name, want) }
		switch c.Filter {
		case "contains":
			var v string
			if json.Unmarshal(raw, &v) != nil {
				return bad("text")
			}
			if v = strings.TrimSpace(v); v != "" {
				and()
				q.Write(s.asText(col(c.Name)), " ", s.db.Like(), " ").Arg("%" + db.EscapeLike(v) + "%").Write(s.db.LikeEscapeClause())
			}
		case "equals":
			v, err := decodeAny(raw)
			if err != nil {
				return bad("a value")
			}
			if v == nil {
				and()
				q.Write(col(c.Name), " IS NULL")
				continue
			}
			wv, err := writeValue(kind, v)
			if err != nil {
				return invalid("filters.%s %v", name, err)
			}
			and()
			q.Write(col(c.Name), " = ").Arg(wv)
		case "range":
			var r struct{ Min, Max any }
			d := json.NewDecoder(strings.NewReader(string(raw)))
			d.UseNumber()
			if d.Decode(&r) != nil {
				return bad(`{"min": ..., "max": ...}`)
			}
			for _, b := range []struct {
				v  any
				op string
			}{{r.Min, " >= "}, {r.Max, " <= "}} {
				wv, err := writeValue(kind, b.v)
				if err != nil {
					return invalid("filters.%s %v", name, err)
				}
				if wv != nil {
					if kind == dbschema.KindDateTime && b.op == " <= " && len(fmt.Sprint(b.v)) == 10 {
						// "to 2024-12-31" means through the end of that day.
						wv = fmt.Sprint(b.v) + " 23:59:59"
					}
					and()
					q.Write(col(c.Name), b.op).Arg(wv)
				}
			}
		case "in":
			v, err := decodeAny(raw)
			list, ok := v.([]any)
			if err != nil || !ok {
				return bad("a list")
			}
			if len(list) == 0 {
				continue
			}
			var vals []any
			wantNull := false
			for _, item := range list {
				if item == nil {
					wantNull = true // "no outlet" is a choice in the filter
					continue
				}
				wv, err := writeValue(kind, item)
				if err != nil {
					return invalid("filters.%s %v", name, err)
				}
				vals = append(vals, wv)
			}
			and()
			q.Write("(")
			if len(vals) > 0 {
				q.Write(col(c.Name), " IN (").ArgList(vals).Write(")")
			}
			if wantNull {
				if len(vals) > 0 {
					q.Write(" OR ")
				}
				q.Write(col(c.Name), " IS NULL")
			}
			q.Write(")")
		default:
			return invalid("filters: %s can't be filtered", name)
		}
	}
	return nil
}

func (s *Store) orderBy(t *model.Table, sel selection, sp *SortParam) (string, error) {
	sortCol, desc := t.Sort.Column, t.Sort.Desc
	if sp != nil && sp.Column != "" {
		if t.Column(sp.Column) == nil {
			return "", invalid("sort: no column %q", sp.Column)
		}
		sortCol, desc = sp.Column, sp.Desc
	}
	if sortCol == "" {
		return "", nil
	}
	expr := "b." + s.db.Quote(sortCol)
	for _, l := range sel.labels {
		if l.column == sortCol {
			expr = l.alias + "." + s.db.Quote(l.rel.Relation.Display) // sort relations by what people read
		}
	}
	dir := " ASC"
	if desc {
		dir = " DESC"
	}
	out := " ORDER BY " + expr + dir
	if t.PrimaryKey != "" && sortCol != t.PrimaryKey {
		out += ", b." + s.db.Quote(t.PrimaryKey) + dir // stable pages when values tie
	}
	return out, nil
}

func decodeAny(raw json.RawMessage) (any, error) {
	d := json.NewDecoder(strings.NewReader(string(raw)))
	d.UseNumber()
	var v any
	err := d.Decode(&v)
	return v, err
}

// key converts an id from a URL to the primary key's kind.
func (s *Store) key(t *model.Table, id any) (any, error) {
	if t.PrimaryKey == "" {
		return nil, ErrForbidden
	}
	v, err := writeValue(s.kind(t.Name, t.PrimaryKey), id)
	if err != nil || v == nil {
		return nil, ErrNotFound
	}
	return v, nil
}

// Get returns one row by primary key.
func (s *Store) Get(ctx context.Context, name string, id any) (*Row, error) {
	t, _, err := s.table(name)
	if err != nil {
		return nil, err
	}
	if !t.Permissions.Read {
		return nil, ErrForbidden
	}
	k, err := s.key(t, id)
	if err != nil {
		return nil, err
	}
	sel := s.selection(t)
	q := s.db.NewQuery()
	s.writeSelect(q, t, sel)
	q.Write(" WHERE b.", s.db.Quote(t.PrimaryKey), " = ").Arg(k)
	rows, err := s.db.SQL.QueryContext(ctx, q.SQL(), q.Args...)
	if err != nil {
		return nil, s.dbError(err)
	}
	out, err := s.scanRows(rows, t, sel)
	if err != nil {
		return nil, s.dbError(err)
	}
	if len(out) == 0 {
		return nil, ErrNotFound
	}
	return &out[0], nil
}

// prepare checks a create or update body and converts its values. Readonly
// columns are dropped quietly, so a form can send back everything it shows.
func (s *Store) prepare(ctx context.Context, t *model.Table, data map[string]any, creating bool) ([]string, []any, error) {
	fields := map[string]string{}
	var cols []string
	var vals []any
	names := make([]string, 0, len(data))
	for k := range data {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, name := range names {
		c := t.Column(name)
		if c == nil {
			fields[name] = "is not a column of " + t.Label
			continue
		}
		if c.Readonly || c.Type == "binary" {
			continue // a file goes up on its own (SetFile)
		}
		v, err := writeValue(s.kind(t.Name, name), data[name])
		if err != nil {
			fields[name] = err.Error()
			continue
		}
		if c.Required && (v == nil || v == "") {
			fields[name] = "is required"
			continue
		}
		if v != nil && c.Type == "enum" && len(c.Options) > 0 && !optionAllowed(c, v) {
			fields[name] = "must be one of the choices"
			continue
		}
		if v != nil && c.Relation != nil {
			ok, err := s.exists(ctx, c.Relation.Table, c.Relation.Key, v)
			if err != nil {
				return nil, nil, err
			}
			if !ok {
				fields[name] = "points to a " + strings.ToLower(s.Model.Table(c.Relation.Table).Label) + " that doesn't exist"
				continue
			}
		}
		cols = append(cols, name)
		vals = append(vals, v)
	}
	if creating {
		for _, c := range t.Columns {
			if _, sent := data[c.Name]; c.Required && !c.Readonly && !sent {
				fields[c.Name] = "is required"
			}
		}
	}
	if len(fields) > 0 {
		return nil, nil, &ValidationError{Fields: fields}
	}
	if len(cols) == 0 && !creating {
		return nil, nil, invalid("nothing to change")
	}
	// Timestamps the app would fill (created_at, updated_at): fill them here,
	// in UTC as Rails and most frameworks store them.
	now := time.Now().UTC()
	for _, c := range t.Columns {
		_, sent := data[c.Name] // readonly: false lets a form set it itself
		if (c.Auto == "updated" || (creating && c.Auto == "created")) && !(sent && !c.Readonly) {
			cols = append(cols, c.Name)
			if s.kind(t.Name, c.Name) == dbschema.KindDate {
				vals = append(vals, now.Format("2006-01-02"))
			} else {
				vals = append(vals, now.Format("2006-01-02 15:04:05"))
			}
		}
	}
	return cols, vals, nil
}

func optionAllowed(c *model.Column, v any) bool {
	for _, o := range c.Options {
		if sameValue(o.Value, v) {
			return true
		}
	}
	return false
}

func (s *Store) exists(ctx context.Context, table, column string, v any) (bool, error) {
	q := s.db.NewQuery().Write("SELECT 1 FROM ", s.db.Quote(table), " WHERE ", s.db.Quote(column), " = ").Arg(v)
	var one int
	err := s.db.SQL.QueryRowContext(ctx, q.SQL(), q.Args...).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, s.dbError(err)
}

// Create inserts a row and returns it as stored.
func (s *Store) Create(ctx context.Context, name string, data map[string]any) (*Row, error) {
	t, dt, err := s.table(name)
	if err != nil {
		return nil, err
	}
	if !t.Permissions.Create {
		return nil, ErrForbidden
	}
	cols, vals, err := s.prepare(ctx, t, data, true)
	if err != nil {
		return nil, err
	}
	if t.PrimaryKey == "" {
		q := s.insert(t, cols, vals, "")
		if _, err := s.db.SQL.ExecContext(ctx, q.SQL(), q.Args...); err != nil {
			return nil, s.writeError(t, dt, cols, vals, err)
		}
		row := Row{Values: map[string]any{}}
		for i, c := range cols {
			row.Values[c] = vals[i]
		}
		return &row, nil
	}

	var id any
	for i, c := range cols {
		if c == t.PrimaryKey {
			id = vals[i]
		}
	}
	switch {
	case id != nil:
		q := s.insert(t, cols, vals, "")
		_, err = s.db.SQL.ExecContext(ctx, q.SQL(), q.Args...)
	case s.db.Driver == "postgres":
		q := s.insert(t, cols, vals, "")
		q.Write(" RETURNING ", s.db.Quote(t.PrimaryKey))
		err = s.db.SQL.QueryRowContext(ctx, q.SQL(), q.Args...).Scan(&id)
	case s.db.Driver == "sqlserver":
		// SQL Server hands back the key it made (an identity, a NEWID())
		// with OUTPUT; there is no "last insert id".
		q := s.insert(t, cols, vals, " OUTPUT "+s.column(t.Name, "INSERTED", t.PrimaryKey))
		err = s.db.SQL.QueryRowContext(ctx, q.SQL(), q.Args...).Scan(&id)
	default:
		q := s.insert(t, cols, vals, "")
		var res sql.Result
		res, err = s.db.SQL.ExecContext(ctx, q.SQL(), q.Args...)
		if err == nil {
			if pk := dt.Column(t.PrimaryKey); pk != nil && pk.AutoIncrement {
				id, err = res.LastInsertId()
			}
		}
	}
	if err != nil {
		return nil, s.writeError(t, dt, cols, vals, err)
	}
	if id == nil {
		return nil, invalid("%s was saved, but its key wasn't sent or generated, so it can't be shown", t.Label)
	}
	return s.Get(ctx, name, readValue(s.kind(t.Name, t.PrimaryKey), id))
}

// insert is the INSERT of one row's prepared columns and values; output is
// SQL Server's OUTPUT clause, which goes before the values, or "".
func (s *Store) insert(t *model.Table, cols []string, vals []any, output string) *db.Query {
	q := s.db.NewQuery().Write("INSERT INTO ", s.db.Quote(t.Name))
	if len(cols) == 0 {
		if s.db.Driver == "mysql" {
			return q.Write(" () VALUES ()")
		}
		return q.Write(output, " DEFAULT VALUES")
	}
	q.Write(" (")
	for i, c := range cols {
		if i > 0 {
			q.Write(", ")
		}
		q.Write(s.db.Quote(c))
	}
	return q.Write(")", output, " VALUES (").ArgList(vals).Write(")")
}

// Update changes the given columns of one row and returns it as stored.
func (s *Store) Update(ctx context.Context, name string, id any, data map[string]any) (*Row, error) {
	t, dt, err := s.table(name)
	if err != nil {
		return nil, err
	}
	if !t.Permissions.Update {
		return nil, ErrForbidden
	}
	k, err := s.key(t, id)
	if err != nil {
		return nil, err
	}
	if ok, err := s.exists(ctx, t.Name, t.PrimaryKey, k); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrNotFound
	}
	cols, vals, err := s.prepare(ctx, t, data, false)
	if err != nil {
		return nil, err
	}
	q := s.db.NewQuery().Write("UPDATE ", s.db.Quote(t.Name), " SET ")
	newKey := k
	for i, c := range cols {
		if i > 0 {
			q.Write(", ")
		}
		q.Write(s.db.Quote(c), " = ").Arg(vals[i])
		if c == t.PrimaryKey {
			newKey = vals[i]
		}
	}
	q.Write(" WHERE ", s.db.Quote(t.PrimaryKey), " = ").Arg(k)
	if _, err := s.db.SQL.ExecContext(ctx, q.SQL(), q.Args...); err != nil {
		return nil, s.writeError(t, dt, cols, vals, err)
	}
	return s.Get(ctx, name, newKey)
}

// Delete removes one row.
func (s *Store) Delete(ctx context.Context, name string, id any) error {
	t, _, err := s.table(name)
	if err != nil {
		return err
	}
	if !t.Permissions.Delete {
		return ErrForbidden
	}
	k, err := s.key(t, id)
	if err != nil {
		return err
	}
	q := s.db.NewQuery().Write("DELETE FROM ", s.db.Quote(t.Name), " WHERE ", s.db.Quote(t.PrimaryKey), " = ").Arg(k)
	res, err := s.db.SQL.ExecContext(ctx, q.SQL(), q.Args...)
	if err != nil {
		return s.deleteError(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) bulkKeys(t *model.Table, ids []any) ([]any, error) {
	if len(ids) == 0 {
		return nil, invalid("select at least one row")
	}
	if len(ids) > MaxBulk {
		return nil, invalid("at most %d rows at once", MaxBulk)
	}
	keys := make([]any, len(ids))
	for i, id := range ids {
		k, err := s.key(t, id)
		if err != nil {
			return nil, invalid("ids[%d] is not a valid key", i)
		}
		keys[i] = k
	}
	return keys, nil
}

// BulkUpdate sets the same values on many rows. Only columns listed under
// bulk_edit can be set this way.
func (s *Store) BulkUpdate(ctx context.Context, name string, ids []any, set map[string]any) (int64, error) {
	t, _, err := s.table(name)
	if err != nil {
		return 0, err
	}
	if !t.Permissions.Update {
		return 0, ErrForbidden
	}
	keys, err := s.bulkKeys(t, ids)
	if err != nil {
		return 0, err
	}
	if len(set) == 0 {
		return 0, invalid("nothing to change")
	}
	for col := range set {
		allowed := false
		for _, b := range t.BulkEdit {
			allowed = allowed || b == col
		}
		if !allowed {
			return 0, &ValidationError{Fields: map[string]string{col: "can't be changed on many rows at once"}}
		}
	}
	cols, vals, err := s.prepare(ctx, t, set, false)
	if err != nil {
		return 0, err
	}
	q := s.db.NewQuery().Write("UPDATE ", s.db.Quote(t.Name), " SET ")
	for i, c := range cols {
		if i > 0 {
			q.Write(", ")
		}
		q.Write(s.db.Quote(c), " = ").Arg(vals[i])
	}
	q.Write(" WHERE ", s.db.Quote(t.PrimaryKey), " IN (").ArgList(keys).Write(")")
	res, err := s.db.SQL.ExecContext(ctx, q.SQL(), q.Args...)
	if err != nil {
		return 0, s.dbError(err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// BulkDelete removes many rows in one statement: all of them or, if the
// database refuses one, none.
func (s *Store) BulkDelete(ctx context.Context, name string, ids []any) (int64, error) {
	t, _, err := s.table(name)
	if err != nil {
		return 0, err
	}
	if !t.Permissions.Delete {
		return 0, ErrForbidden
	}
	keys, err := s.bulkKeys(t, ids)
	if err != nil {
		return 0, err
	}
	q := s.db.NewQuery().Write("DELETE FROM ", s.db.Quote(t.Name), " WHERE ", s.db.Quote(t.PrimaryKey), " IN (").ArgList(keys).Write(")")
	res, err := s.db.SQL.ExecContext(ctx, q.SQL(), q.Args...)
	if err != nil {
		return 0, s.deleteError(err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// Options lists the choices for a relation column: rows of the target table
// matching q, or the rows with the given ids (to label values already set).
// More is true when there are more matches than returned.
func (s *Store) Options(ctx context.Context, table, column, search string, ids []any, limit int) ([]Option, bool, error) {
	t, _, err := s.table(table)
	if err != nil {
		return nil, false, err
	}
	if !t.Permissions.Read {
		return nil, false, ErrForbidden
	}
	c := t.Column(column)
	if c == nil {
		return nil, false, ErrNotFound
	}
	if c.Relation == nil {
		return nil, false, invalid("%s is not a relation column", column)
	}
	if limit <= 0 || limit > MaxOptions {
		limit = MaxOptions
	}
	r := c.Relation
	keyKind := s.kind(r.Table, r.Key)
	q := s.db.NewQuery().Write("SELECT ", s.db.Quote(r.Key), ", ", s.db.Quote(r.Display), " FROM ", s.db.Quote(r.Table))
	switch {
	case ids != nil:
		if len(ids) == 0 {
			return []Option{}, false, nil
		}
		if len(ids) > MaxOptions {
			return nil, false, invalid("at most %d ids at once", MaxOptions)
		}
		keys := make([]any, 0, len(ids))
		for _, id := range ids {
			if k, err := writeValue(keyKind, id); err == nil && k != nil {
				keys = append(keys, k)
			}
		}
		if len(keys) == 0 {
			return []Option{}, false, nil
		}
		q.Write(" WHERE ", s.db.Quote(r.Key), " IN (").ArgList(keys).Write(")")
	case strings.TrimSpace(search) != "":
		like := "%" + db.EscapeLike(strings.TrimSpace(search)) + "%"
		// The name, or the exact key: two rows may share a name.
		q.Write(" WHERE ", s.asText(s.db.Quote(r.Display)), " ", s.db.Like(), " ").Arg(like).Write(s.db.LikeEscapeClause())
		q.Write(" OR ", s.asText(s.db.Quote(r.Key)), " = ").Arg(strings.TrimSpace(search))
	}
	q.Write(s.db.Page(" ORDER BY "+s.db.Quote(r.Display)+", "+s.db.Quote(r.Key), limit+1, 0))
	rows, err := s.db.SQL.QueryContext(ctx, q.SQL(), q.Args...)
	if err != nil {
		return nil, false, s.dbError(err)
	}
	defer rows.Close()
	out := []Option{}
	for rows.Next() {
		var k, label any
		if err := rows.Scan(&k, &label); err != nil {
			return nil, false, s.dbError(err)
		}
		out = append(out, Option{Value: readValue(keyKind, k), Label: fmt.Sprint(readValue(s.kind(r.Table, r.Display), label))})
	}
	if err := rows.Err(); err != nil {
		return nil, false, s.dbError(err)
	}
	more := len(out) > limit
	if more {
		out = out[:limit]
	}
	return out, more, nil
}

// asText lets LIKE work on a column that isn't text, such as a numeric code
// used as a display column, on Postgres, which won't LIKE a number.
func (s *Store) asText(expr string) string {
	switch s.db.Driver {
	case "postgres":
		return expr + "::text"
	case "sqlserver":
		return "CAST(" + expr + " AS NVARCHAR(MAX))"
	}
	return expr
}

// dbError turns the database's refusals into errors the user can act on.
func (s *Store) dbError(err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	low := strings.ToLower(msg)
	switch {
	case db.IsDenied(err):
		return ErrDenied
	case strings.Contains(low, "foreign key") || strings.Contains(low, "reference constraint") || strings.Contains(msg, "SQLSTATE 23503") || strings.Contains(msg, "Error 1451") || strings.Contains(msg, "Error 1452"):
		return &ConflictError{Message: "The database refused this because it would break a link between tables.", link: true}
	case strings.Contains(low, "check constraint") || strings.Contains(msg, "SQLSTATE 23514") || strings.Contains(msg, "Error 3819"):
		return &ConflictError{Message: "The database's rules don't allow this value.", rule: true, check: checkName(msg)}
	case strings.Contains(low, "unique") || strings.Contains(msg, "SQLSTATE 23505") || strings.Contains(msg, "Error 1062"):
		return &ConflictError{Message: "Another row already has this value, and it must be unique.", key: uniqueKey(msg)}
	}
	return err
}

// uniqueKey is the name a unique-key refusal gives the key: SQLite's
// "UNIQUE constraint failed: products.name", Postgres's constraint name
// ("products_name_key"), MySQL's "for key 'products.name'", SQL Server's
// "UNIQUE KEY constraint 'UQ_...'" or "unique index 'ix_...'". "" when none.
func uniqueKey(msg string) string {
	if _, rest, ok := strings.Cut(msg, "UNIQUE constraint failed: "); ok {
		if i := strings.Index(rest, " ("); i >= 0 { // the desktop driver adds the result code: " (2067)"
			rest = rest[:i]
		}
		return strings.TrimSpace(rest)
	}
	for _, mark := range []string{`unique constraint "`, `for key '`, `UNIQUE KEY constraint '`, `unique index '`} {
		if _, rest, ok := strings.Cut(msg, mark); ok {
			if end := strings.IndexAny(rest, `"'`); end > 0 {
				return rest[:end]
			}
		}
	}
	return ""
}

// checkName is what a CHECK refusal calls the check: SQLite's "CHECK
// constraint failed: total > 0" (the name, when it has one), Postgres's
// `violates check constraint "orders_total_check"`, MySQL's "Check
// constraint 'orders_chk_1' is violated", SQL Server's `conflicted with the
// CHECK constraint "ck_total"`. "" when none.
func checkName(msg string) string {
	if _, rest, ok := strings.Cut(msg, "CHECK constraint failed: "); ok {
		if i := strings.LastIndex(rest, " ("); i >= 0 && strings.HasSuffix(rest, ")") && strings.Trim(rest[i+2:len(rest)-1], "0123456789") == "" {
			rest = rest[:i] // the desktop driver adds the result code: " (275)"
		}
		return strings.TrimSpace(rest)
	}
	for _, mark := range []string{`check constraint "`, `CHECK constraint "`, `onstraint '`} {
		if _, rest, ok := strings.Cut(msg, mark); ok {
			if end := strings.IndexAny(rest, `"'`); end > 0 {
				return rest[:end]
			}
		}
	}
	return ""
}

// checkError explains a refused CHECK on the fields its condition names:
// "Not allowed by the database's rule: total > 0". A column with a list of
// choices says them instead.
func checkError(t *model.Table, dt *dbschema.Table, cols []string, name string) error {
	expr := name
	if dt != nil {
		for _, ck := range dt.Checks {
			if ck.Name != "" && strings.EqualFold(ck.Name, name) {
				expr = ck.Expr
			}
		}
	}
	if expr == "" {
		return &ValidationError{Message: "The database's rules don't allow this value."}
	}
	rule := "Not allowed by the database's rule: " + expr
	fields := map[string]string{}
	var first string
	for _, col := range cols {
		if !regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(col) + `\b`).MatchString(expr) {
			continue
		}
		field := rule
		if mc := t.Column(col); mc != nil && len(mc.Options) > 0 {
			values := make([]string, len(mc.Options))
			for i, o := range mc.Options {
				values[i] = o.Label
			}
			field = "Must be one of: " + strings.Join(values, ", ")
		}
		fields[col] = field
		if first == "" {
			first = col
		}
	}
	if len(fields) == 1 {
		label := first
		if mc := t.Column(first); mc != nil && mc.Label != "" {
			label = mc.Label
		}
		return &ValidationError{Message: label + ": " + strings.ToLower(fields[first][:1]) + fields[first][1:], Fields: fields}
	}
	return &ValidationError{Message: rule, Fields: fields}
}

// writeError explains a refused create or change. A unique key the write
// broke is put on its fields: one column gets the value it already has
// ("Another row already has "Banana bread"."), several get the set. The key's
// columns come from the index of that name, else from the refusal (SQLite
// lists them), else from the written column the key's name is made of
// ("products_name_unique").
func (s *Store) writeError(t *model.Table, dt *dbschema.Table, cols []string, vals []any, err error) error {
	err = s.dbError(err)
	var c *ConflictError
	if errors.As(err, &c) && c.rule {
		return checkError(t, dt, cols, c.check)
	}
	if !errors.As(err, &c) || c.link || c.key == "" {
		return err
	}
	set := keyColumns(t, dt, cols, c.key)
	if len(set) == 0 {
		return err
	}
	label := func(col string) string {
		if mc := t.Column(col); mc != nil && mc.Label != "" {
			return mc.Label
		}
		return col
	}
	if len(set) == 1 {
		col := set[0]
		shown := "this value"
		for i, w := range cols {
			if w != col {
				continue
			}
			switch v := vals[i].(type) {
			case string:
				if v != "" && len(v) <= 60 && !strings.ContainsAny(v, "\n\r") {
					shown = `"` + v + `"`
				}
			case nil:
			default:
				shown = fmt.Sprint(v)
			}
		}
		field := "Another row already has " + shown + "."
		return &ValidationError{Message: label(col) + ": a" + field[1:], Fields: map[string]string{col: field}}
	}
	labels := make([]string, len(set))
	for i, col := range set {
		labels[i] = label(col)
	}
	field := "Another row has the same " + andList(labels) + "."
	fields := map[string]string{}
	for _, col := range set {
		fields[col] = field
	}
	return &ValidationError{Message: strings.TrimSuffix(field, ".") + ": change at least one.", Fields: fields}
}

// keyColumns finds the columns of the unique key a refusal names; nil when
// they can't be told.
func keyColumns(t *model.Table, dt *dbschema.Table, cols []string, key string) []string {
	// The index of that name first: MySQL names an unnamed key after its
	// first column ("shelves.aisle" for UNIQUE (aisle, shelf)).
	if dt != nil {
		for _, ix := range dt.Indexes {
			if strings.EqualFold(ix.Name, key) || strings.EqualFold(t.Name+"."+ix.Name, key) {
				return ix.Columns
			}
		}
	}
	if strings.Contains(key, t.Name+".") { // SQLite: "products.a, products.b"
		var out []string
		for _, part := range strings.Split(key, ",") {
			out = append(out, strings.TrimPrefix(strings.TrimSpace(part), t.Name+"."))
		}
		if len(out) > 1 || t.Column(out[0]) != nil {
			return out
		}
	}
	low := strings.ToLower(strings.TrimPrefix(key, t.Name+"."))
	pick := ""
	for _, col := range cols {
		name := strings.ToLower(col)
		if low == name {
			return []string{col}
		}
		if strings.Contains("_"+low+"_", "_"+name+"_") && len(col) > len(pick) {
			pick = col
		}
	}
	if pick == "" {
		return nil
	}
	return []string{pick}
}

// andList joins words as a sentence does: "a", "a and b", "a, b and c".
func andList(words []string) string {
	if len(words) < 2 {
		return strings.Join(words, "")
	}
	return strings.Join(words[:len(words)-1], ", ") + " and " + words[len(words)-1]
}

// deleteError explains a refused delete: rows elsewhere still point here.
func (s *Store) deleteError(err error) error {
	err = s.dbError(err)
	var c *ConflictError
	if errors.As(err, &c) && c.link {
		return &ConflictError{Message: "Other rows still point to this one, so it can't be deleted. Remove or change those first.", link: true}
	}
	return err
}

// Driver is the database kind: sqlite, mysql or postgres.
func (s *Store) Driver() string { return s.db.Driver }

func itoa(n int) string { return strconv.Itoa(n) }
