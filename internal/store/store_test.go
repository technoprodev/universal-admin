package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/technoprodev/universal-admin/internal/config"
	"github.com/technoprodev/universal-admin/internal/model"
	"github.com/technoprodev/universal-admin/internal/store"
	"github.com/technoprodev/universal-admin/internal/testdb"
)

const shopConfig = `
tables:
  customers:
    columns:
      status: {type: enum, options: [active, banned]}
    bulk_edit: [status, outlet_id, vip]
  memberships:
    permissions: {delete: false}
  outlets:
    import: true
    empty: true
  tags:
    empty: true
views:
  sales:
    table: orders
    columns: [id, total, customers.email, outlets.city, customer_id]
  by_city:
    table: orders
    group_by: outlets.city
    columns: [count, sum(total), avg(total)]
  by_customer:
    table: orders
    group_by: customer_id
    columns: [count, max(total)]
`

// each runs fn against a fresh shop on every available engine.
func each(t *testing.T, fn func(t *testing.T, s *store.Store)) {
	for _, e := range testdb.Engines(t) {
		t.Run(e.Name, func(t *testing.T) {
			d := testdb.Open(t, e)
			schema, err := d.Schema(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			var settings config.Database
			if err := yaml.Unmarshal([]byte(shopConfig), &settings); err != nil {
				t.Fatal(err)
			}
			m, err := model.Resolve(&settings, schema)
			if err != nil {
				t.Fatal(err)
			}
			fn(t, store.New(d, schema, m))
		})
	}
}

var ctx = context.Background()

func filters(t *testing.T, js string) map[string]json.RawMessage {
	t.Helper()
	var f map[string]json.RawMessage
	if err := json.Unmarshal([]byte(js), &f); err != nil {
		t.Fatal(err)
	}
	return f
}

func emails(r *store.ListResult) string {
	var out []string
	for _, row := range r.Rows {
		out = append(out, fmt.Sprint(row.Values["email"]))
	}
	return strings.Join(out, ",")
}

func list(t *testing.T, s *store.Store, table string, p store.ListParams) *store.ListResult {
	t.Helper()
	r, err := s.List(ctx, table, p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestListShapesValuesTheSameEverywhere(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		r := list(t, s, "customers", store.ListParams{Sort: &store.SortParam{Column: "id"}})
		if r.Total != 3 || len(r.Rows) != 3 || r.Page != 1 || r.PerPage != 50 {
			t.Fatalf("result: total %d rows %d page %d per %d", r.Total, len(r.Rows), r.Page, r.PerPage)
		}
		ana := r.Rows[0]
		if ana.ID != int64(1) || ana.Values["id"] != int64(1) {
			t.Errorf("id = %#v / %#v", ana.ID, ana.Values["id"])
		}
		if ana.Values["outlet_id"] != int64(1) || ana.Labels["outlet_id"] != "Downtown" || ana.Labels["membership_id"] != "Gold" {
			t.Errorf("relations: values %v labels %v", ana.Values, ana.Labels)
		}
		if ana.Values["vip"] != true || r.Rows[1].Values["vip"] != false {
			t.Errorf("vip = %#v, %#v", ana.Values["vip"], r.Rows[1].Values["vip"])
		}
		if ana.Values["joined_on"] != "2024-01-15" {
			t.Errorf("joined_on = %#v", ana.Values["joined_on"])
		}
		if ana.Values["status"] != "active" {
			t.Errorf("status = %#v", ana.Values["status"])
		}
		cici := r.Rows[2]
		if cici.Values["outlet_id"] != nil || cici.Labels["outlet_id"] != "" {
			t.Errorf("no outlet: %v %v", cici.Values["outlet_id"], cici.Labels)
		}
		orders := list(t, s, "orders", store.ListParams{Sort: &store.SortParam{Column: "id"}})
		if got := orders.Rows[0].Values["total"]; got != "100.50" && got != "100.5" {
			t.Errorf("decimal = %#v", got)
		}
	})
}

func TestDefaultSortIsNewestFirst(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		if got := emails(list(t, s, "customers", store.ListParams{})); got != "cici@x.com,budi@x.com,ana@x.com" {
			t.Errorf("got %s", got)
		}
	})
}

func TestSortByRelationUsesItsLabel(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		r := list(t, s, "customers", store.ListParams{Sort: &store.SortParam{Column: "outlet_id"}, Filters: filters(t, `{"outlet_id": [1, 2]}`)})
		// Airport (budi) sorts before Downtown (ana), though its id is higher.
		if got := emails(r); got != "budi@x.com,ana@x.com" {
			t.Errorf("got %s", got)
		}
	})
}

