package model

import (
	"testing"

	"github.com/technoprodev/universal-admin/internal/dbschema"
)

// With no name-like column, a link shows something that tells rows apart:
// not a state every order shares ("paid"), not a note that is often empty.
func TestDisplayColumnWithoutAName(t *testing.T) {
	id := &dbschema.Column{Name: "id", Kind: dbschema.KindInt}
	str := func(name string, nullable bool) *dbschema.Column {
		return &dbschema.Column{Name: name, Kind: dbschema.KindString, Nullable: nullable}
	}
	orders := &dbschema.Table{Name: "orders", PrimaryKey: []string{"id"}, Columns: []*dbschema.Column{id, str("status", false), str("note", true)}}
	if got := displayColumn(orders); got != "id" {
		t.Errorf("orders show %q, want the key", got)
	}
	coupons := &dbschema.Table{Name: "coupons", PrimaryKey: []string{"id"}, Columns: []*dbschema.Column{id, str("kind", false), str("street", false), str("voucher", false)},
		Indexes: []dbschema.Index{{Name: "coupons_voucher", Columns: []string{"voucher"}, Unique: true}}}
	if got := displayColumn(coupons); got != "voucher" {
		t.Errorf("coupons show %q, want the unique voucher", got)
	}
	addresses := &dbschema.Table{Name: "addresses", PrimaryKey: []string{"id"}, Columns: []*dbschema.Column{id, str("street", false)}}
	if got := displayColumn(addresses); got != "street" {
		t.Errorf("addresses show %q, want street", got)
	}
}
