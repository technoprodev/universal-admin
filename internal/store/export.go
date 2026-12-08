package store

import (
	"context"
	"encoding/json"

	"github.com/technoprodev/universal-admin/internal/dbschema"
)

// MaxExport is the most rows one download carries.
const MaxExport = 100000

// ListExport writes every row of a table's list, filtered, searched and
// sorted as on screen, to a CSV or Excel sheet. The header is the column
// names, so the file can be imported back; a link also gets its name beside
// it ("team_id (name)").
func (s *Store) ListExport(ctx context.Context, name string, p ListParams, out Sheet) error {
	t, _, err := s.table(name)
	if err != nil {
		return err
	}
	if !t.Permissions.Read {
		return ErrForbidden
	}
	sel := s.selection(t)
	where := s.db.NewQuery()
	if err := s.writeWhere(where, t, sel, p); err != nil {
		return err
	}
	q := s.db.NewQuery()
	s.writeSelect(q, t, sel)
	q.Args = where.Args
	if where.SQL() != "" {
		q.Write(" WHERE ", where.SQL())
	}
	order, err := s.orderBy(t, sel, p.Sort)
	if err != nil {
		return err
	}
	q.Write(s.db.Page(order, MaxExport, 0))
	rows, err := s.db.SQL.QueryContext(ctx, q.SQL(), q.Args...)
	if err != nil {
		return s.dbError(err)
	}
	defer rows.Close()

	var header []any
	for _, c := range t.Columns {
		header = append(header, c.Name)
		if c.Relation != nil {
			header = append(header, c.Name+" (name)")
		}
	}
	n := len(sel.cols) + len(sel.labels)
	vals := make([]any, n)
	ptrs := make([]any, n)
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	started := false
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return s.dbError(err)
		}
		if !started {
			if err := out.Row(header); err != nil {
				return err
			}
			started = true
		}
		line := make([]any, 0, len(header))
		label := 0
		for i, c := range sel.cols {
			line = append(line, cell(s.kind(t.Name, c.Name), vals[i]))
			if c.Relation != nil {
				l := sel.labels[label]
				line = append(line, cell(s.kind(l.rel.Relation.Table, l.rel.Relation.Display), vals[len(sel.cols)+label]))
				label++
			}
		}
		if err := out.Row(line); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return s.dbError(err)
	}
	if !started {
		if err := out.Row(header); err != nil {
			return err
		}
	}
	return out.Close()
}

// cell is one value for a sheet, as the list reads it: a decimal kept
// exact as a json.Number, so Excel gets a number and CSV the same text.
func cell(kind dbschema.Kind, v any) any {
	v = readValue(kind, v)
	if x, ok := v.(string); ok && kind == dbschema.KindDecimal {
		return json.Number(x)
	}
	return v
}
