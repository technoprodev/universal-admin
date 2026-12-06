package store

import (
	"errors"
	"testing"

	"github.com/technoprodev/universal-admin/internal/dbschema"
	"github.com/technoprodev/universal-admin/internal/model"
)

func TestUniqueKey(t *testing.T) {
	for msg, want := range map[string]string{
		"UNIQUE constraint failed: products.name":                                                                                                                          "products.name",
		"constraint failed: UNIQUE constraint failed: products.name (2067)":                                                                                                "products.name",
		`ERROR: duplicate key value violates unique constraint "products_name_key" (SQLSTATE 23505)`:                                                                       "products_name_key",
		"Error 1062 (23000): Duplicate entry 'Banana bread' for key 'products.name'":                                                                                       "products.name",
		"Error 1062 (23000): Duplicate entry 'x' for key 'products_name_unique'":                                                                                           "products_name_unique",
		"mssql: Violation of UNIQUE KEY constraint 'UQ__products__72E12F1B'. Cannot insert duplicate key in object 'dbo.products'. The duplicate key value is (x). (2627)": "UQ__products__72E12F1B",
		"mssql: Cannot insert duplicate key row in object 'dbo.products' with unique index 'ix_products_name'. The duplicate key value is (x). (2601)":                     "ix_products_name",
		"something else": "",
	} {
		if got := uniqueKey(msg); got != want {
			t.Errorf("%q: got %q, want %q", msg, got, want)
		}
	}
}

var (
	products = &model.Table{Name: "products", Columns: []*model.Column{{Name: "name", Label: "Name"}, {Name: "category_name", Label: "Category name"}, {Name: "shelf", Label: "Shelf"}}}
	shelves  = &dbschema.Table{Name: "products", Indexes: []dbschema.Index{{Name: "products_category_shelf_key", Columns: []string{"category_name", "shelf"}, Unique: true}}}
	cols     = []string{"category_name", "name", "shelf"}
	vals     = []any{"pastry", "Banana bread", "B2"}
)

// A taken value goes on the column the key names, whatever the key is called.
func TestWriteErrorPutsATakenValueOnItsField(t *testing.T) {
	for _, msg := range []string{
		"UNIQUE constraint failed: products.name",
		`ERROR: duplicate key value violates unique constraint "products_name_key" (SQLSTATE 23505)`,
		"Error 1062 (23000): Duplicate entry 'Banana bread' for key 'products_name_unique'",
	} {
		var ve *ValidationError
		if err := (&Store{}).writeError(products, shelves, cols, vals, errors.New(msg)); !errors.As(err, &ve) || ve.Fields["name"] != `Another row already has "Banana bread".` || ve.Message != `Name: another row already has "Banana bread".` {
			t.Errorf("%q: got %v", msg, err)
		}
	}
}

// Columns unique together are each told so, found from SQLite's list or from
// the index the key names.
func TestWriteErrorNamesAColumnSet(t *testing.T) {
	for _, msg := range []string{
		"UNIQUE constraint failed: products.category_name, products.shelf",
		`ERROR: duplicate key value violates unique constraint "products_category_shelf_key" (SQLSTATE 23505)`,
		"Error 1062 (23000): Duplicate entry 'pastry-B2' for key 'products.products_category_shelf_key'",
	} {
		var ve *ValidationError
		want := "Another row has the same Category name and Shelf."
		if err := (&Store{}).writeError(products, shelves, cols, vals, errors.New(msg)); !errors.As(err, &ve) || ve.Fields["category_name"] != want || ve.Fields["shelf"] != want || ve.Fields["name"] != "" || ve.Message != "Another row has the same Category name and Shelf: change at least one." {
			t.Errorf("%q: got %v", msg, err)
		}
	}
	// A key that can't be told keeps the general message.
	var ce *ConflictError
	if err := (&Store{}).writeError(products, shelves, cols, vals, errors.New(`ERROR: duplicate key value violates unique constraint "mystery" (SQLSTATE 23505)`)); !errors.As(err, &ce) {
		t.Errorf("an unknown key: got %v", err)
	}
}
