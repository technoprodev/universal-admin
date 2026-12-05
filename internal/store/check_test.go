package store

import (
	"errors"
	"testing"

	"github.com/technoprodev/universal-admin/internal/config"
	"github.com/technoprodev/universal-admin/internal/dbschema"
	"github.com/technoprodev/universal-admin/internal/model"
)

func TestCheckName(t *testing.T) {
	for msg, want := range map[string]string{
		"CHECK constraint failed: total > 0":                                                                   "total > 0",
		"constraint failed: CHECK constraint failed: total_positive (275)":                                     "total_positive",
		`ERROR: new row for relation "orders" violates check constraint "orders_total_check" (SQLSTATE 23514)`: "orders_total_check",
		"Error 3819 (HY000): Check constraint 'orders_chk_1' is violated.":                                     "orders_chk_1",
	} {
		if got := checkName(msg); got != want {
			t.Errorf("%q: got %q, want %q", msg, got, want)
		}
	}
}

// A refused check goes on the field its rule names, found by the check's
// name or, for SQLite's unnamed ones, from the rule itself.
func TestWriteErrorPutsARefusedCheckOnItsField(t *testing.T) {
	orders := &model.Table{Name: "orders", Columns: []*model.Column{
		{Name: "total", Label: "Total"},
		{Name: "status", Label: "Status", Type: "enum", Options: []config.Option{{Value: "placed", Label: "placed"}, {Value: "paid", Label: "paid"}}},
	}}
	dt := &dbschema.Table{Name: "orders", Checks: []dbschema.Check{{Name: "orders_total_check", Expr: "total > 0"}, {Name: "orders_chk_1", Expr: "status in ('placed','paid')"}}}
	cols := []string{"status", "total"}
	for msg, want := range map[string][2]string{
		"CHECK constraint failed: total > 0": {"total", "Total: not allowed by the database's rule: total > 0"},
		`ERROR: new row for relation "orders" violates check constraint "orders_total_check" (SQLSTATE 23514)`: {"total", "Total: not allowed by the database's rule: total > 0"},
		"Error 3819 (HY000): Check constraint 'orders_chk_1' is violated.":                                     {"status", "Status: must be one of: placed, paid"},
	} {
		var ve *ValidationError
		err := (&Store{}).writeError(orders, dt, cols, []any{"x", 0}, errors.New(msg))
		if !errors.As(err, &ve) || ve.Message != want[1] || len(ve.Fields) != 1 || ve.Fields[want[0]] == "" {
			t.Errorf("%q: got %#v", msg, err)
		}
	}
}
