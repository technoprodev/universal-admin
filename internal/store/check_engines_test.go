package store_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/technoprodev/universal-admin/internal/config"
	"github.com/technoprodev/universal-admin/internal/model"
	"github.com/technoprodev/universal-admin/internal/store"
	"github.com/technoprodev/universal-admin/internal/testdb"
)

// A CHECK list makes a choice the app holds to itself, and any other
// refused check is told on its field, on every engine.
func TestChecksOnEveryEngine(t *testing.T) {
	for _, e := range testdb.Engines(t) {
		t.Run(e.Name, func(t *testing.T) {
			d := testdb.Open(t, e)
			if _, err := d.SQL.ExecContext(ctx, `CREATE TABLE ck_orders (
				id INTEGER PRIMARY KEY,
				status VARCHAR(20) NOT NULL CHECK (status IN ('placed', 'paid', 'refunded')),
				total INTEGER NOT NULL CONSTRAINT ck_total_positive CHECK (total > 0))`); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { d.SQL.ExecContext(ctx, "DROP TABLE ck_orders") })
			schema, err := d.Schema(ctx)
			if err != nil {
				t.Fatal(err)
			}
			m, err := model.Resolve(&config.Database{}, schema)
			if err != nil {
				t.Fatal(err)
			}
			s := store.New(d, schema, m)
			if c := m.Table("ck_orders").Column("status"); c.Type != "enum" || len(c.Options) != 3 || c.Widget != "select" {
				t.Errorf("status: type %s, options %v, widget %s", c.Type, c.Options, c.Widget)
			}

			var ve *store.ValidationError
			_, err = s.Create(ctx, "ck_orders", map[string]any{"id": json.Number("1"), "status": "places", "total": json.Number("5")})
			if !errors.As(err, &ve) || ve.Fields["status"] == "" {
				t.Errorf("a value off the list: %v", err)
			}
			_, err = s.Create(ctx, "ck_orders", map[string]any{"id": json.Number("1"), "status": "paid", "total": json.Number("-1")})
			if !errors.As(err, &ve) || !strings.Contains(ve.Fields["total"], "> 0") || !strings.HasPrefix(ve.Message, "Total: not allowed by the database's rule") {
				t.Errorf("a refused check: %#v", err)
			}
		})
	}
}
