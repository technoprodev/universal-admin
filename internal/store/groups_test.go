package store_test

import (
	"encoding/json"
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/technoprodev/universal-admin/internal/store"
)

func num(v any) float64 {
	f, _ := strconv.ParseFloat(fmt.Sprint(v), 64)
	return f
}

func TestCountsPerChoice(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		c, err := s.Counts(ctx, "customers", store.ListParams{})
		if err != nil {
			t.Fatal(err)
		}
		if fmt.Sprint(c["status"]) != "[{active 2} {banned 1}]" {
			t.Errorf("status: %v", c["status"])
		}
		if fmt.Sprint(c["vip"]) != "[{false 2} {true 1}]" {
			t.Errorf("vip: %v", c["vip"])
		}
		if len(c["outlet_id"]) != 3 {
			t.Errorf("outlet, with no outlet as a choice too: %v", c["outlet_id"])
		}
		if _, ok := c["email"]; ok {
			t.Error("text columns have no choices to count")
		}
		// A column leaves its own filter out; the others count within it.
		c, err = s.Counts(ctx, "customers", store.ListParams{Filters: map[string]json.RawMessage{"status": json.RawMessage(`["active"]`)}})
		if err != nil {
			t.Fatal(err)
		}
		if fmt.Sprint(c["status"]) != "[{active 2} {banned 1}]" || fmt.Sprint(c["vip"]) != "[{false 1} {true 1}]" {
			t.Errorf("within active: status %v vip %v", c["status"], c["vip"])
		}
	})
}

func TestFilterAcrossLinks(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		r, err := s.List(ctx, "orders", store.ListParams{Filters: map[string]json.RawMessage{"outlets.city": json.RawMessage(`["Jakarta"]`)}})
		if err != nil {
			t.Fatal(err)
		}
		if r.Total != 2 || fmt.Sprint(r.Rows[0].ID, r.Rows[1].ID) != "2 1" {
			t.Errorf("orders of Jakarta's customers: %+v", r)
		}
		if _, err := s.List(ctx, "orders", store.ListParams{Filters: map[string]json.RawMessage{"planets.name": json.RawMessage(`["x"]`)}}); err == nil {
			t.Error("a path to nowhere is refused")
		}
	})
}

// The query the Setup page shows for a view runs, on every engine, and
// gives the view's columns under their labels.
func TestViewSQLRuns(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		for _, v := range s.Model.Views {
			sql := s.ViewSQL(v)
			if sql == "" {
				t.Fatalf("%s: no SQL", v.Name)
			}
			r, err := s.Query(ctx, sql, store.QueryOptions{Timeout: 10 * time.Second})
			if err != nil {
				t.Fatalf("%s: %v\n%s", v.Name, err, sql)
			}
			want := len(v.Columns)
			if v.GroupBy != nil {
				want++
			}
			if len(r.Columns) != want || r.Columns[len(r.Columns)-1] != v.Columns[len(v.Columns)-1].Label {
				t.Errorf("%s: columns %v\n%s", v.Name, r.Columns, sql)
			}
		}
	})
}

func TestGroupedView(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		r, err := s.ViewList(ctx, "by_city", store.ListParams{})
		if err != nil {
			t.Fatal(err)
		}
		if r.Total != 2 || len(r.Rows) != 2 {
			t.Fatalf("two cities: %+v", r)
		}
		j, b := r.Rows[0].Values, r.Rows[1].Values
		if j["outlets.city"] != "Jakarta" || j["count"] != int64(2) || num(j["sum(total)"]) != 120.5 || num(j["avg(total)"]) != 60.25 {
			t.Errorf("Jakarta first, with the most orders: %v", j)
		}
		if b["outlets.city"] != "Bandung" || b["count"] != int64(1) || num(b["sum(total)"]) != 5.25 {
			t.Errorf("Bandung: %v", b)
		}
		r, err = s.ViewList(ctx, "by_city", store.ListParams{Sort: &store.SortParam{Column: "sum(total)"}})
		if err != nil || r.Rows[0].Values["outlets.city"] != "Bandung" {
			t.Errorf("sorted by the sum, smallest first: %+v %v", r, err)
		}
		r, err = s.ViewList(ctx, "by_city", store.ListParams{Search: "band"})
		if err != nil || r.Total != 1 {
			t.Errorf("search the group: %+v %v", r, err)
		}
		// Grouped by a link: each group is named after the row it points at.
		r, err = s.ViewList(ctx, "by_customer", store.ListParams{})
		if err != nil {
			t.Fatal(err)
		}
		if r.Rows[0].Labels["customer_id"] != "ana@x.com" || r.Rows[0].Values["count"] != int64(2) || num(r.Rows[0].Values["max(total)"]) != 100.5 {
			t.Errorf("by customer: %+v", r.Rows)
		}
	})
}

func TestRelatedCounts(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		c, err := s.RelatedCounts(ctx, "customers", "1")
		if err != nil {
			t.Fatal(err)
		}
		if c["orders.customer_id"] != 2 || c["customer_tags.customer_id"] != 2 {
			t.Errorf("ana: %v", c)
		}
		if _, err := s.RelatedCounts(ctx, "customers", "x"); err == nil {
			t.Error("an id that isn't a number")
		}
	})
}

// A table changed under a running admin (a migration) keeps working: the
// database doesn't reuse a plan made for the old table.
func TestTableChangedUnderARunningAdmin(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		if _, err := s.List(ctx, "outlets", store.ListParams{}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Query(ctx, "SELECT 1", store.QueryOptions{Write: true, AllowChanges: true, Timeout: 10 * time.Second}); err != nil {
			t.Fatal(err)
		}
		alter := map[string]string{"sqlite": "ALTER TABLE outlets ADD COLUMN extra INTEGER", "mysql": "ALTER TABLE outlets MODIFY name TEXT NOT NULL", "postgres": "ALTER TABLE outlets ALTER COLUMN name TYPE TEXT"}[s.Driver()]
		if _, err := s.Query(ctx, alter, store.QueryOptions{Write: true, AllowChanges: true, Timeout: 10 * time.Second}); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 3; i++ { // every pooled connection
			if _, err := s.List(ctx, "outlets", store.ListParams{}); err != nil {
				t.Fatalf("after the table changed: %v", err)
			}
		}
	})
}
