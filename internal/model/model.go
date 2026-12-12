// Package model merges the config with the database's structure into the
// complete description the API serves and the UI renders. Anything the config
// leaves out is filled in here, so an empty config still gives a working admin.
package model

import (
	"errors"
	"fmt"
	"strings"

	"github.com/technoprodev/universal-admin/internal/config"
	"github.com/technoprodev/universal-admin/internal/dbschema"
)

type Model struct {
	Tables []*Table `json:"tables"`
	Views  []*View  `json:"views"`
	// People says the account may manage accounts, so it gets the page of
	// who can do what. Set by whoever opens the database.
	People bool `json:"people"`
	// Processes says the query page shows running queries (the config's
	// processes: true, on an engine that has them). Set by whoever opens
	// the database.
	Processes bool `json:"processes"`
	// HiddenTables says why each table not in Tables is hidden: "config",
	// "only_listed" or "guess". For the Setup page; the app never sees it.
	HiddenTables map[string]string `json:"-"`
}

type Table struct {
	Name        string      `json:"name"`
	Label       string      `json:"label"`
	Comment     string      `json:"comment,omitempty"` // the database's own note on the table
	PrimaryKey  string      `json:"primary_key"`       // the row key: a single-column primary key, or a unique column that cannot be empty; "" when neither
	Display     string      `json:"display"`           // the column that names a row, used by relations pointing here
	Columns     []*Column   `json:"columns"`
	ListColumns []string    `json:"list_columns"`
	Sort        Sort        `json:"sort"`
	Permissions Permissions `json:"permissions"`
	BulkEdit    []string    `json:"bulk_edit"`
	Import      bool        `json:"import"` // rows can be added from a CSV file
	Empty       bool        `json:"empty"`  // every row can be deleted at once
	Related     []Related   `json:"related"`
	// Linking says the table mostly links two others (customer_tags:
	// customer_id, tag_id): people reach it through those, so the sidebar
	// tucks it away.
	Linking bool `json:"linking"`
	// HiddenByDefault marks, in dev mode, a table the guesses would hide
	// (schema_migrations).
	HiddenByDefault bool `json:"hidden_by_default,omitempty"`
	// NameFrom names a row that has no name of its own by what it links
	// ("Kiki Santoso · Brand book 2026" for project_members): the links'
	// names, in this order. Empty when the row has a name (Display).
	NameFrom []string `json:"name_from"`
	// UniqueTogether lists sets of columns no two rows may share all of (a
	// unique index over several columns): a copy keeps them, and says so.
	UniqueTogether [][]string `json:"unique_together,omitempty"`
	// Guessed lists the settings guessed from names, and HiddenColumns why
	// each hidden column is hidden ("config" or "guess"). Setup page only.
	Guessed       []string          `json:"-"`
	HiddenColumns map[string]string `json:"-"`
}

type Column struct {
	// HiddenByDefault marks, in dev mode, a column the guesses would hide
	// (password_digest).
	HiddenByDefault bool `json:"hidden_by_default,omitempty"`
	// Polymorphic names the *_type column beside a polymorphic *_id
	// (commentable_type for commentable_id): its value says which table
	// the id is in.
	Polymorphic string           `json:"polymorphic,omitempty"`
	Name        string           `json:"name"`
	Label       string           `json:"label"`
	Type        string           `json:"type"`
	Widget      string           `json:"widget"`
	Filter      string           `json:"filter"`
	Required    bool             `json:"required"`
	Readonly    bool             `json:"readonly"`
	Nullable    bool             `json:"nullable"`
	Unique      bool             `json:"unique,omitempty"`  // a single-column unique index covers it: no two rows share a value
	Comment     string           `json:"comment,omitempty"` // the database's own note, shown as help
	Options     []config.Option  `json:"options,omitempty"`
	Relation    *config.Relation `json:"relation,omitempty"`
	// Auto is "created" or "updated" for a timestamp the server fills on
	// save; such a column is readonly in forms.
	Auto string `json:"auto,omitempty"`
	// Guessed lists the settings guessed from names. Setup page only.
	Guessed []string `json:"-"`
}

