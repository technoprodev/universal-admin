package store

import (
	"errors"
	"testing"

	"github.com/technoprodev/universal-admin/internal/model"
)

func TestUniqueKey(t *testing.T) {
	for msg, want := range map[string]string{
		"UNIQUE constraint failed: products.name":                                                    "products.name",
		"constraint failed: UNIQUE constraint failed: products.name (2067)":                          "products.name",
		`ERROR: duplicate key value violates unique constraint "products_name_key" (SQLSTATE 23505)`: "products_name_key",
		"Error 1062 (23000): Duplicate entry 'Banana bread' for key 'products.name'":                 "products.name",
		"Error 1062 (23000): Duplicate entry 'x' for key 'products_name_unique'":                     "products_name_unique",
		"something else": "",
	} {
		if got := uniqueKey(msg); got != want {
			t.Errorf("%q: got %q, want %q", msg, got, want)
		}
	}
}

// A taken value goes on the column the key names, whatever the key is called.
func TestWriteErrorPutsATakenValueOnItsField(t *testing.T) {
	tbl := &model.Table{Name: "products", Columns: []*model.Column{{Name: "name", Label: "Name"}, {Name: "category_name", Label: "Category name"}}}
	cols, vals := []string{"category_name", "name"}, []any{"pastry", "Banana bread"}
	for _, msg := range []string{
		"UNIQUE constraint failed: products.name",
		`ERROR: duplicate key value violates unique constraint "products_name_key" (SQLSTATE 23505)`,
		"Error 1062 (23000): Duplicate entry 'Banana bread' for key 'products_name_unique'",
	} {
		var ve *ValidationError
		if err := (&Store{}).writeError(tbl, cols, vals, errors.New(msg)); !errors.As(err, &ve) || ve.Fields["name"] != `Another row already has "Banana bread".` || ve.Message != `Name: another row already has "Banana bread".` {
			t.Errorf("%q: got %v", msg, err)
		}
	}
	// Two columns in one key: no single field to blame, so the general message stays.
	var ce *ConflictError
	if err := (&Store{}).writeError(tbl, cols, vals, errors.New("UNIQUE constraint failed: products.name, products.category_name")); !errors.As(err, &ce) {
		t.Errorf("a two-column key: got %v", err)
	}
}
