package model

import (
	"strings"
	"testing"

	"github.com/technoprodev/universal-admin/internal/config"
	"github.com/technoprodev/universal-admin/internal/dbschema"
)

// A config written by init spells out every label and guess. Read back, the
// Setup page must still say nothing was changed by hand, and keep the guesses.
func TestInitConfigMarksNothingAsSetByHand(t *testing.T) {
	empty := parse(t, "")
	m, err := Resolve(dbOf(empty), railsy())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := ConfigYAML(empty, "sqlite:test.db", []Part{{Name: "test", Schema: railsy(), Model: m}})
	if err != nil {
		t.Fatal(err)
	}
	written, err := config.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	m2, err := Resolve(dbOf(written), railsy())
	if err != nil {
		t.Fatal(err)
	}
	s := Explain(written, "test", railsy(), m2, "")
	for _, st := range s.Tables {
		if len(st.Config) > 0 {
			t.Errorf("%s: marked as set by hand: %v", st.Name, st.Config)
		}
		for _, sc := range st.Columns {
			if len(sc.Config) > 0 {
				t.Errorf("%s.%s: marked as set by hand: %v", st.Name, sc.Name, sc.Config)
			}
		}
	}
	users := setupTable(s, "users")
	if !contains(users.Guessed, "list_columns") || !contains(setupColumn(users, "company_id").Guessed, "relation") ||
		!contains(setupColumn(users, "password_digest").Guessed, "hidden") || !contains(setupColumn(users, "created_at").Guessed, "auto") {
		t.Errorf("the guesses were lost: %+v", users)
	}
	if st := setupTable(s, "schema_migrations"); st.HiddenBy != "guess" {
		t.Errorf("schema_migrations hidden by %q", st.HiddenBy)
	}
}

func TestSecretColumns(t *testing.T) {
	str := dbschema.KindString
	for name, want := range map[string]bool{
		"password_digest": true, "encrypted_password": true, "reset_password_token": true, "api_key_digest": true,
		"token": true, "password": true, "otp_secret": true, "unlock_token": true,
		"email": false, "reset_password_sent_at": false, "api_key_id": false, "token_count": false, "name": false,
	} {
		if got := secretColumn(name, str); got != want {
			t.Errorf("secretColumn(%q) = %v, want %v", name, got, want)
		}
	}
	if secretColumn("is_temp_password", dbschema.KindBool) {
		t.Error("a yes/no flag about passwords is not a secret")
	}
}

func TestPlurals(t *testing.T) {
	for word, want := range map[string]string{
		"user": "users", "category": "categories", "address": "addresses", "day": "days", "box": "boxes", "branch": "branches",
	} {
		if !contains(plurals(word), want) {
			t.Errorf("plurals(%q) = %v, want %s among them", word, plurals(word), want)
		}
	}
}

func TestAutoColumns(t *testing.T) {
	dt := dbschema.KindDateTime
	cases := map[string]string{"created_at": "created", "inserted_at": "created", "updated_at": "updated", "modified_at": "updated", "deleted_at": "", "joined_at": ""}
	for name, want := range cases {
		if got := autoColumn(name, dt); got != want {
			t.Errorf("autoColumn(%q) = %q, want %q", name, got, want)
		}
	}
	if autoColumn("created_at", dbschema.KindString) != "" {
		t.Error("a text column named created_at is left alone")
	}
}

