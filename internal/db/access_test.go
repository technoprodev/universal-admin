package db_test

import (
	"context"
	"testing"

	"github.com/technoprodev/universal-admin/internal/db"
	"github.com/technoprodev/universal-admin/internal/testdb"
)

func account(a *db.Access, name string) *db.Account {
	for _, x := range a.Accounts {
		if x.Name == name {
			return x
		}
	}
	return nil
}

// Who can do what, read from the database's own rights: the test account
// ua_reader may view customers and outlets and edit customers; a probe
// account gets one column.
func TestAccessReadsRights(t *testing.T) {
	ctx := context.Background()
	for _, e := range testdb.Engines(t) {
		if e.Name == "sqlite" {
			continue
		}
		t.Run(e.Name, func(t *testing.T) {
			d := testdb.Open(t, e)
			setup := map[string][]string{
				"postgres": {"DROP ROLE IF EXISTS ua_access_probe", "CREATE ROLE ua_access_probe LOGIN", "GRANT SELECT (email) ON customers TO ua_access_probe"},
				"mysql":    {"DROP USER IF EXISTS 'ua_access_probe'@'%'", "CREATE USER 'ua_access_probe'@'%'", "GRANT SELECT (email) ON customers TO 'ua_access_probe'@'%'"},
				"sqlserver": {"IF USER_ID('ua_access_probe') IS NOT NULL DROP USER ua_access_probe", "IF SUSER_ID('ua_access_probe') IS NOT NULL DROP LOGIN ua_access_probe",
					"CREATE LOGIN ua_access_probe WITH PASSWORD = 'Probe_pass1'", "CREATE USER ua_access_probe FOR LOGIN ua_access_probe", "GRANT SELECT ON customers (email) TO ua_access_probe"},
			}[e.Name]
			for _, q := range setup {
				if _, err := d.SQL.ExecContext(ctx, q); err != nil {
					t.Fatal(q, err)
				}
			}
			t.Cleanup(func() {
				cleanup := map[string][]string{
					"postgres":  {"REVOKE ALL ON customers FROM ua_access_probe", "DROP ROLE ua_access_probe"},
					"mysql":     {"DROP USER 'ua_access_probe'@'%'"},
					"sqlserver": {"DROP USER ua_access_probe", "DROP LOGIN ua_access_probe"},
				}[e.Name]
				for _, q := range cleanup {
					d.SQL.ExecContext(ctx, q)
				}
			})

			if ok, err := d.ManagesAccounts(ctx); err != nil || !ok {
				t.Errorf("the test admin account manages accounts: %v %v", ok, err)
			}
			a, err := d.Access(ctx)
			if err != nil {
				t.Fatal(err)
			}
			r := account(a, "ua_reader")
			if r == nil || !r.CanLogin || r.Superuser || r.Manages {
				t.Fatalf("ua_reader: %+v", r)
			}
			if c := r.Tables["customers"]; c != (db.Rights{View: true, Edit: true}) {
				t.Errorf("ua_reader on customers: %+v", c)
			}
			if o := r.Tables["outlets"]; o != (db.Rights{View: true}) {
				t.Errorf("ua_reader on outlets: %+v", o)
			}
			if r.Tables["orders"].View || r.Every.View {
				t.Errorf("ua_reader can't see orders: %+v", r)
			}
			p := account(a, "ua_access_probe")
			if p == nil || p.Columns["customers"]["email"] != (db.Rights{View: true}) || p.Tables["customers"].View {
				t.Errorf("probe, one column only: %+v", p)
			}
		})
	}
}
