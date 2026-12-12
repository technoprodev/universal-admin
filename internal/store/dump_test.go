package store_test

import (
	"bytes"
	"context"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/technoprodev/universal-admin/internal/config"
	"github.com/technoprodev/universal-admin/internal/db"
	"github.com/technoprodev/universal-admin/internal/model"
	"github.com/technoprodev/universal-admin/internal/store"
	"github.com/technoprodev/universal-admin/internal/testdb"
)

// openStore is a store on d with no settings.
func openStore(t *testing.T, d *db.DB) *store.Store {
	t.Helper()
	schema, err := d.Schema(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	m, err := model.Resolve(&config.Database{}, schema)
	if err != nil {
		t.Fatal(err)
	}
	return store.New(d, schema, m)
}

// rowsOf keeps a dump's rows only: what a reload must give back unchanged.
func rowsOf(dump string) string {
	var out []string
	for _, l := range strings.Split(dump, "\n") {
		if strings.HasPrefix(l, "INSERT INTO") || strings.HasPrefix(l, "(") {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

// A SQL download loads into an empty database of the same kind, and that
// database then holds the same rows.
func TestDumpLoadsBack(t *testing.T) {
	for _, e := range testdb.Engines(t) {
		t.Run(e.Name, func(t *testing.T) {
			d := testdb.Open(t, e)
			// The table with every type, one row filled, is where a dump
			// usually goes wrong: dates, binary, JSON, enums, decimals.
			for _, q := range testdb.EveryType[e.Name] {
				if _, err := d.SQL.ExecContext(ctx, q); err != nil {
					t.Fatal(q, err)
				}
			}
			t.Cleanup(func() {
				for _, q := range testdb.EveryTypeDrop[e.Name] {
					d.SQL.ExecContext(ctx, q)
				}
			})
			// A view comes along too, made again after the tables it reads.
			if _, err := d.SQL.ExecContext(ctx, "CREATE VIEW jakarta_outlets AS SELECT id, name FROM outlets WHERE city = 'Jakarta'"); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { d.SQL.ExecContext(ctx, "DROP VIEW jakarta_outlets") })
			src := openStore(t, d)
			sink := src.Model.Table("kitchen_sink")
			row := map[string]any{}
			for _, c := range sink.Columns {
				if v, ok := valuesFor(c); ok && !c.Readonly && c.Name != sink.PrimaryKey {
					row[c.Name] = v[0]
				}
			}
			if _, err := src.Create(ctx, "kitchen_sink", row); err != nil {
				t.Fatalf("kitchen sink: %v", err)
			}
			var dump bytes.Buffer
			if err := src.Dump(ctx, nil, &dump); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(dump.String(), "INSERT INTO "+quoted(src, "kitchen_sink")) {
				t.Fatalf("no rows:\n%s", dump.String())
			}

			target := emptyDatabase(t, e)
			// One connection, as a real import runs: some settings (SQL
			// Server's IDENTITY_INSERT) hold for a session.
			conn, err := target.SQL.Conn(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			for _, stmt := range strings.Split(dump.String(), ";\n") {
				var lines []string
				for _, l := range strings.Split(stmt, "\n") {
					if !strings.HasPrefix(strings.TrimSpace(l), "--") {
						lines = append(lines, l)
					}
				}
				if stmt = strings.TrimSpace(strings.Join(lines, "\n")); stmt == "" {
					continue
				}
				if _, err := conn.ExecContext(ctx, stmt); err != nil {
					t.Fatalf("loading: %v\n%s", err, stmt)
				}
			}
			var n int
			if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM jakarta_outlets").Scan(&n); err != nil || n != 2 {
				t.Errorf("the view, loaded: %d rows, %v", n, err)
			}
			// SQL Server reads one moment only where snapshot reads are on;
			// the test database leaves them off.
			if wantOneMoment := e.Name != "sqlserver"; strings.Contains(dump.String(), "table by table") == wantOneMoment {
				t.Errorf("one moment: want %v, the file says:\n%s", wantOneMoment, dump.String()[:300])
			}
			conn.Close()
			var again bytes.Buffer
			if err := openStore(t, target).Dump(ctx, nil, &again); err != nil {
				t.Fatal(err)
			}
			if a, b := rowsOf(dump.String()), rowsOf(again.String()); a != b {
				t.Errorf("rows differ after loading.\nbefore:\n%s\nafter:\n%s", a, b)
			}
		})
	}
}

// One table's download carries just that table.
func TestDumpOneTable(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		var dump bytes.Buffer
		if err := s.Dump(ctx, []string{"outlets"}, &dump); err != nil {
			t.Fatal(err)
		}
		d := dump.String()
		if !strings.Contains(d, "Downtown") || strings.Contains(d, "INSERT INTO "+quoted(s, "customers")) {
			t.Errorf("outlets only:\n%s", d)
		}
		if err := s.Dump(ctx, []string{"nope"}, &dump); err != store.ErrNotFound {
			t.Errorf("unknown table: %v", err)
		}
	})
}

func quoted(s *store.Store, name string) string {
	switch {
	case strings.Contains(s.Driver(), "mysql"):
		return "`" + name + "`"
	case s.Driver() == "sqlserver":
		return "[" + name + "]"
	}
	return `"` + name + `"`
}

// emptyDatabase is a fresh database next to the engine's test one (a new
// file for SQLite).
func emptyDatabase(t *testing.T, e testdb.Engine) *db.DB {
	t.Helper()
	if e.Name == "sqlite" {
		d, err := db.Open(ctx, "sqlite:"+filepath.Join(t.TempDir(), "loaded.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { d.Close() })
		return d
	}
	admin, err := db.Open(ctx, e.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	drop := map[string][]string{
		"postgres":  {"DROP DATABASE IF EXISTS ua_dump WITH (FORCE)", "CREATE DATABASE ua_dump"},
		"mysql":     {"DROP DATABASE IF EXISTS ua_dump", "CREATE DATABASE ua_dump"},
		"sqlserver": {"IF DB_ID('ua_dump') IS NOT NULL ALTER DATABASE ua_dump SET SINGLE_USER WITH ROLLBACK IMMEDIATE", "IF DB_ID('ua_dump') IS NOT NULL DROP DATABASE ua_dump", "CREATE DATABASE ua_dump"},
	}[e.Name]
	for _, stmt := range drop {
		if _, err := admin.SQL.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	u, err := url.Parse(e.URL)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/ua_dump"
	d, err := db.Open(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}
