package db_test

import (
	"context"
	"strings"
	"testing"

	"github.com/technoprodev/universal-admin/internal/testdb"
)

// The database's own code is listed with its definition: a trigger with
// its table, and a function (SQLite has triggers only).
func TestRoutines(t *testing.T) {
	ctx := context.Background()
	create := map[string][]string{
		"sqlite": {`CREATE TRIGGER ua_touch AFTER UPDATE ON outlets BEGIN SELECT 1; END`},
		"postgres": {
			`CREATE FUNCTION ua_touch() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NEW; END $$`,
			`CREATE TRIGGER ua_touch BEFORE UPDATE ON outlets FOR EACH ROW EXECUTE FUNCTION ua_touch()`,
		},
		"mysql": {
			`CREATE TRIGGER ua_touch BEFORE UPDATE ON outlets FOR EACH ROW SET NEW.name = NEW.name`,
			`CREATE FUNCTION ua_double(x INT) RETURNS INT DETERMINISTIC RETURN x * 2`,
		},
		"sqlserver": {
			`CREATE TRIGGER ua_touch ON outlets AFTER UPDATE AS SELECT 1`,
			`CREATE FUNCTION ua_double(@x INT) RETURNS INT AS BEGIN RETURN @x * 2 END`,
		},
	}
	drop := map[string][]string{
		"sqlite":    {`DROP TRIGGER IF EXISTS ua_touch`},
		"postgres":  {`DROP TRIGGER IF EXISTS ua_touch ON outlets`, `DROP FUNCTION IF EXISTS ua_touch()`},
		"mysql":     {`DROP TRIGGER IF EXISTS ua_touch`, `DROP FUNCTION IF EXISTS ua_double`},
		"sqlserver": {`DROP TRIGGER IF EXISTS ua_touch`, `DROP FUNCTION IF EXISTS ua_double`},
	}
	for _, e := range testdb.Engines(t) {
		t.Run(e.Name, func(t *testing.T) {
			d := testdb.Open(t, e)
			for _, q := range drop[e.Name] {
				d.SQL.ExecContext(ctx, q)
			}
			for _, q := range create[e.Name] {
				if _, err := d.SQL.ExecContext(ctx, q); err != nil {
					t.Fatal(q, err)
				}
			}
			t.Cleanup(func() {
				for _, q := range drop[e.Name] {
					d.SQL.ExecContext(ctx, q)
				}
			})
			list, err := d.Routines(ctx)
			if err != nil {
				t.Fatal(err)
			}
			var trigger, function bool
			for _, r := range list {
				if r.Kind == "trigger" && r.Name == "ua_touch" && r.Table == "outlets" && strings.Contains(strings.ToLower(r.Definition), "update") {
					trigger = true
				}
				if r.Kind == "function" && r.Table == "" && r.Definition != "" {
					function = true
				}
			}
			if !trigger || (e.Name != "sqlite" && !function) {
				t.Errorf("trigger %v, function %v: %+v", trigger, function, list)
			}
		})
	}
}
