package store_test

import (
	"errors"
	"testing"

	"github.com/technoprodev/universal-admin/internal/config"
	"github.com/technoprodev/universal-admin/internal/model"
	"github.com/technoprodev/universal-admin/internal/store"
	"github.com/technoprodev/universal-admin/internal/testdb"
)

// A set of columns unique together: the schema lists it, and a write that
// repeats the set is told so on each of its fields, on every engine.
func TestColumnsUniqueTogether(t *testing.T) {
	for _, e := range testdb.Engines(t) {
		t.Run(e.Name, func(t *testing.T) {
			d := testdb.Open(t, e)
			id := map[string]string{"sqlite": "INTEGER PRIMARY KEY", "mysql": "INT AUTO_INCREMENT PRIMARY KEY", "postgres": "SERIAL PRIMARY KEY", "sqlserver": "INT IDENTITY PRIMARY KEY"}[e.Name]
			for _, q := range []string{
				"DROP TABLE IF EXISTS shelves",
				"CREATE TABLE shelves (id " + id + ", aisle VARCHAR(20) NOT NULL, shelf VARCHAR(20) NOT NULL, note VARCHAR(50), UNIQUE (aisle, shelf))",
				"INSERT INTO shelves (aisle, shelf) VALUES ('A', '1')",
			} {
				if _, err := d.SQL.ExecContext(ctx, q); err != nil {
					t.Fatal(q, err)
				}
			}
			t.Cleanup(func() { d.SQL.ExecContext(ctx, "DROP TABLE IF EXISTS shelves") })
			schema, err := d.Schema(ctx)
			if err != nil {
				t.Fatal(err)
			}
			m, err := model.Resolve(&config.Database{}, schema)
			if err != nil {
				t.Fatal(err)
			}
			if got := m.Table("shelves").UniqueTogether; len(got) != 1 || len(got[0]) != 2 {
				t.Fatalf("unique together: %v", got)
			}
			s := store.New(d, schema, m)
			_, err = s.Create(ctx, "shelves", map[string]any{"aisle": "A", "shelf": "1", "note": "again"})
			var ve *store.ValidationError
			want := "Another row has the same Aisle and Shelf."
			if !errors.As(err, &ve) || ve.Fields["aisle"] != want || ve.Fields["shelf"] != want {
				t.Errorf("repeating the set: %v", err)
			}
			if _, err := s.Create(ctx, "shelves", map[string]any{"aisle": "A", "shelf": "2"}); err != nil {
				t.Errorf("a different shelf: %v", err)
			}
		})
	}
}
