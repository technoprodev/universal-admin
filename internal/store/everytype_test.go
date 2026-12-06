package store_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/technoprodev/universal-admin/internal/model"
	"github.com/technoprodev/universal-admin/internal/store"
	"github.com/technoprodev/universal-admin/internal/testdb"
)

// Two values per kind: written, read back, filtered by, then changed to
// the second; and the edges a careless conversion gets wrong (negative,
// a leap day, midnight, other scripts).
var kindValues = map[string][2]any{
	"string":   {"Rūta 🍵 陈", "plain"},
	"text":     {"line one\nline two", "x"},
	"int":      {json.Number("-42"), json.Number("7")},
	"decimal":  {"-12.5", "0.25"},
	"bool":     {true, false},
	"date":     {"2024-02-29", "1999-12-31"},
	"datetime": {"2026-11-20 18:30:16", "2000-01-01 00:00:00"},
	"time":     {"18:30:16", "00:00:00"},
	"json":     {`{"a": [1, {"b": null}]}`, `[]`},
}

// Columns whose type takes only certain values.
var columnValues = map[string][2]any{
	"a_char":    {"abc", "xyz"},
	"a_uuid":    {"6f1f1c2e-9c3a-4a7b-8e2d-1a2b3c4d5e6f", "00000000-0000-0000-0000-000000000000"},
	"an_inet":   {"192.168.1.10", "::1"},
	"a_cidr":    {"10.0.0.0/8", "2001:db8::/32"},
	"a_macaddr": {"08:00:2b:01:02:03", "ff:ff:ff:ff:ff:ff"},
	"a_tinyint": {json.Number("-128"), json.Number("127")},
	"a_byte":    {json.Number("0"), json.Number("255")}, // SQL Server's tinyint has no sign
	"a_year":    {json.Number("2026"), json.Number("1999")},
	"a_set":     {"red,green", "red"},
	"an_enum":   {"doing", "done"},
	"a_money":   {"$19.99", "-$0.50"},
	"a_bit":     {true, false},
	"a_bigint":  {json.Number("9007199254740993"), json.Number("-1")},
}

// same says whether a value came back as written, allowing for the ways a
// database may spell the same thing: 12.5 as 12.5000, JSON with other
// spacing, a time zone added, a fixed-width text padded.
func same(kind string, wrote, got any) bool {
	if fmt.Sprint(wrote) == fmt.Sprint(got) {
		return true
	}
	w, g := fmt.Sprint(wrote), fmt.Sprint(got)
	switch kind {
	case "decimal", "int":
		a, errA := strconv.ParseFloat(strings.TrimLeft(w, "$"), 64)
		b, errB := strconv.ParseFloat(strings.NewReplacer("$", "", ",", "").Replace(g), 64)
		return errA == nil && errB == nil && a == b
	case "json":
		var a, b any
		return json.Unmarshal([]byte(w), &a) == nil && json.Unmarshal([]byte(g), &b) == nil && reflect.DeepEqual(a, b)
	case "time":
		return strings.HasPrefix(g, w) // a time zone may follow
	}
	return strings.TrimRight(g, " ") == w
}

func valuesFor(c *model.Column) ([2]any, bool) {
	if v, ok := columnValues[c.Name]; ok {
		return v, true
	}
	v, ok := kindValues[c.Type]
	return v, ok
}

// Every type the admin reads goes the whole way on every engine: created,
// read back, found by its filter, changed, and cleared.
func TestEveryTypeRoundTrips(t *testing.T) {
	for _, e := range testdb.Engines(t) {
		t.Run(e.Name, func(t *testing.T) {
			d := testdb.Open(t, e)
			for _, q := range testdb.EveryType[e.Name] {
				if _, err := d.SQL.ExecContext(ctx, q); err != nil {
					t.Fatal(q, err)
				}
			}
			t.Cleanup(func() {
				for _, q := range testdb.EveryTypeDrop[e.Name] {
					d.SQL.ExecContext(ctx, q)
				}
			})
			schema, err := d.Schema(ctx)
			if err != nil {
				t.Fatal(err)
			}
			m, err := model.Resolve(nil, schema)
			if err != nil {
				t.Fatal(err)
			}
			s := store.New(d, schema, m)
			table := m.Table("kitchen_sink")

			first, second := map[string]any{}, map[string]any{}
			var cols []*model.Column
			for _, c := range table.Columns {
				if c.Readonly || c.Name == table.PrimaryKey {
					continue
				}
				v, ok := valuesFor(c)
				if !ok {
					t.Errorf("%s (%s, %s): no test values for this kind", c.Name, c.Type, schema.Table("kitchen_sink").Column(c.Name).SQLType)
					continue
				}
				cols = append(cols, c)
				first[c.Name], second[c.Name] = v[0], v[1]
			}

			row, err := s.Create(ctx, "kitchen_sink", first)
			if err != nil {
				t.Fatalf("create: %v", err)
			}
			got, err := s.Get(ctx, "kitchen_sink", row.ID)
			if err != nil {
				t.Fatal(err)
			}
			for _, c := range cols {
				if !same(c.Type, first[c.Name], got.Values[c.Name]) {
					t.Errorf("%s (%s): wrote %v, read %v", c.Name, c.Type, first[c.Name], got.Values[c.Name])
				}
			}

			// Each column's own filter finds the row by the value it holds.
			for _, c := range cols {
				var f string
				v := got.Values[c.Name]
				raw, _ := json.Marshal(v)
				switch c.Filter {
				case "contains":
					part := []rune(fmt.Sprint(v))
					if len(part) > 3 {
						part = part[:3]
					}
					raw, _ = json.Marshal(string(part))
					f = string(raw)
				case "range":
					f = fmt.Sprintf(`{"min": %s, "max": %s}`, raw, raw)
				case "in":
					f = "[" + string(raw) + "]"
				case "equals":
					f = string(raw)
				default:
					continue
				}
				res, err := s.List(ctx, "kitchen_sink", store.ListParams{Filters: map[string]json.RawMessage{c.Name: json.RawMessage(f)}})
				if err != nil {
					t.Errorf("%s (%s) filter %s %s: %v", c.Name, c.Type, c.Filter, f, err)
					continue
				}
				if res.Total != 1 {
					t.Errorf("%s (%s) filter %s %s: found %d rows", c.Name, c.Type, c.Filter, f, res.Total)
				}
			}

			if _, err := s.Update(ctx, "kitchen_sink", row.ID, second); err != nil {
				t.Fatalf("change: %v", err)
			}
			got, _ = s.Get(ctx, "kitchen_sink", row.ID)
			for _, c := range cols {
				if !same(c.Type, second[c.Name], got.Values[c.Name]) {
					t.Errorf("%s (%s): changed to %v, read %v", c.Name, c.Type, second[c.Name], got.Values[c.Name])
				}
			}

			empty := map[string]any{}
			for _, c := range cols {
				empty[c.Name] = nil
			}
			if _, err := s.Update(ctx, "kitchen_sink", row.ID, empty); err != nil {
				t.Fatalf("clear: %v", err)
			}
			got, _ = s.Get(ctx, "kitchen_sink", row.ID)
			for _, c := range cols {
				if got.Values[c.Name] != nil {
					t.Errorf("%s (%s): cleared, read %v", c.Name, c.Type, got.Values[c.Name])
				}
			}
		})
	}
}
