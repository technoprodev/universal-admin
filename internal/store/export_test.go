package store_test

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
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
		if err := s.ListExport(context.Background(), "customers", p, store.NewCSV(&b)); err != nil {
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
		if err := s.ListExport(context.Background(), "customers", store.ListParams{Search: "nobody-has-this"}, store.NewCSV(&b)); err != nil {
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

func TestAUniqueColumnStandsInForAMissingKey(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		ctx := context.Background()
		tb := s.Model.Table("settings")
		if tb.PrimaryKey != "name" || !tb.Permissions.Update || !tb.Permissions.Delete {
			t.Fatalf("settings: key %q, permissions %+v", tb.PrimaryKey, tb.Permissions)
		}
		row, err := s.Update(ctx, "settings", "currency", map[string]any{"value": "USD"})
		if err != nil || row.Values["value"] != "USD" || row.ID != "currency" {
			t.Fatalf("update: %+v %v", row, err)
		}
		if err := s.Delete(ctx, "settings", "timezone"); err != nil {
			t.Fatal(err)
		}
		res, _ := s.List(ctx, "settings", store.ListParams{})
		if res.Total != 1 {
			t.Errorf("after delete: %d rows", res.Total)
		}
	})
}

func TestAFileGoesUpAndComesBack(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		ctx := context.Background()
		c := s.Model.Table("outlets").Column("logo")
		if c.Widget != "file" || c.Readonly {
			t.Fatalf("logo: %+v", c)
		}
		png := []byte("\x89PNG\r\n\x1a\n not really a picture")
		row, err := s.SetFile(ctx, "outlets", 1, "logo", png)
		if err != nil || row.Values["logo"] != fmt.Sprintf("(%d bytes)", len(png)) {
			t.Fatalf("set: %+v %v", row, err)
		}
		got, err := s.File(ctx, "outlets", 1, "logo")
		if err != nil || string(got) != string(png) {
			t.Fatalf("get: %q %v", got, err)
		}
		// A form sends the file's size back with everything else: left alone.
		if _, err := s.Update(ctx, "outlets", 1, map[string]any{"name": "Downtown 2", "logo": row.Values["logo"]}); err != nil {
			t.Fatal(err)
		}
		if got, _ := s.File(ctx, "outlets", 1, "logo"); string(got) != string(png) {
			t.Error("saving the form changed the file")
		}
		if _, err := s.SetFile(ctx, "outlets", 1, "logo", nil); err != nil {
			t.Fatal(err)
		}
		if got, _ := s.File(ctx, "outlets", 1, "logo"); got != nil {
			t.Errorf("emptied: %q", got)
		}
		if _, err := s.SetFile(ctx, "outlets", 1, "name", png); err == nil {
			t.Error("a text column isn't a file")
		}
	})
}