func TestPaging(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		r := list(t, s, "customers", store.ListParams{Page: 2, PerPage: 2, Sort: &store.SortParam{Column: "id"}})
		if r.Total != 3 || emails(r) != "cici@x.com" {
			t.Errorf("page 2: total %d, %s", r.Total, emails(r))
		}
		if _, err := s.List(ctx, "customers", store.ListParams{PerPage: 9999}); err == nil {
			t.Error("huge per_page should fail")
		}
	})
}

func TestSearchCoversTextAndRelationLabels(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		if got := emails(list(t, s, "customers", store.ListParams{Search: "BUDI"})); got != "budi@x.com" {
			t.Errorf("by email, any case: %s", got)
		}
		if got := emails(list(t, s, "customers", store.ListParams{Search: "airport"})); got != "budi@x.com" {
			t.Errorf("by outlet name: %s", got)
		}
		if got := emails(list(t, s, "customers", store.ListParams{Search: "%"})); got != "" {
			t.Errorf("%% must be searched literally, got %s", got)
		}
	})
}

func TestFilters(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		sortID := &store.SortParam{Column: "id"}
		cases := map[string]string{
			`{"email": "an"}`:                      "ana@x.com",
			`{"status": ["banned"]}`:               "budi@x.com",
			`{"outlet_id": [null]}`:                "cici@x.com",
			`{"outlet_id": [2, null]}`:             "budi@x.com,cici@x.com",
			`{"outlet_id": []}`:                    "ana@x.com,budi@x.com,cici@x.com",
			`{"vip": true}`:                        "ana@x.com",
			`{"vip": false}`:                       "budi@x.com,cici@x.com",
			`{"joined_on": {"min": "2024-02-01"}}`: "budi@x.com,cici@x.com",
			`{"joined_on": {"min": "2024-02-01", "max": "2024-05-01"}}`: "budi@x.com",
			`{"id": {"max": 2}}`:                           "ana@x.com,budi@x.com",
			`{"status": ["active"], "membership_id": [2]}`: "ana@x.com",
		}
		for f, want := range cases {
			if got := emails(list(t, s, "customers", store.ListParams{Filters: filters(t, f), Sort: sortID})); got != want {
				t.Errorf("%s: got %s, want %s", f, got, want)
			}
		}
		for _, bad := range []string{`{"nope": "x"}`, `{"email": 5}`, `{"id": {"min": "abc"}}`, `{"status": "active"}`} {
			_, err := s.List(ctx, "customers", store.ListParams{Filters: filters(t, bad)})
			var ve *store.ValidationError
			if !errors.As(err, &ve) {
				t.Errorf("%s: want a validation error, got %v", bad, err)
			}
		}
	})
}

func TestParentNarrowsToRelatedRows(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		r := list(t, s, "orders", store.ListParams{Parent: &store.Parent{Column: "customer_id", Value: "1"}})
		if r.Total != 2 {
			t.Errorf("ana has 2 orders, got %d", r.Total)
		}
		if _, err := s.List(ctx, "orders", store.ListParams{Parent: &store.Parent{Column: "total", Value: 1}}); err == nil {
			t.Error("parent must be a relation column")
		}
	})
}

func TestGet(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		r, err := s.Get(ctx, "customers", "2")
		if err != nil {
			t.Fatal(err)
		}
		if r.Values["email"] != "budi@x.com" || r.Labels["outlet_id"] != "Airport" {
			t.Errorf("got %+v", r)
		}
		for _, id := range []any{"999", "abc"} {
			if _, err := s.Get(ctx, "customers", id); !errors.Is(err, store.ErrNotFound) {
				t.Errorf("%v: got %v", id, err)
			}
		}
		if _, err := s.Get(ctx, "planets", "1"); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("unknown table: %v", err)
		}
		if _, err := s.Get(ctx, "audit_log", "1"); !errors.Is(err, store.ErrForbidden) {
			t.Errorf("table without a key: %v", err)
		}
	})
}

func fieldErrors(t *testing.T, err error) map[string]string {
	t.Helper()
	var ve *store.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("want a validation error, got %v", err)
	}
	return ve.Fields
}

