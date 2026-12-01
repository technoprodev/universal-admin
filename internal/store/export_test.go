package store_test

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"strings"
	"testing"

	"github.com/technoprodev/universal-admin/internal/store"
)

func TestListCSVIsTheListAsFiltered(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		var b strings.Builder
		p := store.ListParams{
			Sort:    &store.SortParam{Column: "id"},
			Filters: map[string]json.RawMessage{"status": json.RawMessage(`["active"]`)},
		}
		if err := s.ListCSV(context.Background(), "customers", p, &b); err != nil {
			t.Fatal(err)
		}
		lines, err := csv.NewReader(strings.NewReader(b.String())).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		if len(lines) != 3 {
			t.Fatalf("header and the two active customers, got %q", lines)
		}
		head := strings.Join(lines[0], ",")
		if !strings.HasPrefix(head, "id,email,outlet_id,outlet_id (name)") {
			t.Errorf("header: %s", head)
		}
		if lines[1][1] != "ana@x.com" || lines[2][1] != "cici@x.com" || lines[1][2] != "1" || lines[1][3] == "" || lines[2][2] != "" {
			t.Errorf("rows: %q", lines[1:])
		}
	})
}

func TestListCSVOfNothingIsTheHeader(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		var b strings.Builder
		if err := s.ListCSV(context.Background(), "customers", store.ListParams{Search: "nobody-has-this"}, &b); err != nil {
			t.Fatal(err)
		}
		if strings.Count(b.String(), "\n") != 1 || !strings.HasPrefix(b.String(), "id,") {
			t.Errorf("%q", b.String())
		}
	})
}

func TestSearchAcrossTables(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		hits, err := s.Search(context.Background(), "ana@")
		if err != nil {
			t.Fatal(err)
		}
		found := map[string]int{}
		for _, h := range hits {
			found[h.Table] = len(h.Rows)
		}
		// Ana herself, and her orders, found by the name of their link.
		if found["customers"] != 1 || found["orders"] < 1 {
			t.Errorf("hits: %+v", hits)
		}
		for _, h := range hits {
			if h.Table == "orders" && !strings.HasSuffix(h.Rows[0].Match, ": ana@x.com") {
				t.Errorf("an order says where it matched: %+v", h.Rows[0])
			}
		}
		if _, err := s.Search(context.Background(), "  "); err == nil {
			t.Error("an empty search is refused")
		}
	})
}
