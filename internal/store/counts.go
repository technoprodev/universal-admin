package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/technoprodev/universal-admin/internal/db"
	"github.com/technoprodev/universal-admin/internal/model"
)

// Count is how many rows have one value.
type Count struct {
	Value any   `json:"value"`
	Count int64 `json:"count"`
}

// CountRows and CountTime bound the counting of one column.
const (
	CountRows = 100
	CountTime = 3 * time.Second
)

// Counts says how many rows each choice of each choice column has, for the
// list as it is filtered now. A column leaves its own filter out, so the
// numbers say what ticking a choice would give. A column whose counting
// takes too long on a big table is left out instead of holding up the rest.
func (s *Store) Counts(ctx context.Context, name string, p ListParams) (map[string][]Count, error) {
	t, _, err := s.table(name)
	if err != nil {
		return nil, err
	}
	if !t.Permissions.Read {
		return nil, ErrForbidden
	}
	sel := s.selection(t)
	out := map[string][]Count{}
	for _, c := range t.Columns {
		if c.Filter != "in" && !(c.Filter == "equals" && c.Type == "bool") {
			continue
		}
		others := p
		others.Filters = map[string]json.RawMessage{}
		for k, v := range p.Filters {
			if k != c.Name {
				others.Filters[k] = v
			}
		}
		where := s.db.NewQuery()
		if err := s.writeWhere(where, t, sel, others); err != nil {
			return nil, err
		}
		q := s.db.NewQuery().Write("SELECT b.", s.db.Quote(c.Name), ", COUNT(*)")
		s.writeFrom(q, t, sel)
		q.Args = where.Args
		if where.SQL() != "" {
			q.Write(" WHERE ", where.SQL())
		}
		q.Write(" GROUP BY b.", s.db.Quote(c.Name), " ORDER BY COUNT(*) DESC, b.", s.db.Quote(c.Name), " LIMIT ", itoa(CountRows))
		counts, err := s.countRows(ctx, q, t, c)
		if errors.Is(err, context.DeadlineExceeded) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out[c.Name] = counts
	}
	return out, nil
}

func (s *Store) countRows(ctx context.Context, q *db.Query, t *model.Table, c *model.Column) ([]Count, error) {
	ctx, cancel := context.WithTimeout(ctx, CountTime)
	defer cancel()
	rows, err := s.db.SQL.QueryContext(ctx, q.SQL(), q.Args...)
	if err != nil {
		if ctx.Err() != nil {
			return nil, context.DeadlineExceeded
		}
		return nil, s.dbError(err)
	}
	defer rows.Close()
	out := []Count{}
	kind := s.kind(t.Name, c.Name)
	for rows.Next() {
		var v any
		var n int64
		if err := rows.Scan(&v, &n); err != nil {
			return nil, s.dbError(err)
		}
		out = append(out, Count{Value: readValue(kind, v), Count: n})
	}
	if err := rows.Err(); err != nil {
		if ctx.Err() != nil {
			return nil, context.DeadlineExceeded
		}
		return nil, s.dbError(err)
	}
	return out, nil
}

// writePathFilter keeps the rows whose chain of links reaches one of the
// values: for outlets.city on orders, customer_id IN (SELECT id FROM
// customers WHERE outlet_id IN (SELECT id FROM outlets WHERE city IN (...))).
func (s *Store) writePathFilter(q *db.Query, t *model.Table, name string, raw json.RawMessage, and func()) error {
	vc, err := model.ColumnPath(s.Model, t, name)
	if err != nil {
		return invalid("filters: %v", err)
	}
	v, err := decodeAny(raw)
	list, ok := v.([]any)
	if err != nil || !ok {
		return invalid("filters.%s: expected a list", name)
	}
	if len(list) == 0 {
		return nil
	}
	kind := s.kind(vc.Table, vc.Column)
	var vals []any
	wantNull := false
	for _, item := range list {
		if item == nil {
			wantNull = true
			continue
		}
		wv, err := writeValue(kind, item)
		if err != nil {
			return invalid("filters.%s %v", name, err)
		}
		vals = append(vals, wv)
	}
	and()
	alias, cur := "b", t
	for i, step := range vc.Path {
		_, colName, _ := strings.Cut(step, ".")
		c := cur.Column(colName)
		next := s.Model.Table(c.Relation.Table)
		nextAlias := "pf" + itoa(i)
		q.Write(alias, ".", s.db.Quote(colName), " IN (SELECT ", nextAlias, ".", s.db.Quote(c.Relation.Key), " FROM ", s.db.Quote(next.Name), " ", nextAlias, " WHERE ")
		alias, cur = nextAlias, next
	}
	col := alias + "." + s.db.Quote(vc.Column)
	q.Write("(")
	if len(vals) > 0 {
		q.Write(col, " IN (").ArgList(vals).Write(")")
	}
	if wantNull {
		if len(vals) > 0 {
			q.Write(" OR ")
		}
		q.Write(col, " IS NULL")
	}
	q.Write(")", strings.Repeat(")", len(vc.Path)))
	return nil
}

// RelatedCounts says how many rows of each related table point to one row,
// by "table.via": for the counts on a record's tabs, and what a delete would
// touch. A count that's slow, or that the account may not read, is left out.
func (s *Store) RelatedCounts(ctx context.Context, name, id string) (map[string]int64, error) {
	t, _, err := s.table(name)
	if err != nil {
		return nil, err
	}
	if !t.Permissions.Read || t.PrimaryKey == "" {
		return nil, ErrForbidden
	}
	key, err := writeValue(s.kind(t.Name, t.PrimaryKey), id)
	if err != nil {
		return nil, invalid("id: %v", err)
	}
	out := map[string]int64{}
	for _, r := range t.Related {
		child := s.Model.Table(r.Table)
		if child == nil || !child.Permissions.Read {
			continue
		}
		q := s.db.NewQuery().Write("SELECT COUNT(*) FROM ", s.db.Quote(child.Name), " WHERE ", s.db.Quote(r.Via), " = ").Arg(key)
		cctx, cancel := context.WithTimeout(ctx, CountTime)
		var n int64
		err := s.db.SQL.QueryRowContext(cctx, q.SQL(), q.Args...).Scan(&n)
		cancel()
		if err != nil {
			continue // slow, or not allowed: the tab just shows no number
		}
		out[r.Table+"."+r.Via] = n
	}
	return out, nil
}