func TestCreate(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		r, err := s.Create(ctx, "customers", map[string]any{
			"email": "dodi@x.com", "outlet_id": json.Number("3"), "status": "banned", "vip": true,
			"joined_on": "2024-07-01", "id": json.Number("77"), // id is readonly: dropped
		})
		if err != nil {
			t.Fatal(err)
		}
		if r.ID != int64(4) || r.Labels["outlet_id"] != "Harbor" || r.Values["vip"] != true || r.Values["joined_on"] != "2024-07-01" {
			t.Errorf("created %+v", r)
		}
		if r.Values["created_at"] == nil {
			t.Error("the database default should be filled in")
		}

		f := fieldErrors(t, mustFail(s.Create(ctx, "customers", map[string]any{"status": "gone", "outlet_id": json.Number("99"), "joined_on": "soon", "shoe": 1})))
		for col, want := range map[string]string{"email": "is required", "status": "choices", "outlet_id": "doesn't exist", "joined_on": "date", "shoe": "not a column"} {
			if !strings.Contains(f[col], want) {
				t.Errorf("%s: got %q, want %q", col, f[col], want)
			}
		}

		// A taken unique value is said on its field, with the value.
		if f := fieldErrors(t, mustFail(s.Create(ctx, "customers", map[string]any{"email": "ana@x.com"}))); f["email"] != `Another row already has "ana@x.com".` {
			t.Errorf("duplicate email: %v", f)
		}

		log, err := s.Create(ctx, "audit_log", map[string]any{"message": "hi"})
		if err != nil || log.Values["message"] != "hi" {
			t.Errorf("table without a key: %+v %v", log, err)
		}
	})
}

func mustFail[T any](_ T, err error) error { return err }

func TestUpdate(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		r, err := s.Update(ctx, "customers", "3", map[string]any{"outlet_id": json.Number("1"), "notes": "new", "vip": json.Number("1")})
		if err != nil {
			t.Fatal(err)
		}
		if r.Labels["outlet_id"] != "Downtown" || r.Values["notes"] != "new" || r.Values["vip"] != true || r.Values["email"] != "cici@x.com" {
			t.Errorf("updated %+v", r)
		}
		r, err = s.Update(ctx, "customers", "3", map[string]any{"outlet_id": nil})
		if err != nil || r.Values["outlet_id"] != nil {
			t.Errorf("clearing a relation: %+v %v", r, err)
		}
		// Saving the same value again must not look like a missing row (MySQL reports 0 rows changed).
		if _, err := s.Update(ctx, "customers", "3", map[string]any{"notes": "new"}); err != nil {
			t.Errorf("no-op update: %v", err)
		}
		if f := fieldErrors(t, mustFail(s.Update(ctx, "customers", "3", map[string]any{"email": ""}))); f["email"] != "is required" {
			t.Errorf("emptying a required field: %v", f)
		}
		if f := fieldErrors(t, mustFail(s.Update(ctx, "customers", "3", map[string]any{"email": "ana@x.com"}))); f["email"] != `Another row already has "ana@x.com".` {
			t.Errorf("changing to a taken email: %v", f)
		}
		if _, err := s.Update(ctx, "customers", "999", map[string]any{"notes": "x"}); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("missing row: %v", err)
		}
		if _, err := s.Update(ctx, "customers", "3", map[string]any{"id": json.Number("5")}); err == nil {
			t.Error("only readonly fields means nothing to change")
		}
	})
}

func TestDelete(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		var ce *store.ConflictError
		if err := s.Delete(ctx, "customers", "1"); !errors.As(err, &ce) || !strings.Contains(ce.Message, "point to this one") {
			t.Errorf("ana has orders, so deleting must be refused clearly: %v", err)
		}
		if err := s.Delete(ctx, "orders", "3"); err != nil {
			t.Fatal(err)
		}
		if err := s.Delete(ctx, "orders", "3"); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("second delete: %v", err)
		}
		if err := s.Delete(ctx, "memberships", "1"); !errors.Is(err, store.ErrForbidden) {
			t.Errorf("delete turned off in config: %v", err)
		}
	})
}

func TestBulk(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		n, err := s.BulkUpdate(ctx, "customers", []any{json.Number("2"), json.Number("3")}, map[string]any{"status": "banned", "outlet_id": json.Number("3")})
		if err != nil || n != 2 {
			t.Fatalf("bulk update: %d %v", n, err)
		}
		r := list(t, s, "customers", store.ListParams{Filters: filters(t, `{"outlet_id": [3], "status": ["banned"]}`)})
		if r.Total != 2 {
			t.Errorf("after bulk update: %d", r.Total)
		}
		if _, err := s.BulkUpdate(ctx, "customers", []any{"1"}, map[string]any{"email": "x"}); err == nil {
			t.Error("email isn't in bulk_edit")
		}
		if _, err := s.BulkUpdate(ctx, "customers", []any{}, map[string]any{"status": "banned"}); err == nil {
			t.Error("no ids should fail")
		}
		if f := fieldErrors(t, mustFail(s.BulkUpdate(ctx, "customers", []any{"1"}, map[string]any{"status": "gone"}))); f["status"] == "" {
			t.Error("bulk values are validated too")
		}

		var ce *store.ConflictError
		if _, err := s.BulkDelete(ctx, "customers", []any{"1", "3"}); !errors.As(err, &ce) {
			t.Errorf("ana has orders: %v", err)
		}
		if list(t, s, "customers", store.ListParams{}).Total != 3 {
			t.Error("a refused bulk delete must delete nothing")
		}
		if n, err := s.BulkDelete(ctx, "orders", []any{"1", "2", "999"}); err != nil || n != 2 {
			t.Errorf("bulk delete: %d %v", n, err)
		}
	})
}

