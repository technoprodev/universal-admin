package store_test

import (
	"context"
	"testing"

	"github.com/technoprodev/universal-admin/internal/store"
)

func TestImportChecksEveryRowThenSavesAllOrNone(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		ctx := context.Background()
		count := func() int64 {
			r, _ := s.List(ctx, "outlets", store.ListParams{})
			return r.Total
		}
		good := []map[string]any{{"name": "Mall", "city": "Surabaya"}, {"name": "Station", "city": ""}}
		bad := []map[string]any{{"name": "Mall"}, {"city": "Nowhere"}, {"name": "", "city": "X"}}

		res, err := s.Import(ctx, "outlets", bad, false)
		if err != nil || len(res.Errors) != 2 || res.Errors[0].Row != 2 || res.Errors[0].Fields["name"] == "" || count() != 3 {
			t.Fatalf("bad rows: %+v %v (now %d)", res, err, count())
		}
		res, err = s.Import(ctx, "outlets", good, true)
		if err != nil || res.Rows != 2 || len(res.Errors) != 0 || count() != 3 {
			t.Fatalf("check: %+v %v (now %d)", res, err, count())
		}
		res, err = s.Import(ctx, "outlets", good, false)
		if err != nil || res.Rows != 2 || count() != 5 {
			t.Fatalf("import: %+v %v (now %d)", res, err, count())
		}
		// The database's own rules: one duplicate stops the lot.
		dup := []map[string]any{{"email": "new@x.com"}, {"email": "ana@x.com"}}
		if _, err := s.Import(ctx, "customers", dup, false); err != store.ErrForbidden {
			t.Errorf("customers don't allow import: %v", err)
		}
	})
}

func TestEmptyATable(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		ctx := context.Background()
		if _, err := s.EmptyTable(ctx, "tags", "Tags"); err == nil {
			t.Error("the name must be typed as it is")
		}
		// customer_tags still point to tags: nothing goes.
		if _, err := s.EmptyTable(ctx, "tags", "tags"); err == nil {
			t.Error("linked rows stop it")
		}
		if r, _ := s.List(ctx, "tags", store.ListParams{}); r.Total != 2 {
			t.Errorf("tags left: %d", r.Total)
		}
		if _, err := s.EmptyTable(ctx, "orders", "orders"); err != store.ErrForbidden {
			t.Errorf("orders don't allow emptying: %v", err)
		}
	})
}
