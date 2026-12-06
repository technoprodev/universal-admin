package db_test

import (
	"context"
	"net/url"
	"testing"

	"github.com/technoprodev/universal-admin/internal/db"
	"github.com/technoprodev/universal-admin/internal/testdb"
)

// openAs connects to the test database as another account.
func openAs(t *testing.T, e testdb.Engine, name, password string) (*db.DB, error) {
	u, _ := url.Parse(e.URL)
	u.User = url.UserPassword(name, password)
	return db.Open(context.Background(), u.String())
}

// An account's whole life through the page: made, given rights, used,
// given a new password, removed.
func TestManageAnAccount(t *testing.T) {
	ctx := context.Background()
	for _, e := range testdb.Engines(t) {
		if e.Name == "sqlite" {
			continue
		}
		t.Run(e.Name, func(t *testing.T) {
			d := testdb.Open(t, e)
			const name = "ua_made_here"
			d.DropAccount(ctx, name) // left over from a stopped run
			t.Cleanup(func() { d.DropAccount(ctx, name) })

			if err := d.CreateAccount(ctx, "Robert'); DROP TABLE customers;--", "x"); err != db.ErrAccountName {
				t.Errorf("a name that isn't plain is refused: %v", err)
			}
			pw := `it's "quoted" %L \ ok`
			if err := d.CreateAccount(ctx, name, pw); err != nil {
				t.Fatal(err)
			}
			// The password is right; MySQL alone won't let it into the database
			// before it has a right there.
			as, err := openAs(t, e, name, pw)
			if err == nil {
				as.Close()
			} else if db.IsBadLogin(err) || !db.IsNoDatabase(err) {
				t.Fatalf("the new account logs in with its password: %v", err)
			}

			access, _ := d.Access(ctx)
			now := account(access, name)
			if now == nil || len(now.Tables) != 0 {
				t.Fatalf("a new account has no rights: %+v", now)
			}
			done, err := d.SetRights(ctx, name, now, db.RightsChange{
				Tables:  map[string]db.Rights{"customers": {View: true, Add: true, Edit: true}},
				Columns: map[string]map[string]db.Rights{"orders": {"total": {View: true}}},
			})
			if err != nil || len(done) == 0 {
				t.Fatalf("rights: %v %v", done, err)
			}
			access, _ = d.Access(ctx)
			now = account(access, name)
			if now.Tables["customers"] != (db.Rights{View: true, Add: true, Edit: true}) || now.Columns["orders"]["total"] != (db.Rights{View: true}) {
				t.Errorf("after: %+v", now)
			}

			as, err = openAs(t, e, name, pw)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := as.SQL.ExecContext(ctx, "INSERT INTO customers (email, status) VALUES ('made@x.com', 'active')"); err != nil {
				t.Errorf("adding a row, numbered by the table's counter: %v", err)
			}
			if _, err := as.SQL.ExecContext(ctx, "DELETE FROM customers WHERE email = 'made@x.com'"); err == nil {
				t.Error("deleting wasn't given")
			}
			as.Close()

			// Taking away: only what changed is touched.
			if _, err := d.SetRights(ctx, name, now, db.RightsChange{Tables: map[string]db.Rights{"customers": {View: true}}}); err != nil {
				t.Fatal(err)
			}
			access, _ = d.Access(ctx)
			if r := account(access, name); r.Tables["customers"] != (db.Rights{View: true}) || !r.Columns["orders"]["total"].View {
				t.Errorf("after taking away: %+v", r)
			}

			if err := d.SetPassword(ctx, name, "New-pass1"); err != nil {
				t.Fatal(err)
			}
			if as, err := openAs(t, e, name, "New-pass1"); err != nil {
				t.Errorf("the new password works: %v", err)
			} else {
				as.Close()
			}
			if err := d.DropAccount(ctx, name); err != nil {
				t.Fatal(err)
			}
			access, _ = d.Access(ctx)
			if account(access, name) != nil {
				t.Error("removed")
			}
		})
	}
}

// "Every table" covers tables made afterwards too.
func TestEveryTableNowAndLater(t *testing.T) {
	ctx := context.Background()
	for _, e := range testdb.Engines(t) {
		if e.Name == "sqlite" {
			continue
		}
		t.Run(e.Name, func(t *testing.T) {
			d := testdb.Open(t, e)
			const name = "ua_every_probe"
			d.DropAccount(ctx, name)
			d.SQL.ExecContext(ctx, "DROP TABLE IF EXISTS made_later")
			t.Cleanup(func() {
				d.DropAccount(ctx, name)
				d.SQL.ExecContext(ctx, "DROP TABLE IF EXISTS made_later")
			})
			if err := d.CreateAccount(ctx, name, "Probe-pass1"); err != nil {
				t.Fatal(err)
			}
			access, _ := d.Access(ctx)
			if _, err := d.SetRights(ctx, name, account(access, name), db.RightsChange{Every: &db.Rights{View: true}}); err != nil {
				t.Fatal(err)
			}
			access, _ = d.Access(ctx)
			if !account(access, name).Every.View {
				t.Errorf("every table: %+v", account(access, name))
			}
			if _, err := d.SQL.ExecContext(ctx, "CREATE TABLE made_later (id INT PRIMARY KEY)"); err != nil {
				t.Fatal(err)
			}
			as, err := openAs(t, e, name, "Probe-pass1")
			if err != nil {
				t.Fatal(err)
			}
			defer as.Close()
			if _, err := as.SQL.ExecContext(ctx, "SELECT * FROM made_later"); err != nil {
				t.Errorf("a table made afterwards is covered: %v", err)
			}
			if _, err := d.SetRights(ctx, name, account(access, name), db.RightsChange{Every: &db.Rights{}}); err != nil {
				t.Fatal(err)
			}
			access, _ = d.Access(ctx)
			if a := account(access, name); a.Every.View || a.Tables["customers"].View {
				t.Errorf("taken away everywhere: %+v", a)
			}
		})
	}
}