func TestOptions(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		opts, more, err := s.Options(ctx, "customers", "outlet_id", "", nil, 0)
		if err != nil || more || len(opts) != 3 || opts[0].Label != "Airport" || opts[0].Value != int64(2) {
			t.Fatalf("all: %+v more=%v %v", opts, more, err)
		}
		opts, more, _ = s.Options(ctx, "customers", "outlet_id", "", nil, 2)
		if len(opts) != 2 || !more {
			t.Errorf("limited: %+v more=%v", opts, more)
		}
		opts, _, _ = s.Options(ctx, "customers", "outlet_id", "town", nil, 0)
		if len(opts) != 1 || opts[0].Label != "Downtown" {
			t.Errorf("search: %+v", opts)
		}
		// Two rows may share a name, so the exact key finds its row too.
		opts, _, _ = s.Options(ctx, "customers", "outlet_id", "3", nil, 0)
		if len(opts) != 1 || opts[0].Label != "Harbor" {
			t.Errorf("search by key: %+v", opts)
		}
		opts, _, _ = s.Options(ctx, "customers", "outlet_id", "", []any{"3", "1", "x"}, 0)
		if len(opts) != 2 || opts[0].Label != "Downtown" || opts[1].Label != "Harbor" {
			t.Errorf("by ids: %+v", opts)
		}
		if _, _, err := s.Options(ctx, "customers", "email", "", nil, 0); err == nil {
			t.Error("email isn't a relation")
		}
	})
}

func TestView(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		r, err := s.ViewList(ctx, "sales", store.ListParams{Sort: &store.SortParam{Column: "id"}})
		if err != nil {
			t.Fatal(err)
		}
		if r.Total != 3 || len(r.Rows) != 3 {
			t.Fatalf("total %d", r.Total)
		}
		first := r.Rows[0]
		if first.ID != int64(1) || first.Values["customers.email"] != "ana@x.com" || first.Values["outlets.city"] != "Jakarta" {
			t.Errorf("row: %+v", first)
		}
		if first.Values["customer_id"] != int64(1) || first.Labels["customer_id"] != "ana@x.com" {
			t.Errorf("relation column in a view: %+v", first)
		}
		r, _ = s.ViewList(ctx, "sales", store.ListParams{Search: "bandung"})
		if r.Total != 1 || r.Rows[0].Values["customers.email"] != "budi@x.com" {
			t.Errorf("search through joins: %+v", r.Rows)
		}
		r, _ = s.ViewList(ctx, "sales", store.ListParams{Sort: &store.SortParam{Column: "outlets.city"}})
		if r.Rows[0].Values["outlets.city"] != "Bandung" {
			t.Errorf("sort by a joined column: %+v", r.Rows[0])
		}
		if _, err := s.ViewList(ctx, "nope", store.ListParams{}); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("unknown view: %v", err)
		}
	})
}

// Rails-shaped columns (see testdb): the store fills created_at and
// updated_at itself, so a form never has to.
func TestTimestampsFillThemselves(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		r, err := s.Create(ctx, "tags", map[string]any{"name": "bulk"})
		if err != nil {
			t.Fatalf("creating without timestamps: %v", err)
		}
		created, _ := r.Values["created_at"].(string)
		if len(created) < 19 || created != r.Values["updated_at"] {
			t.Fatalf("timestamps: %v / %v", r.Values["created_at"], r.Values["updated_at"])
		}
		old, err := s.Get(ctx, "tags", "1")
		if err != nil {
			t.Fatal(err)
		}
		r, err = s.Update(ctx, "tags", "1", map[string]any{"name": "wholesale2", "created_at": "1999-01-01 00:00:00"})
		if err != nil {
			t.Fatal(err)
		}
		if r.Values["created_at"] != old.Values["created_at"] {
			t.Errorf("created_at is readonly: %v -> %v", old.Values["created_at"], r.Values["created_at"])
		}
		if r.Values["updated_at"] == old.Values["updated_at"] {
			t.Error("a save moves updated_at")
		}
		if _, shown := r.Values["api_token"]; shown {
			t.Error("api_token looks like a secret and stays hidden")
		}
		child, err := s.Get(ctx, "tags", "2")
		if err != nil {
			t.Fatal(err)
		}
		if child.Labels["parent_id"] != "wholesale2" {
			t.Errorf("parent_id is a link guessed from its name: %v", child.Labels)
		}
	})
}
