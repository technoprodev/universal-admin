package store

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strconv"

	"github.com/technoprodev/universal-admin/internal/dbschema"
)

// MaxExport is the most rows one CSV download carries.
const MaxExport = 100000

// ListCSV writes every row of a table's list, filtered, searched and sorted
// as on screen, as CSV. The header is the column names, so the file can be
// imported back; a link also gets its name beside it ("team_id (name)").
func (s *Store) ListCSV(ctx context.Context, name string, p ListParams, w io.Writer) error {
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
	q.Write(order, " LIMIT ", strconv.Itoa(MaxExport))
	rows, err := s.db.SQL.QueryContext(ctx, q.SQL(), q.Args...)
	if err != nil {
		return s.dbError(err)
	}
	defer rows.Close()

	out := csv.NewWriter(w)
	var header []string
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
			out.Write(header)
			started = true
		}
		line := make([]string, 0, len(header))
		label := 0
		for i, c := range sel.cols {
			line = append(line, cell(s.kind(t.Name, c.Name), vals[i]))
			if c.Relation != nil {
				l := sel.labels[label]
				line = append(line, cell(s.kind(l.rel.Relation.Table, l.rel.Relation.Display), vals[len(sel.cols)+label]))
				label++
			}
		}
		out.Write(line)
	}
	if err := rows.Err(); err != nil {
		return s.dbError(err)
	}
	if !started {
		out.Write(header)
	}
	out.Flush()
	return out.Error()
}

// cell is one value as CSV text: JSON as JSON, empty for no value.
func cell(kind dbschema.Kind, v any) string {
	v = readValue(kind, v)
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case map[string]any, []any:
		b, _ := json.Marshal(x)
		return string(b)
	}
	return fmt.Sprint(v)
}