// railsy is a small Rails-shaped database: no foreign keys, timestamps
// without defaults, counters, a secret, a polymorphic pair, bookkeeping.
func railsy() *dbschema.Schema {
	id := func() *dbschema.Column {
		return &dbschema.Column{Name: "id", SQLType: "bigint", Kind: dbschema.KindInt, AutoIncrement: true}
	}
	col := func(name string, k dbschema.Kind, nullable bool) *dbschema.Column {
		return &dbschema.Column{Name: name, SQLType: string(k), Kind: k, Nullable: nullable}
	}
	stamps := func() []*dbschema.Column {
		return []*dbschema.Column{col("created_at", dbschema.KindDateTime, false), col("updated_at", dbschema.KindDateTime, false)}
	}
	users := &dbschema.Table{Name: "users", PrimaryKey: []string{"id"}, Columns: append([]*dbschema.Column{
		id(), col("email", dbschema.KindString, false), col("password_digest", dbschema.KindString, true),
		col("first_name", dbschema.KindString, true), col("last_name", dbschema.KindString, true),
		col("company_id", dbschema.KindInt, true), col("orders_count", dbschema.KindInt, false),
		col("bio", dbschema.KindText, true), col("settings", dbschema.KindJSON, true), col("active", dbschema.KindBool, false),
		col("last_sign_in_ip", dbschema.KindString, true), col("dob", dbschema.KindDate, true),
	}, stamps()...)}
	return &dbschema.Schema{Tables: []*dbschema.Table{
		{Name: "ar_internal_metadata", PrimaryKey: []string{"key"}, Columns: []*dbschema.Column{col("key", dbschema.KindString, false)}},
		{Name: "categories", PrimaryKey: []string{"id"}, Columns: append([]*dbschema.Column{id(), col("name", dbschema.KindString, false), col("parent_id", dbschema.KindInt, true)}, stamps()...)},
		{Name: "companies", PrimaryKey: []string{"id"}, Columns: append([]*dbschema.Column{id(), col("name", dbschema.KindString, false)}, stamps()...)},
		{Name: "notes", PrimaryKey: []string{"id"}, Columns: append([]*dbschema.Column{id(), col("body", dbschema.KindText, false), col("notable_id", dbschema.KindInt, false), col("notable_type", dbschema.KindString, false), col("category_id", dbschema.KindInt, true)}, stamps()...)},
		{Name: "schema_migrations", PrimaryKey: []string{"version"}, Columns: []*dbschema.Column{col("version", dbschema.KindString, false)}},
		users,
	}}
}

func TestGuessesOnARailsDatabase(t *testing.T) {
	m, err := Resolve(dbOf(parse(t, "")), railsy())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"schema_migrations", "ar_internal_metadata"} {
		if m.Table(name) != nil || m.HiddenTables[name] != "guess" {
			t.Errorf("%s should be hidden by guess", name)
		}
	}
	u := m.Table("users")
	if u.Column("password_digest") != nil || u.HiddenColumns["password_digest"] != "guess" {
		t.Error("password_digest should be hidden by guess")
	}
	if c := u.Column("created_at"); c.Auto != "created" || !c.Readonly || c.Required {
		t.Errorf("created_at: %+v", c)
	}
	if c := u.Column("updated_at"); c.Auto != "updated" || !c.Readonly {
		t.Errorf("updated_at: %+v", c)
	}
	if c := u.Column("orders_count"); !c.Readonly || !contains(c.Guessed, "readonly") {
		t.Errorf("a counter is read-only by guess: %+v", c)
	}
	if c := u.Column("company_id"); c.Relation == nil || c.Relation.Table != "companies" || !contains(c.Guessed, "relation") {
		t.Errorf("company_id links to companies by its name: %+v", c)
	}
	if c := m.Table("categories").Column("parent_id"); c.Relation == nil || c.Relation.Table != "categories" {
		t.Errorf("parent_id points at its own table: %+v", c)
	}
	notes := m.Table("notes")
	if c := notes.Column("notable_id"); c.Relation != nil {
		t.Error("a polymorphic id points at several tables, so no link")
	}
	if c := notes.Column("category_id"); c.Relation == nil || c.Relation.Table != "categories" {
		t.Errorf("category_id links to categories (ies plural): %+v", c)
	}
	// The users list is picked, not every column: 13 shown would scroll sideways.
	if got := strings.Join(u.ListColumns, ","); got != "id,email,first_name,last_name,company_id,active,dob,created_at" {
		t.Errorf("list columns = %s", got)
	}
	if !contains(u.Guessed, "list_columns") {
		t.Error("the list columns were guessed")
	}
	// Companies' related tab follows the guessed link back.
	if rel := m.Table("companies").Related; len(rel) != 1 || rel[0].Table != "users" || rel[0].Via != "company_id" {
		t.Errorf("companies related = %+v", rel)
	}
}

func TestConfigOverridesGuesses(t *testing.T) {
	cfg := parse(t, `
tables:
  schema_migrations: {hidden: false}
  users:
    list_columns: [id, email]
    columns:
      password_digest: {hidden: false}
      orders_count: {readonly: false}
      created_at: {auto: none}
      company_id: {type: int}
`)
	m, err := Resolve(dbOf(cfg), railsy())
	if err != nil {
		t.Fatal(err)
	}
	if m.Table("schema_migrations") == nil {
		t.Error("hidden: false shows a framework table")
	}
	u := m.Table("users")
	if u.Column("password_digest") == nil {
		t.Error("hidden: false shows a secret")
	}
	if u.Column("orders_count").Readonly {
		t.Error("readonly: false wins over the counter guess")
	}
	if c := u.Column("created_at"); c.Auto != "" || c.Readonly || !c.Required {
		t.Errorf("auto: none turns the timestamp guess off: %+v", c)
	}
	if u.Column("company_id").Relation != nil {
		t.Error("type: int keeps company_id a plain number")
	}
	if strings.Join(u.ListColumns, ",") != "id,email" || contains(u.Guessed, "list_columns") {
		t.Errorf("list columns from the config: %v", u.ListColumns)
	}
}