type Sort struct {
	Column string `json:"column"`
	Desc   bool   `json:"desc"`
}

type Permissions struct {
	Create bool `json:"create"`
	Read   bool `json:"read"`
	Update bool `json:"update"`
	Delete bool `json:"delete"`
}

type Related struct {
	Table string `json:"table"`
	Via   string `json:"via"`
	Label string `json:"label"`
}

type View struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	Table string `json:"table"` // one row per row of it, unless grouped
	// GroupBy is the column whose values make the rows of a grouped view;
	// its Columns are then totals over each group.
	GroupBy *ViewColumn  `json:"group_by"`
	Columns []ViewColumn `json:"columns"`
}

// ViewColumn is one column of a view. Path is the chain of relation columns
// from the base table, e.g. orders.customer_id then customers.outlet_id, ending
// at Column in Table.
type ViewColumn struct {
	Key    string   `json:"key"` // as written in the config, e.g. "outlets.city"
	Label  string   `json:"label"`
	Table  string   `json:"table"`
	Column string   `json:"column"`
	Path   []string `json:"path"` // relation columns walked, base first
	Type   string   `json:"type"`
	// Aggregate is count, sum, avg, min or max in a grouped view; Column is
	// "" for count.
	Aggregate string `json:"aggregate,omitempty"`
}

func (m *Model) Table(name string) *Table {
	for _, t := range m.Tables {
		if t.Name == name {
			return t
		}
	}
	return nil
}

