package model

import (
	"testing"

	"github.com/technoprodev/universal-admin/internal/dbschema"
)

// Laravel 11 makes cache, jobs and sessions tables beside its migrations:
// bookkeeping, hidden. A jobs table of real data (a job board) stays, and
// so does a Laravel-shaped one in a database with no other sign of Laravel.
func TestLaravelCompanionTables(t *testing.T) {
	str := func(name string) *dbschema.Column { return &dbschema.Column{Name: name, Kind: dbschema.KindString} }
	num := func(name string) *dbschema.Column { return &dbschema.Column{Name: name, Kind: dbschema.KindInt} }
	queue := &dbschema.Table{Name: "jobs", PrimaryKey: []string{"id"}, Columns: []*dbschema.Column{num("id"), str("queue"), str("payload"), num("attempts"), num("available_at")}}
	board := &dbschema.Table{Name: "jobs", PrimaryKey: []string{"id"}, Columns: []*dbschema.Column{num("id"), str("title"), str("company")}}
	sessions := &dbschema.Table{Name: "sessions", PrimaryKey: []string{"id"}, Columns: []*dbschema.Column{str("id"), str("payload"), num("last_activity")}}
	cache := &dbschema.Table{Name: "cache", PrimaryKey: []string{"key"}, Columns: []*dbschema.Column{str("key"), str("value"), num("expiration")}}
	failed := &dbschema.Table{Name: "failed_jobs", PrimaryKey: []string{"id"}, Columns: []*dbschema.Column{num("id"), str("payload")}}

	laravel := &dbschema.Schema{Tables: []*dbschema.Table{cache, failed, queue, sessions}}
	for _, name := range []string{"cache", "jobs", "sessions"} {
		if got := frameworkTable(laravel, name); got != "Laravel" {
			t.Errorf("%s in a Laravel database: %q, want Laravel", name, got)
		}
	}
	if got := frameworkTable(&dbschema.Schema{Tables: []*dbschema.Table{board, failed}}, "jobs"); got != "" {
		t.Errorf("a job board's jobs table was taken for %s bookkeeping", got)
	}
	if got := frameworkTable(&dbschema.Schema{Tables: []*dbschema.Table{queue}}, "jobs"); got != "" {
		t.Errorf("a queue-shaped jobs table with no other sign was taken for %s bookkeeping", got)
	}
}

// SQLite lets a foreign key point at a table that isn't there. The admin
// still starts, and the column shows its raw value.
func TestForeignKeyToAMissingTable(t *testing.T) {
	orders := &dbschema.Table{Name: "orders", PrimaryKey: []string{"id"},
		Columns:     []*dbschema.Column{{Name: "id", Kind: dbschema.KindInt}, {Name: "user_id", Kind: dbschema.KindInt}},
		ForeignKeys: []dbschema.ForeignKey{{Column: "user_id", RefTable: "users", RefColumn: "id"}},
	}
	m, err := Resolve(dbOf(parse(t, "")), &dbschema.Schema{Tables: []*dbschema.Table{orders}})
	if err != nil {
		t.Fatalf("a dangling foreign key stopped the admin: %v", err)
	}
	if c := m.Table("orders").Column("user_id"); c == nil || c.Relation != nil {
		t.Errorf("user_id should be a plain column: %+v", c)
	}
}