func TestInitYAMLForRails(t *testing.T) {
	cfg := parse(t, "")
	m, err := Resolve(dbOf(cfg), railsy())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := ConfigYAML(cfg, "postgres://u@h/app", []Part{{Name: "test", Schema: railsy(), Model: m}})
	if err != nil {
		t.Fatal(err)
	}
	y := string(raw)
	for _, want := range []string{
		"schema_migrations: {hidden: true} # Rails bookkeeping, hidden by guess",
		"password_digest: {hidden: true} # string, looks like a secret, hidden by guess",
		"company_id: {label: Company, relation: {table: companies}} # int, link guessed from the name, shows name",
		"created_at: {label: Created at} # datetime, filled in on create",
		"orders_count: {label: Orders count} # int, a counter, read-only",
		"dob: {label: Date of birth} # date",
		"notable_id: {label: Notable ID} # int, points at different tables (with its _type), shown as is, required",
		"list_columns: [id, email, first_name, last_name, company_id, active, dob, created_at] # picked from 13 columns",
		"# Tabs on a record, from links in other tables: Users.",
	} {
		if !strings.Contains(y, want) {
			t.Errorf("missing %q in:\n%s", want, y)
		}
	}
}

func TestTabsAndLinkingTables(t *testing.T) {
	if got := tabLabel("Announcement read receipts", "Announcements"); got != "Read receipts" {
		t.Errorf("tab: %q", got)
	}
	if got := tabLabel("Orders", "Customers"); got != "Orders" {
		t.Errorf("nothing to drop: %q", got)
	}
	if got := tabLabel("Category items", "Categories"); got != "Items" {
		t.Errorf("-ies: %q", got)
	}
	link := func(n string) *Column { return &Column{Name: n, Relation: &config.Relation{Table: n}} }
	tags := &Table{PrimaryKey: "id", Columns: []*Column{{Name: "id"}, link("customer_id"), link("tag_id"), {Name: "created_at", Auto: "created"}}}
	if !linkingTable(tags) {
		t.Error("customer_tags links customers and tags")
	}
	orders := &Table{PrimaryKey: "id", Columns: []*Column{{Name: "id"}, link("customer_id"), link("referrer_id"), {Name: "total"}}}
	if linkingTable(orders) {
		t.Error("orders have their own data")
	}
}

// Dev mode shows what the guesses hide, marked, and turns on import and
// emptying; what the config hides stays hidden.
func TestDevModeShowsWhatGuessesHide(t *testing.T) {
	settings := dbOf(parse(t, "tables:\n  users:\n    columns:\n      last_sign_in_ip: {hidden: true}\n"))
	settings.ShowAll = true
	m, err := Resolve(settings, railsy())
	if err != nil {
		t.Fatal(err)
	}
	if sm := m.Table("schema_migrations"); sm == nil || !sm.HiddenByDefault {
		t.Errorf("schema_migrations: %+v", sm)
	}
	users := m.Table("users")
	if c := users.Column("password_digest"); c == nil || !c.HiddenByDefault {
		t.Errorf("password_digest: %+v", c)
	}
	if c := users.Column("email"); c == nil || c.HiddenByDefault {
		t.Errorf("email isn't hidden by default: %+v", c)
	}
	if users.Column("last_sign_in_ip") != nil {
		t.Error("the config hid last_sign_in_ip; dev mode keeps it hidden")
	}
	if !users.Import || !users.Empty {
		t.Errorf("import and emptying on: %v %v", users.Import, users.Empty)
	}
}

// A polymorphic *_id knows the *_type beside it, which names its table.
func TestPolymorphicColumnsKnowTheirType(t *testing.T) {
	m, err := Resolve(dbOf(parse(t, "")), railsy())
	if err != nil {
		t.Fatal(err)
	}
	notes := m.Table("notes")
	if c := notes.Column("notable_id"); c == nil || c.Polymorphic != "notable_type" {
		t.Errorf("notable_id: %+v", c)
	}
	if c := notes.Column("category_id"); c == nil || c.Polymorphic != "" {
		t.Errorf("category_id isn't polymorphic: %+v", c)
	}
}