func (t *Table) Column(name string) *Column {
	for _, c := range t.Columns {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// Resolve builds the model of one database from its settings. It reports
// every problem at once, naming the table and column, so a typo is fixed in
// one pass.
func Resolve(cfg *config.Database, s *dbschema.Schema) (*Model, error) {
	return resolveModel(cfg, s, false)
}

// ResolveFor builds the model for one database account, which may see only
// part of the database: config about tables and columns it can't see is
// left out instead of failing (the payroll table, for staff who log in).
func ResolveFor(cfg *config.Database, s *dbschema.Schema) (*Model, error) {
	return resolveModel(cfg, s, true)
}

func resolveModel(cfg *config.Database, s *dbschema.Schema, partial bool) (*Model, error) {
	if cfg == nil {
		cfg = &config.Database{}
	}
	r := &resolver{cfg: cfg, s: s, partial: partial}
	m := r.run()
	if len(r.errs) > 0 {
		return nil, errors.Join(r.errs...)
	}
	return m, nil
}

type resolver struct {
	cfg  *config.Database
	s    *dbschema.Schema
	errs []error
	// visible holds the tables that end up in the model; relations to any
	// other table fall back to a plain value.
	visible map[string]bool
	hidden  map[string]string
	partial bool // see ResolveFor
}

func (r *resolver) fail(format string, a ...any) {
	r.errs = append(r.errs, fmt.Errorf(format, a...))
}

// missing reports config that names a table or column the database doesn't
// have. For an account that sees only part of the database, it isn't an
// error: that part is simply left out.
func (r *resolver) missing(format string, a ...any) {
	if !r.partial {
		r.fail(format, a...)
	}
}

func (r *resolver) run() *Model {
	// Empty lists are [] rather than null in JSON, so the UI needs no checks.
	m := &Model{Tables: []*Table{}, Views: []*View{}, HiddenTables: map[string]string{}}
	r.hidden = m.HiddenTables

	order := r.tableOrder()
	r.visible = map[string]bool{}
	for _, name := range order {
		r.visible[name] = true
	}
	for _, name := range order {
		m.Tables = append(m.Tables, r.table(r.s.Table(name)))
	}
	// Related lists need every table resolved first, since they point both ways.
	for _, t := range m.Tables {
		if t.Related = r.related(m, t); t.Related == nil {
			t.Related = []Related{}
		}
		t.Linking = linkingTable(t)
		t.NameFrom = nameFrom(t)
		if tc, _ := r.cfg.Tables.Get(t.Name); r.cfg.ShowAll && (tc == nil || tc.Hidden == nil) && frameworkTable(r.s, t.Name) != "" {
			t.HiddenByDefault = true
		}
	}
	for _, name := range r.cfg.Views.Keys {
		if v := r.view(m, name, r.cfg.Views.Values[name]); v != nil {
			m.Views = append(m.Views, v)
		}
	}
	return m
}

// tableOrder is the config's order, then the database's remaining tables,
// minus hidden ones.
func (r *resolver) tableOrder() []string {
	var out []string
	listed := map[string]bool{}
	for _, name := range r.cfg.Tables.Keys {
		listed[name] = true
		if r.s.Table(name) == nil {
			r.missing("tables.%s: no such table in the database", name)
			continue
		}
		tc := r.cfg.Tables.Values[name]
		switch {
		case tc != nil && tc.Hidden != nil && *tc.Hidden:
			r.hidden[name] = "config"
		case (tc == nil || tc.Hidden == nil) && frameworkTable(r.s, name) != "" && !r.cfg.ShowAll:
			r.hidden[name] = "guess"
		default:
			out = append(out, name)
		}
	}
	for _, t := range r.s.Tables {
		switch {
		case listed[t.Name]:
		case r.cfg.OnlyListed:
			r.hidden[t.Name] = "only_listed"
		case frameworkTable(r.s, t.Name) != "" && !r.cfg.ShowAll:
			r.hidden[t.Name] = "guess"
		default:
			out = append(out, t.Name)
		}
	}
	return out
}

func (r *resolver) tableConfig(name string) *config.Table {
	if t, ok := r.cfg.Tables.Get(name); ok && t != nil {
		return t
	}
	return &config.Table{}
}

func (r *resolver) table(dt *dbschema.Table) *Table {
	tc := r.tableConfig(dt.Name)
	where := "tables." + dt.Name
	t := &Table{
		Name:          dt.Name,
		Label:         tc.Label,
		Comment:       dt.Comment,
		PrimaryKey:    dt.RowKey(),
		Display:       displayColumn(dt),
		Columns:       []*Column{},
		BulkEdit:      []string{},
		HiddenColumns: map[string]string{},
	}
	t.UniqueTogether = uniqueSets(dt)
	if t.Label == "" {
		t.Label = Humanize(dt.Name)
	}

	for _, name := range tc.Columns.Keys {
		if dt.Column(name) == nil {
			r.missing("%s.columns.%s: no such column", where, name)
		}
	}
	for _, dc := range dt.Columns {
		cc, _ := tc.Columns.Get(dc.Name)
		switch {
		case cc != nil && cc.Hidden != nil && *cc.Hidden:
			t.HiddenColumns[dc.Name] = "config"
			continue
		case (cc == nil || cc.Hidden == nil) && secretColumn(dc.Name, dc.Kind) && dc.Name != t.PrimaryKey && !r.cfg.ShowAll:
			t.HiddenColumns[dc.Name] = "guess"
			continue
		}
		if c := r.column(where+".columns."+dc.Name, dt, dc, cc, t.PrimaryKey); c != nil {
			c.HiddenByDefault = r.cfg.ShowAll && (cc == nil || cc.Hidden == nil) && secretColumn(dc.Name, dc.Kind) && dc.Name != t.PrimaryKey
			t.Columns = append(t.Columns, c)
		}
	}
	if t.Column(t.Display) == nil && t.PrimaryKey != "" {
		t.Display = t.PrimaryKey
	}

	t.ListColumns = r.names(where+".list_columns", t, tc.ListColumns)
	if len(tc.ListColumns) == 0 {
		t.ListColumns = []string{}
		for _, c := range t.Columns {
			if c.Type != "text" && c.Type != "json" && c.Type != "binary" {
				t.ListColumns = append(t.ListColumns, c.Name)
			}
		}
		if len(t.ListColumns) > maxListColumns {
			t.ListColumns = guessListColumns(dt, t)
			t.Guessed = append(t.Guessed, "list_columns")
		}
	}

	t.Sort = Sort{Column: t.PrimaryKey, Desc: true}
	if tc.Sort != "" {
		col, desc, _ := config.ParseSort(tc.Sort) // shape already checked by config.Validate
		if t.Column(col) == nil {
			r.missing("%s.sort: no such column %q", where, col)
		} else {
			t.Sort = Sort{Column: col, Desc: desc}
		}
	}

	t.Permissions = permissions(tc.Permissions)
	// Emptying needs no key: it deletes every row, not one.
	t.Empty = (tc.Empty || r.cfg.ShowAll) && t.Permissions.Delete
	if t.PrimaryKey == "" {
		// Without a single key a row can't be addressed, so it can't be edited.
		t.Permissions.Update, t.Permissions.Delete = false, false
	}
	t.Import = (tc.Import || r.cfg.ShowAll) && t.Permissions.Create

	for _, name := range r.names(where+".bulk_edit", t, tc.BulkEdit) {
		c := t.Column(name)
		switch {
		case c.Readonly:
			r.fail("%s.bulk_edit: %s is readonly", where, name)
		case c.Type != "enum" && c.Type != "relation" && c.Type != "bool":
			r.fail("%s.bulk_edit: %s is %s; only enum, relation and bool columns can be bulk edited", where, name, c.Type)
		default:
			t.BulkEdit = append(t.BulkEdit, name)
		}
	}
	// Not in the config: every choice, link and yes/no column the form lets
	// people change can be set on many rows at once. bulk_edit: [] turns it off.
	if tc.BulkEdit == nil {
		for _, c := range t.Columns {
			if bulkable(t, c) {
				t.BulkEdit = append(t.BulkEdit, c.Name)
			}
		}
		if len(t.BulkEdit) > 0 {
			t.Guessed = append(t.Guessed, "bulk_edit")
		}
	}
	return t
}

// bulkable says whether c is a column worth setting on many rows at once
// when the config doesn't say: a choice, a link or a yes/no that people may
// change, never the key, a timestamp or a counter.
func bulkable(t *Table, c *Column) bool {
	return c.Name != t.PrimaryKey && !c.Readonly && c.Auto == "" && (c.Type == "enum" || c.Type == "relation" || c.Type == "bool")
}

func (r *resolver) column(where string, dt *dbschema.Table, dc *dbschema.Column, cc *config.Column, pk string) *Column {
	if cc == nil {
		cc = &config.Column{}
	}
	c := &Column{
		Polymorphic: polymorphicType(dt, dc.Name),
		Name:        dc.Name,
		Label:       cc.Label,
		Type:        cc.Type,
		Nullable:    dc.Nullable,
		Unique:      uniqueColumn(dt, dc.Name),
		Comment:     dc.Comment,
		Readonly:    dc.AutoIncrement || (dc.Name == pk && dc.HasDefault),
		Required:    !dc.Nullable && !dc.HasDefault && !dc.AutoIncrement,
	}
	guess := func(setting string) { c.Guessed = append(c.Guessed, setting) }

	// Timestamps the app fills (Rails, Laravel, Django...): the server fills
	// them on save, so a form neither asks for them nor lets them be typed.
	switch {
	case cc.Auto == "none":
	case cc.Auto != "":
		c.Auto = cc.Auto
	default:
		if c.Auto = autoColumn(dc.Name, dc.Kind); c.Auto != "" {
			guess("auto")
		}
	}
	if c.Auto != "" {
		c.Readonly, c.Required = true, false
	} else if counterColumn(dc.Name, dc.Kind) && cc.Readonly == nil {
		c.Readonly = true
		guess("readonly")
	}
	if cc.Readonly != nil {
		c.Readonly = *cc.Readonly
	}
	if cc.Required != nil {
		c.Required = *cc.Required
	}

	var guessedLink bool
	c.Relation, guessedLink = r.relation(where, dt, dc, cc)
	if guessedLink {
		guess("relation")
	}
	switch {
	case c.Relation != nil:
		c.Type = "relation"
	case c.Type == "relation":
		r.fail("%s: type relation needs a relation: {table: ...}, or a foreign key in the database", where)
		c.Type = string(dc.Kind)
	case c.Type == "":
		c.Type = string(dc.Kind)
	}
	// A text column whose CHECK lists the values it allows is a choice of
	// them, unless the config says otherwise.
	if cc.Type == "" && c.Relation == nil && len(dc.CheckValues) > 0 && (c.Type == "string" || c.Type == "text") {
		c.Type = "enum"
	}
	if c.Label == "" {
		c.Label = Humanize(strings.TrimSuffix(dc.Name, "_id"))
		if c.Relation == nil || c.Label == "" {
			c.Label = Humanize(dc.Name)
		}
	}

	c.Options = cc.Options
	if len(c.Options) == 0 {
		values := dc.EnumValues
		if len(values) == 0 && c.Type == "enum" {
			values = dc.CheckValues
		}
		for _, v := range values {
			c.Options = append(c.Options, config.Option{Value: v, Label: v})
		}
	}
	if len(cc.Options) > 0 && c.Type != "enum" {
		r.fail("%s: options only apply to enum columns (set type: enum)", where)
	}

	c.Widget = cc.Widget
	if c.Widget == "" {
		c.Widget = defaultWidget[c.Type]
	}
	c.Filter = cc.Filter
	if c.Filter == "" {
		c.Filter = defaultFilter[c.Type]
	}
	if c.Type == "binary" {
		// Raw bytes can't be shown or typed into a form: they go up and
		// down as a file, on their own, after the row exists.
		c.Widget, c.Filter, c.Required = "file", "none", false
	}
	return c
}

// relation resolves a column's relation from the config, else from a real
// foreign key, else by its name (user_id points at users). It returns nil
// when the target table isn't shown, so the column shows its raw value
// instead of leaking a hidden table through a join. guessed is true when
// the name was all it had to go on.
func (r *resolver) relation(where string, dt *dbschema.Table, dc *dbschema.Column, cc *config.Column) (rel *config.Relation, guessed bool) {
	var out config.Relation
	switch {
	case cc.Relation != nil:
		out = *cc.Relation
	case cc.Type == "" || cc.Type == "relation":
		if fk := dt.ForeignKey(dc.Name); fk != nil {
			out = config.Relation{Table: fk.RefTable, Key: fk.RefColumn}
		} else if target := guessTarget(r.s, dt, dc); target != "" && cc.Type == "" {
			out = config.Relation{Table: target}
			guessed = true
		} else {
			return nil, false
		}
	default:
		return nil, false // the config set another type on purpose
	}

	// A foreign key the database itself holds can point at a table or column
	// that isn't there (SQLite allows it): the column then shows its raw
	// value. Only the config's own mistakes are reported.
	fromConfig := cc.Relation != nil
	target := r.s.Table(out.Table)
	if target == nil {
		if fromConfig {
			r.missing("%s.relation: no such table %q", where, out.Table)
		}
		return nil, false
	}
	if out.Key == "" {
		out.Key = target.SinglePrimaryKey()
		if out.Key == "" {
			if fromConfig {
				r.fail("%s.relation: %s has no single primary key, so set relation.key", where, out.Table)
			}
			return nil, false
		}
	} else if target.Column(out.Key) == nil {
		if fromConfig {
			r.missing("%s.relation.key: %s has no column %q", where, out.Table, out.Key)
		}
		return nil, false
	}
	if out.Display == "" {
		out.Display = displayColumn(target)
	} else if target.Column(out.Display) == nil {
		r.missing("%s.relation.display: %s has no column %q", where, out.Table, out.Display)
		return nil, false
	}
	if !r.visible[out.Table] {
		return nil, false
	}
	return &out, guessed
}

func (r *resolver) related(m *Model, t *Table) []Related {
	tc := r.tableConfig(t.Name)
	where := "tables." + t.Name + ".related"
	if tc.Related != nil {
		var out []Related
		for i, rc := range tc.Related {
			child := m.Table(rc.Table)
			if child == nil {
				r.missing("%s[%d]: no such table %q (or it is hidden)", where, i, rc.Table)
				continue
			}
			col := child.Column(rc.Via)
			if col == nil {
				r.missing("%s[%d]: %s has no column %q", where, i, rc.Table, rc.Via)
				continue
			}
			label := rc.Label
			if label == "" {
				label = child.Label
			}
			out = append(out, Related{Table: rc.Table, Via: rc.Via, Label: label})
		}
		return out
	}
	if t.PrimaryKey == "" {
		return nil
	}
	var out []Related
	for _, child := range m.Tables {
		for _, c := range child.Columns {
			if c.Relation != nil && c.Relation.Table == t.Name && c.Relation.Key == t.PrimaryKey {
				label := tabLabel(child.Label, t.Label)
				if child.Name != t.Name && countRelationsTo(child, t.Name) > 1 {
					label += " (" + c.Label + ")"
				}
				out = append(out, Related{Table: child.Name, Via: c.Name, Label: label})
			}
		}
	}
	return out
}

func countRelationsTo(t *Table, target string) int {
	n := 0
	for _, c := range t.Columns {
		if c.Relation != nil && c.Relation.Table == target {
			n++
		}
	}
	return n
}

func (r *resolver) view(m *Model, name string, vc *config.View) *View {
	where := "views." + name
	base := m.Table(vc.Table)
	if base == nil {
		r.missing("%s.table: no such table %q (or it is hidden)", where, vc.Table)
		return nil
	}
	v := &View{Name: name, Label: vc.Label, Table: vc.Table, Columns: []ViewColumn{}}
	if v.Label == "" {
		v.Label = Humanize(name)
	}
	if vc.GroupBy != "" {
		g, err := ColumnPath(m, base, vc.GroupBy)
		if err != nil {
			r.missing("%s.group_by: %s", where, err)
			return nil
		}
		v.GroupBy = &g
	}
	for _, key := range vc.Columns {
		fn, arg, isTotal := parseAggregate(key)
		switch {
		case isTotal && v.GroupBy == nil:
			r.fail("%s.columns: %s is a total, for a view with group_by", where, key)
			continue
		case !isTotal && v.GroupBy != nil:
			r.fail("%s.columns: %s: a view with group_by shows totals: count, sum(column), avg(column), min(column) or max(column)", where, key)
			continue
		case fn == "count":
			v.Columns = append(v.Columns, ViewColumn{Key: key, Label: base.Label, Table: base.Name, Path: []string{}, Type: "int", Aggregate: "count"})
			continue
		}
		col := key
		if isTotal {
			col = arg
		}
		vcol, err := ColumnPath(m, base, col)
		if err != nil {
			r.missing("%s.columns: %s", where, err)
			continue
		}
		if isTotal {
			if (fn == "sum" || fn == "avg") && vcol.Type != "int" && vcol.Type != "decimal" {
				r.fail("%s.columns: %s adds up %s, which isn't a number", where, key, col)
				continue
			}
			vcol.Key, vcol.Aggregate = key, fn
			vcol.Label = aggregateWords[fn] + " " + strings.ToLower(vcol.Label)
			if fn == "avg" {
				vcol.Type = "decimal"
			}
		}
		v.Columns = append(v.Columns, vcol)
	}
	return v
}

var aggregateWords = map[string]string{"sum": "Sum of", "avg": "Average", "min": "Lowest", "max": "Highest"}

// parseAggregate reads count, sum(total), avg(outlets.size) and the like.
func parseAggregate(key string) (fn, arg string, ok bool) {
	if key == "count" {
		return "count", "", true
	}
	open := strings.Index(key, "(")
	if open < 0 || !strings.HasSuffix(key, ")") {
		return "", "", false
	}
	fn, arg = key[:open], strings.TrimSpace(key[open+1:len(key)-1])
	if aggregateWords[fn] == "" || arg == "" {
		return "", "", false
	}
	return fn, arg, true
}

// ColumnPath finds "column" on the base table, or "table.column" by walking
// relations out from the base, breadth first, so the shortest path wins.
func ColumnPath(m *Model, base *Table, key string) (ViewColumn, error) {
	tableName, colName, dotted := strings.Cut(key, ".")
	if !dotted {
		tableName, colName = base.Name, key
	}
	type step struct {
		table *Table
		path  []string
	}
	queue := []step{{table: base}}
	seen := map[string]bool{base.Name: true}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur.table.Name == tableName {
			c := cur.table.Column(colName)
			if c == nil {
				return ViewColumn{}, fmt.Errorf("%s has no column %q", tableName, colName)
			}
			label := c.Label
			if len(cur.path) > 0 {
				// Named after the link that reached it: "Outlet city", not
				// "Outlets city", and "Referrer email" apart from "Customer email".
				label = linkLabel(m, cur.path[len(cur.path)-1]) + " " + strings.ToLower(c.Label)
			}
			path := cur.path
			if path == nil {
				path = []string{}
			}
			return ViewColumn{Key: key, Label: label, Table: tableName, Column: colName, Path: path, Type: c.Type}, nil
		}
		for _, c := range cur.table.Columns {
			if c.Relation == nil || seen[c.Relation.Table] {
				continue
			}
			next := m.Table(c.Relation.Table)
			if next == nil {
				continue
			}
			seen[next.Name] = true
			path := append(append([]string{}, cur.path...), cur.table.Name+"."+c.Name)
			queue = append(queue, step{table: next, path: path})
		}
	}
	return ViewColumn{}, fmt.Errorf("%q: %s can't be reached from %s through relations", key, tableName, base.Name)
}

// linkLabel is the label of a relation column given as "table.column".
func linkLabel(m *Model, step string) string {
	tableName, colName, _ := strings.Cut(step, ".")
	if t := m.Table(tableName); t != nil {
		if c := t.Column(colName); c != nil {
			return c.Label
		}
	}
	return Humanize(tableName)
}

// names checks a list of column names against the resolved table.
func (r *resolver) names(where string, t *Table, names []string) []string {
	var out []string
	for _, n := range names {
		if t.Column(n) == nil {
			r.missing("%s: no such column %q (or it is hidden)", where, n)
			continue
		}
		out = append(out, n)
	}
	return out
}

func permissions(p *config.Permissions) Permissions {
	out := Permissions{true, true, true, true}
	if p == nil {
		return out
	}
	set := func(dst *bool, src *bool) {
		if src != nil {
			*dst = *src
		}
	}
	set(&out.Create, p.Create)
	set(&out.Read, p.Read)
	set(&out.Update, p.Update)
	set(&out.Delete, p.Delete)
	return out
}

var defaultWidget = map[string]string{
	"string": "text", "text": "textarea", "int": "number", "decimal": "number",
	"bool": "toggle", "date": "date", "datetime": "datetime", "time": "time",
	"enum": "select", "json": "json", "binary": "none", "relation": "relation",
}

var defaultFilter = map[string]string{
	"string": "contains", "text": "contains", "int": "range", "decimal": "range",
	"bool": "equals", "date": "range", "datetime": "range", "time": "range",
	"enum": "in", "json": "none", "binary": "none", "relation": "in",
}

// nameLike are column names that usually name a row, best first.
var nameLike = []string{"name", "title", "label", "display_name", "full_name", "username", "email", "code", "slug"}

// displayColumn picks the column that best names a row of t.
func displayColumn(t *dbschema.Table) string {
	for _, n := range nameLike {
		if t.Column(n) != nil {
			return n
		}
	}
	pk := t.SinglePrimaryKey()
	// Otherwise a text column that tells rows apart: never a state (every
	// order would read "paid"), never one that can be empty (a note), and a
	// unique one first. A type column names no row either: a polymorphic
	// *_type or Rails' STI "type" holds class names (Outlet::Membership).
	// With none, the row's key: "900" says more than "paid".
	var first string
	for _, c := range t.Columns {
		if c.Kind != dbschema.KindString || c.Nullable || c.Name == pk || t.ForeignKey(c.Name) != nil ||
			c.Name == "type" || polymorphic(t, c.Name) || secretColumn(c.Name, c.Kind) || statusLike(c.Name) {
			continue
		}
		if uniqueColumn(t, c.Name) {
			return c.Name
		}
		if first == "" {
			first = c.Name
		}
	}
	if first != "" {
		return first
	}
	return pk
}

// uniqueSets are the plain-column sets of the table's unique indexes over
// more than one column (not the primary key, not partial ones).
func uniqueSets(t *dbschema.Table) [][]string {
	var out [][]string
	for _, ix := range t.Indexes {
		if !ix.Unique || ix.Primary || ix.Partial || len(ix.Columns) < 2 || strings.Contains(strings.Join(ix.Columns, ""), "(") {
			continue
		}
		out = append(out, append([]string(nil), ix.Columns...))
	}
	return out
}

// uniqueColumn says whether a single-column unique index covers the column.
func uniqueColumn(t *dbschema.Table, name string) bool {
	for _, ix := range t.Indexes {
		if ix.Unique && !ix.Partial && len(ix.Columns) == 1 && ix.Columns[0] == name {
			return true
		}
	}
	return false
}

// Humanize turns a database name into a label: "created_at" -> "Created at",
// "orderItems" -> "Order items".
func Humanize(name string) string {
	var b strings.Builder
	prevLower := false
	for _, r := range name {
		switch {
		case r == '_' || r == '-' || r == ' ':
			if b.Len() > 0 {
				b.WriteByte(' ')
			}
			prevLower = false
			continue
		case r >= 'A' && r <= 'Z' && prevLower:
			b.WriteByte(' ')
		}
		b.WriteRune(r)
		prevLower = r >= 'a' && r <= 'z' || r >= '0' && r <= '9'
	}
	s := strings.Join(strings.Fields(strings.ToLower(b.String())), " ")
	if s == "" {
		return name
	}
	words := strings.Split(s, " ")
	for i, w := range words {
		switch {
		case acronym[w]:
			words[i] = strings.ToUpper(w)
		case spelled[w] != "":
			words[i] = spelled[w]
		}
	}
	s = strings.Join(words, " ")
	return strings.ToUpper(s[:1]) + s[1:]
}

var acronym = map[string]bool{
	"id": true, "url": true, "ip": true, "api": true, "sku": true, "uuid": true, "sso": true, "otp": true, "sms": true,
	"pdf": true, "csv": true, "json": true, "html": true, "vip": true, "faq": true, "seo": true, "utm": true, "gps": true,
	"vat": true, "qr": true, "saml": true, "nps": true, "cta": true, "kpi": true, "os": true, "ui": true,
}

// spelled are words written differently from their letters.
var spelled = map[string]string{"dob": "date of birth", "oauth": "OAuth", "ios": "iOS", "ip_address": "IP address"}
