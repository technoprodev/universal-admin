package model

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/technoprodev/universal-admin/internal/config"
)

func explain(t *testing.T, yml string) *Setup {
	t.Helper()
	cfg := parse(t, yml)
	m, err := Resolve(dbOf(cfg), shop())
	if err != nil {
		t.Fatal(err)
	}
	return Explain(cfg, "test", shop(), m, "")
}

func setupTable(s *Setup, name string) *SetupTable {
	for i := range s.Tables {
		if s.Tables[i].Name == name {
			return &s.Tables[i]
		}
	}
	return nil
}

func setupColumn(t *SetupTable, name string) *SetupColumn {
	for i := range t.Columns {
		if t.Columns[i].Name == name {
			return &t.Columns[i]
		}
	}
	return nil
}

func TestExplainMarksWhatTheConfigSet(t *testing.T) {
	s := explain(t, `
tables:
  customers:
    label: Clients
    permissions: {delete: false}
    columns:
      email: {label: E-mail}
      notes: {hidden: true}
      membership_id: {relation: {table: memberships, display: tier}}
  audit_log: {hidden: true}
`)
	if s.Database.Driver != "sqlite" || s.Database.Name != "test" || s.Login.Mode != "none" {
		t.Errorf("database %+v login %+v", s.Database, s.Login)
	}
	c := setupTable(s, "customers")
	if c.Label != "Clients" || strings.Join(c.Config, ",") != "label,permissions" || c.Permissions.Delete {
		t.Errorf("customers: %+v", c)
	}
	if e := setupColumn(c, "email"); e.Label != "E-mail" || strings.Join(e.Config, ",") != "label" || e.DBType != "string" {
		t.Errorf("email: %+v", e)
	}
	if o := setupColumn(c, "outlet_id"); o.Relation == nil || o.Relation.Table != "outlets" || len(o.Config) != 0 {
		t.Errorf("a detected relation is not from the config: %+v", o)
	}
	if m := setupColumn(c, "membership_id"); m.Relation.Display != "tier" || strings.Join(m.Config, ",") != "relation" {
		t.Errorf("membership_id: %+v", m)
	}
	if n := setupColumn(c, "notes"); !n.Hidden || strings.Join(n.Config, ",") != "hidden" {
		t.Errorf("hidden column still listed, marked: %+v", n)
	}
	a := setupTable(s, "audit_log")
	if a == nil || !a.Hidden || a.HiddenBy != "config" || len(a.Columns) != 1 {
		t.Errorf("hidden table: %+v", a)
	}
	if s.Tables[len(s.Tables)-1].Name != "audit_log" {
		t.Error("hidden tables come after the shown ones")
	}
}

func TestExplainOnlyListed(t *testing.T) {
	s := explain(t, "only_listed: true\ntables:\n  customers: {}\n")
	if o := setupTable(s, "orders"); !o.Hidden || o.HiddenBy != "only_listed" {
		t.Errorf("orders: %+v", o)
	}
}

// The copied config, fed back in, must give exactly the same admin.
func TestEffectiveConfigRoundTrips(t *testing.T) {
	for name, yml := range map[string]string{
		"empty": "",
		"set": `
tables:
  orders: {label: Sales, sort: total desc, list_columns: [total, customer_id]}
  customers:
    bulk_edit: [status]
    columns:
      notes: {hidden: true}
      email: {label: E-mail, filter: equals}
      status: {options: [{value: active, label: Active}, {value: banned, label: Banned}]}
  audit_log: {hidden: true}
views:
  v: {table: orders, columns: [total, outlets.city]}
`,
	} {
		t.Run(name, func(t *testing.T) {
			cfg := parse(t, yml)
			before, err := Resolve(dbOf(cfg), shop())
			if err != nil {
				t.Fatal(err)
			}
			s := Explain(cfg, "test", shop(), before, "")
			again, err := config.Parse([]byte(s.YAML))
			if err != nil {
				t.Fatalf("the copied config doesn't load: %v\n%s", err, s.YAML)
			}
			after, err := Resolve(dbOf(again), shop())
			if err != nil {
				t.Fatalf("the copied config doesn't fit the database: %v\n%s", err, s.YAML)
			}
			b1, _ := json.Marshal(before)
			b2, _ := json.Marshal(after)
			if string(b1) != string(b2) {
				t.Errorf("the copied config gives a different admin\nbefore: %s\nafter:  %s\nyaml:\n%s", b1, b2, s.YAML)
			}
		})
	}
}

func TestCopiedConfigHidesSecrets(t *testing.T) {
	cfg, err := config.Parse([]byte("connect: postgres://admin:s3cret@db:5432/shop\n"))
	if err != nil {
		t.Fatal(err)
	}
	m, err := Resolve(cfg.DatabaseSettings("shop"), shop())
	if err != nil {
		t.Fatal(err)
	}
	s := Explain(cfg, "shop", shop(), m, "")
	if strings.Contains(s.YAML, "s3cret") || strings.Contains(s.YAML, "$2a$") {
		t.Errorf("a secret reached the copy:\n%s", s.YAML)
	}
	if !strings.Contains(s.YAML, "postgres://admin:${DB_PASSWORD}@db:5432/shop") {
		t.Errorf("connect line: %s", s.YAML[:120])
	}
	if s.Database.Name != "shop" || s.Login.Mode != "fixed" || s.Login.Account != "admin" || len(s.Login.Asks) != 0 || s.Login.Picks {
		t.Errorf("database %+v login %+v", s.Database, s.Login)
	}
	raw, _ := json.Marshal(s)
	if strings.Contains(string(raw), "s3cret") {
		t.Error("the password reached the setup answer")
	}
}

// An account that sees only part of the database still gets an admin: the
// config's lines about tables and columns it can't see are left out.
func TestPartialResolveForLimitedAccounts(t *testing.T) {
	cfg := parse(t, `
tables:
  payroll: {label: Payroll}
  customers:
    sort: salary desc
    list_columns: [email, salary]
    columns:
      salary: {label: Salary}
      outlet_id: {relation: {table: regions}}
views:
  pay: {table: payroll, columns: [amount]}
`)
	if _, err := Resolve(dbOf(cfg), shop()); err == nil {
		t.Fatal("the full resolve must still catch these as typos")
	}
	m, err := ResolveFor(dbOf(cfg), shop())
	if err != nil {
		t.Fatalf("a limited account must still get an admin: %v", err)
	}
	c := m.Table("customers")
	if c == nil || c.Sort.Column != "id" || strings.Join(c.ListColumns, ",") != "email" || len(m.Views) != 0 {
		t.Errorf("customers: %+v views %+v", c, m.Views)
	}
	if o := c.Column("outlet_id"); o.Relation != nil {
		t.Errorf("a relation to a table it can't see is a plain value: %+v", o)
	}
}
