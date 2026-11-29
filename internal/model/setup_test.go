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
	m, err := Resolve(cfg, shop())
	if err != nil {
		t.Fatal(err)
	}
	return Explain(cfg, shop(), m)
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
	if s.Database.Driver != "sqlite" || s.Database.Name != "test.db" || s.Users != 0 {
		t.Errorf("database %+v users %d", s.Database, s.Users)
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
app_name: Shop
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
  v: {base: orders, columns: [total, outlets.city]}
`,
	} {
		t.Run(name, func(t *testing.T) {
			cfg := parse(t, yml)
			before, err := Resolve(cfg, shop())
			if err != nil {
				t.Fatal(err)
			}
			s := Explain(cfg, shop(), before)
			again, err := config.Parse([]byte(s.YAML))
			if err != nil {
				t.Fatalf("the copied config doesn't load: %v\n%s", err, s.YAML)
			}
			after, err := Resolve(again, shop())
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
	cfg, err := config.Parse([]byte("database: postgres://admin:s3cret@db:5432/shop\nusers:\n  - username: fandy\n    password_hash: '$2a$10$abcdefghijklmnopqrstuuK0nY6hJ5r5mE1x5dYJ3lq8C2W6uQyO.'\n"))
	if err != nil {
		t.Fatal(err)
	}
	m, err := Resolve(cfg, shop())
	if err != nil {
		t.Fatal(err)
	}
	s := Explain(cfg, shop(), m)
	if strings.Contains(s.YAML, "s3cret") || strings.Contains(s.YAML, "$2a$") {
		t.Errorf("a secret reached the copy:\n%s", s.YAML)
	}
	if !strings.Contains(s.YAML, "postgres://admin:${DB_PASSWORD}@db:5432/shop") {
		t.Errorf("database line: %s", s.YAML[:120])
	}
	if s.Database.Name != "shop" || s.Users != 1 {
		t.Errorf("database %+v users %d", s.Database, s.Users)
	}
	raw, _ := json.Marshal(s)
	if strings.Contains(string(raw), "s3cret") {
		t.Error("the password reached the setup answer")
	}
}
