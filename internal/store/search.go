package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// SearchPerTable is how many matches each table shows in a search across
// every table.
const SearchPerTable = 5

// SearchHit is one table's matches in a search across every table.
type SearchHit struct {
	Table string      `json:"table"`
	Rows  []SearchRow `json:"rows"`
	More  bool        `json:"more"`
}

// SearchRow is one match: the row's key and name, and, when the name
// itself doesn't hold the text, where it was found ("Assignee: Ana Santoso").
type SearchRow struct {
	Value any    `json:"value"`
	Label string `json:"label"`
	Match string `json:"match,omitempty"`
}

// Search looks for text in every table the account may read, the way each
// list's own search does (text columns and the names of links), and returns
// the first few matches of each table that has any. A table the database
// refuses, or one too slow to answer in time, is left out.
func (s *Store) Search(ctx context.Context, text string) ([]SearchHit, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, invalid("type something to search for")
	}
	out := []SearchHit{}
	for _, t := range s.Model.Tables {
		if !t.Permissions.Read || t.PrimaryKey == "" {
			continue
		}
		sel := s.selection(t)
		where := s.db.NewQuery()
		if err := s.writeWhere(where, t, sel, ListParams{Search: text}); err != nil {
			return nil, err
		}
		if where.SQL() == "" {
			continue // nothing in this table can be searched
		}
		// The key, the name, then every searched value, to tell where it matched.
		type searched struct{ label, table, column string }
		var cols []searched
		q := s.db.NewQuery().Write("SELECT b.", s.db.Quote(t.PrimaryKey), ", b.", s.db.Quote(t.Display))
		for _, c := range t.Columns {
			if c.Filter == "contains" {
				q.Write(", b.", s.db.Quote(c.Name))
				cols = append(cols, searched{c.Label, t.Name, c.Name})
			}
		}
		named := map[string]int{} // a link's column -> where its name is in the row
		for _, l := range sel.labels {
			q.Write(", ", l.alias, ".", s.db.Quote(l.rel.Relation.Display))
			named[l.column] = 2 + len(cols)
			cols = append(cols, searched{l.rel.Label, l.rel.Relation.Table, l.rel.Relation.Display})
		}
		s.writeFrom(q, t, sel)
		q.Args = where.Args
		q.Write(" WHERE ", where.SQL(), " ORDER BY b.", s.db.Quote(t.PrimaryKey), " DESC LIMIT ", itoa(SearchPerTable+1))
		rows, err := s.db.SQL.QueryContext(ctx, q.SQL(), q.Args...)
		if err != nil {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(ctx.Err(), context.Canceled) {
				return out, nil
			}
			continue
		}
		hit := SearchHit{Table: t.Name, Rows: []SearchRow{}}
		vals := make([]any, 2+len(cols))
		ptrs := make([]any, len(vals))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		low := strings.ToLower(text)
		for rows.Next() {
			if rows.Scan(ptrs...) != nil {
				break
			}
			r := SearchRow{Value: readValue(s.kind(t.Name, t.PrimaryKey), vals[0]), Label: fmt.Sprint(readValue(s.kind(t.Name, t.Display), vals[1]))}
			// A row with no name of its own is named by what it links.
			if len(t.NameFrom) > 0 {
				var names []string
				for _, n := range t.NameFrom {
					if i, ok := named[n]; ok && vals[i] != nil {
						c := cols[i-2]
						names = append(names, fmt.Sprint(readValue(s.kind(c.table, c.column), vals[i])))
					}
				}
				if len(names) > 0 {
					r.Label = strings.Join(names, " · ")
				}
			}
			if !strings.Contains(strings.ToLower(r.Label), low) {
				for i, c := range cols {
					if v := vals[2+i]; v != nil {
						if val := fmt.Sprint(readValue(s.kind(c.table, c.column), v)); strings.Contains(strings.ToLower(val), low) {
							r.Match = c.label + ": " + shortMatch(val, low)
							break
						}
					}
				}
			}
			hit.Rows = append(hit.Rows, r)
		}
		rows.Close()
		if len(hit.Rows) > SearchPerTable {
			hit.Rows, hit.More = hit.Rows[:SearchPerTable], true
		}
		if len(hit.Rows) > 0 {
			out = append(out, hit)
		}
	}
	return out, nil
}

// shortMatch is the part of a long value around the match.
func shortMatch(text, low string) string {
	r := []rune(text)
	if len(r) <= 80 {
		return text
	}
	at := len([]rune(strings.ToLower(text)[:strings.Index(strings.ToLower(text), low)]))
	start := max(0, at-30)
	end := min(len(r), start+80)
	out := string(r[start:end])
	if start > 0 {
		out = "…" + out
	}
	if end < len(r) {
		out += "…"
	}
	return out
}
