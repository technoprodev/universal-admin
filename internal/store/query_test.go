package store_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/technoprodev/universal-admin/internal/store"
)

var readOnly = store.QueryOptions{Timeout: 10 * time.Second}
var writable = store.QueryOptions{Write: true, Timeout: 10 * time.Second}

func TestQueryReads(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		r, err := s.Query(ctx, "SELECT id, email, outlet_id FROM customers ORDER BY id", readOnly)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Join(r.Columns, ",") != "id,email,outlet_id" || len(r.Rows) != 3 || r.Truncated || r.Changed != nil {
			t.Fatalf("result: %+v", r)
		}
		if r.Rows[0][1] != "ana@x.com" || r.Rows[2][2] != nil {
			t.Errorf("rows: %v", r.Rows)
		}
		r, err = s.Query(ctx, "SELECT id FROM customers ORDER BY id", store.QueryOptions{Timeout: 10 * time.Second, Rows: 2})
		if err != nil || len(r.Rows) != 2 || !r.Truncated {
			t.Errorf("capped: %+v %v", r, err)
		}
	})
}

func TestQueryChangesNeedTheSettingAndAYes(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		update := "UPDATE customers SET notes = 'from a query' WHERE id = 3"
		if _, err := s.Query(ctx, update, readOnly); !errors.Is(err, store.ErrQueryReadOnly) {
			t.Errorf("read mode: %v", err)
		}
		if _, err := s.Query(ctx, update, writable); !errors.Is(err, store.ErrQueryNeedsConfirm) {
			t.Errorf("write mode, not confirmed: %v", err)
		}
		r, _ := s.Query(ctx, "SELECT notes FROM customers WHERE id = 3", readOnly)
		if r.Rows[0][0] != nil {
			t.Errorf("nothing may change before the yes: %v", r.Rows)
		}
		o := writable
		o.AllowChanges = true
		r, err := s.Query(ctx, update, o)
		if err != nil || r.Changed == nil || *r.Changed != 1 {
			t.Fatalf("confirmed: %+v %v", r, err)
		}
		r, _ = s.Query(ctx, "SELECT notes FROM customers WHERE id = 3", readOnly)
		if r.Rows[0][0] != "from a query" {
			t.Errorf("after the change: %v", r.Rows)
		}
	})
}

func TestQueryMistakesShowTheDatabasesMessage(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		_, err := s.Query(ctx, "SELEC nope", readOnly)
		var ve *store.ValidationError
		if !errors.As(err, &ve) || ve.Message == "" {
			t.Errorf("got %v", err)
		}
	})
}

func TestQueryCSV(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		var b strings.Builder
		if err := s.QueryExport(ctx, "SELECT id, email FROM customers ORDER BY id", 10*time.Second, store.NewCSV(&b)); err != nil {
			t.Fatal(err)
		}
		if b.String() != "id,email\n1,ana@x.com\n2,budi@x.com\n3,cici@x.com\n" {
			t.Errorf("csv:\n%s", b.String())
		}
		if err := s.QueryExport(ctx, "DELETE FROM orders", 10*time.Second, store.NewCSV(&b)); !errors.Is(err, store.ErrQueryReadOnly) {
			t.Errorf("a download never changes data: %v", err)
		}
	})
}

func TestQueryTimeLimit(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		sleep := map[string]string{"postgres": "SELECT pg_sleep(3)", "mysql": "SELECT SLEEP(3)", "sqlserver": "WAITFOR DELAY '00:00:03'; SELECT 1"}[s.Driver()]
		if sleep == "" {
			t.Skip("SQLite has no sleep")
		}
		start := time.Now()
		_, err := s.Query(ctx, sleep, store.QueryOptions{Timeout: 300 * time.Millisecond})
		var te *store.QueryTimeoutError
		if !errors.As(err, &te) || time.Since(start) > 2*time.Second {
			t.Errorf("got %v after %s", err, time.Since(start))
		}
		if _, err := s.Query(ctx, "SELECT 1", readOnly); err != nil {
			t.Errorf("the connection works after a stopped query: %v", err)
		}
	})
}

func TestExplainShowsThePlanWithoutRunningIt(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		ctx := context.Background()
		o := store.QueryOptions{Timeout: 5 * time.Second, Explain: true, Write: true, AllowChanges: true}
		r, err := s.Query(ctx, "SELECT * FROM customers WHERE email = 'ana@x.com'", o)
		if err != nil || len(r.Rows) == 0 || r.Changed != nil {
			t.Fatalf("explain select: %+v %v", r, err)
		}
		if _, err := s.Query(ctx, "DELETE FROM orders", o); err != nil {
			t.Fatalf("explain delete: %v", err)
		}
		if _, err := s.Query(ctx, "ANALYZE DELETE FROM orders", o); err == nil && s.Driver() == "mysql" {
			t.Error("MySQL's EXPLAIN ANALYZE would run it")
		}
		left, _ := s.List(ctx, "orders", store.ListParams{})
		if left.Total != 3 {
			t.Errorf("explaining a delete deleted %d rows", 3-left.Total)
		}
	})
}
