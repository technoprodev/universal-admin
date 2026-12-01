package main

import (
	"context"
	"io"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/technoprodev/universal-admin/internal/config"
	"github.com/technoprodev/universal-admin/internal/db"
	"github.com/technoprodev/universal-admin/internal/testdb"
	"github.com/technoprodev/universal-admin/internal/workspace"
)

// The tour (tour/postgres.sql, scripts/tour.sh) loads, and every level
// works: the two config files pass check, each demo account opens its own
// share, and the picker offers the tour.
func TestTourAtEveryLevel(t *testing.T) {
	var pg *testdb.Engine
	for _, e := range testdb.Engines(t) {
		if e.Name == "postgres" {
			pg = &e
		}
	}
	if pg == nil {
		t.Skip("the tour runs on Postgres: set UA_TEST_POSTGRES (scripts/test.sh does)")
	}
	ctx := context.Background()
	admin := testdb.Open(t, *pg)
	var exists bool
	admin.SQL.QueryRowContext(ctx, `SELECT EXISTS (SELECT FROM pg_database WHERE datname = 'tour')`).Scan(&exists)
	if !exists {
		if _, err := admin.SQL.ExecContext(ctx, `CREATE DATABASE tour`); err != nil {
			t.Fatal(err)
		}
	}
	server, _ := url.Parse(pg.URL)
	at := func(user, pass, database string, extra ...string) string {
		u := *server
		u.User = nil
		if user != "" {
			u.User = url.UserPassword(user, pass)
		}
		u.Path = "/" + database
		q := u.Query()
		for i := 0; i+1 < len(extra); i += 2 {
			q.Set(extra[i], extra[i+1])
		}
		u.RawQuery = q.Encode()
		return u.String()
	}

	// Loaded as scripts/tour.sh does, in one go (the simple protocol takes
	// a whole script, DO blocks and all).
	sqlText, err := os.ReadFile("../../tour/postgres.sql")
	if err != nil {
		t.Fatal(err)
	}
	loader, err := db.Open(ctx, at(server.User.Username(), password(server), "tour", "default_query_exec_mode", "simple_protocol"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := loader.SQL.ExecContext(ctx, string(sqlText)); err != nil {
		t.Fatalf("loading the tour: %v", err)
	}
	loader.Close()

	// Level 1: straight in as the owner, no config.
	accounts, err := workspace.New(ctx, &config.Config{Connect: at("tour_owner", "tour-owner", "tour")})
	if err != nil {
		t.Fatalf("level 1: %v", err)
	}
	if n := len(accounts.Fixed().Store.Model.Tables); n != 8 {
		t.Errorf("level 1: %d tables", n)
	}
	accounts.Close()

	// Level 2: each account sees its own share.
	accounts, err = workspace.New(ctx, &config.Config{Connect: at("", "", "tour")})
	if err != nil {
		t.Fatal(err)
	}
	defer accounts.Close()
	for user, tables := range map[string]int{"tour_owner": 8, "tour_ana": 6, "tour_budi": 2} {
		w, err := accounts.For(ctx, config.Login{Username: user, Password: strings.Replace(user, "_", "-", 1)}, "tour")
		if err != nil {
			t.Errorf("level 2, %s: %v", user, err)
			continue
		}
		if n := len(w.Store.Model.Tables); n != tables {
			t.Errorf("level 2, %s sees %d tables, not %d", user, n, tables)
		}
	}

	// Level 3: the picker offers the tour.
	picker, err := workspace.New(ctx, &config.Config{Connect: at("", "", "")})
	if err != nil {
		t.Fatal(err)
	}
	defer picker.Close()
	choices, err := picker.Databases(ctx, config.Login{Username: "tour_owner", Password: "tour-owner"})
	if err != nil || !slices.ContainsFunc(choices, func(c workspace.Choice) bool { return c.Name == "tour" }) {
		t.Errorf("level 3: %v %v", choices, err)
	}

	// Levels 4 and 5: the config files are right, and match the tour.
	for file, connect := range map[string]string{
		"../../tour/4-touched.yaml":    at("tour_owner", "tour-owner", "tour"),
		"../../tour/5-everything.yaml": at("tour_owner", "tour-owner", ""),
	} {
		var out strings.Builder
		if err := run([]string{"check", "--config", file, "--db", connect}, nil, &out, io.Discard); err != nil || !strings.Contains(out.String(), "databases.tour matches the database") {
			t.Errorf("%s: %v\n%s", file, err, out.String())
		}
	}
}

func password(u *url.URL) string {
	p, _ := u.User.Password()
	return p
}
