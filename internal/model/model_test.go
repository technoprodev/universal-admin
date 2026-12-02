package model

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/technoprodev/universal-admin/internal/config"
	"github.com/technoprodev/universal-admin/internal/dbschema"
)

// shop is a small store: outlets, customers who belong to an outlet and a
// membership tier, orders placed by customers, and a log table without a key.
func shop() *dbschema.Schema {
	id := func() *dbschema.Column {
		return &dbschema.Column{Name: "id", SQLType: "integer", Kind: dbschema.KindInt, AutoIncrement: true}
	}
	col := func(name string, k dbschema.Kind, nullable bool) *dbschema.Column {
		return &dbschema.Column{Name: name, SQLType: string(k), Kind: k, Nullable: nullable}
	}
	return &dbschema.Schema{Tables: []*dbschema.Table{
		{Name: "outlets", PrimaryKey: []string{"id"}, Columns: []*dbschema.Column{id(), col("city", dbschema.KindString, true), col("name", dbschema.KindString, false)}},
		{Name: "memberships", PrimaryKey: []string{"id"}, Columns: []*dbschema.Column{id(), col("tier", dbschema.KindInt, false), col("title", dbschema.KindString, false)}},
		{
			Name: "customers", PrimaryKey: []string{"id"},
			Columns: []*dbschema.Column{
				id(),
				col("email", dbschema.KindString, false),
				col("outlet_id", dbschema.KindInt, true),
				col("membership_id", dbschema.KindInt, true),
				{Name: "status", Kind: dbschema.KindEnum, EnumValues: []string{"active", "banned"}, HasDefault: true},
				col("notes", dbschema.KindText, true),
				{Name: "created_at", Kind: dbschema.KindDateTime, HasDefault: true},
			},
			ForeignKeys: []dbschema.ForeignKey{
				{Column: "outlet_id", RefTable: "outlets", RefColumn: "id"},
				{Column: "membership_id", RefTable: "memberships", RefColumn: "id"},
			},
		},
		{
			Name: "orders", PrimaryKey: []string{"id"},
			Columns: []*dbschema.Column{id(), col("customer_id", dbschema.KindInt, false), col("referrer_id", dbschema.KindInt, true), col("total", dbschema.KindDecimal, false)},
			ForeignKeys: []dbschema.ForeignKey{
				{Column: "customer_id", RefTable: "customers", RefColumn: "id"},
				{Column: "referrer_id", RefTable: "customers", RefColumn: "id"},
			},
		},
		{Name: "audit_log", Columns: []*dbschema.Column{col("message", dbschema.KindText, false)}},
	}}
}

// parse reads settings for the test database: yml is written as if it
// were the database's own block (tables, views, only_listed).
func parse(t *testing.T, yml string) *config.Config {
	t.Helper()
	var b strings.Builder
	b.WriteString("connect: sqlite:test.db\ndatabases:\n  test:\n")
	if strings.TrimSpace(yml) == "" {
		b.Reset()
		b.WriteString("connect: sqlite:test.db\n")
	}
	for _, line := range strings.Split(strings.Trim(yml, "\n"), "\n") {
		if strings.TrimSpace(yml) != "" {
			b.WriteString("    " + line + "\n")
		}
	}
	c, err := config.Parse([]byte(b.String()))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// dbOf is the test database's settings.
func dbOf(c *config.Config) *config.Database { return c.DatabaseSettings("test") }

func resolve(t *testing.T, yml string) *Model {
	t.Helper()
	m, err := Resolve(dbOf(parse(t, yml)), shop())
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestZeroConfigShowsEverything(t *testing.T) {
	m := resolve(t, "")
	if len(m.Tables) != 5 {
		t.Fatalf("want all 5 tables, got %d", len(m.Tables))
	}
	c := m.Table("customers")
	if c.Label != "Customers" || c.PrimaryKey != "id" || c.Display != "email" {
		t.Errorf("customers: label %q pk %q display %q", c.Label, c.PrimaryKey, c.Display)
	}
	outlet := c.Column("outlet_id")
	if outlet.Type != "relation" || outlet.Widget != "relation" || outlet.Filter != "in" || outlet.Label != "Outlet" {
		t.Errorf("outlet_id: %+v", outlet)
	}
	if outlet.Relation.Table != "outlets" || outlet.Relation.Key != "id" || outlet.Relation.Display != "name" {
		t.Errorf("outlet relation: %+v", outlet.Relation)
	}
	if got := c.Column("membership_id").Relation.Display; got != "title" {
		t.Errorf("membership display = %q, want title", got)
	}
	if id := c.Column("id"); !id.Readonly || id.Required || id.Label != "ID" {
		t.Errorf("id: %+v", id)
	}
	if e := c.Column("email"); !e.Required || e.Readonly {
		t.Errorf("email: %+v", e)
	}
	if s := c.Column("status"); s.Type != "enum" || s.Widget != "select" || len(s.Options) != 2 || s.Required {
		t.Errorf("status: %+v", s)
	}
	if strings.Contains(strings.Join(c.ListColumns, ","), "notes") {
		t.Errorf("long text should stay out of the list: %v", c.ListColumns)
	}
	if c.Sort != (Sort{Column: "id", Desc: true}) {
		t.Errorf("sort = %+v", c.Sort)
	}
	if c.Permissions != (Permissions{true, true, true, true}) {
		t.Errorf("permissions = %+v", c.Permissions)
	}
}

func TestRelatedAutoDetected(t *testing.T) {
	m := resolve(t, "")
	rel := m.Table("customers").Related
	if len(rel) != 2 {
		t.Fatalf("want orders twice (customer and referrer), got %+v", rel)
	}
	if rel[0].Label != "Orders (Customer)" || rel[1].Label != "Orders (Referrer)" {
		t.Errorf("labels should tell the two apart: %+v", rel)
	}
	if got := m.Table("outlets").Related; len(got) != 1 || got[0].Table != "customers" || got[0].Via != "outlet_id" || got[0].Label != "Customers" {
		t.Errorf("outlets related: %+v", got)
	}
}

func TestTableWithoutKeyIsReadOnly(t *testing.T) {
	log := resolve(t, "").Table("audit_log")
	if log.Permissions.Update || log.Permissions.Delete || !log.Permissions.Create {
		t.Errorf("permissions = %+v", log.Permissions)
	}
	if log.Display != "" || log.Sort.Column != "" {
		t.Errorf("display %q sort %+v", log.Display, log.Sort)
	}
}

func TestConfigOverrides(t *testing.T) {
	m := resolve(t, `
tables:
  orders:
    label: Sales
    sort: total desc
    list_columns: [total, customer_id]
    permissions: {delete: false}
  customers:
    columns:
      notes: {hidden: true}
      email: {label: E-mail, readonly: true, filter: equals}
      status:
        options: [{value: active, label: Active}, {value: banned, label: Banned}]
      outlet_id: {relation: {table: outlets, display: city}}
    bulk_edit: [status, outlet_id]
`)
	if m.Tables[0].Name != "orders" || m.Tables[1].Name != "customers" {
		t.Errorf("listed tables should come first: %s, %s", m.Tables[0].Name, m.Tables[1].Name)
	}
	o := m.Table("orders")
	if o.Label != "Sales" || o.Sort != (Sort{"total", true}) || strings.Join(o.ListColumns, ",") != "total,customer_id" || o.Permissions.Delete {
		t.Errorf("orders: %+v", o)
	}
	c := m.Table("customers")
	if c.Column("notes") != nil {
		t.Error("hidden column still there")
	}
	if e := c.Column("email"); e.Label != "E-mail" || !e.Readonly || e.Filter != "equals" || e.Widget != "text" {
		t.Errorf("email: %+v", e)
	}
	if s := c.Column("status"); s.Options[0].Label != "Active" {
		t.Errorf("status options: %+v", s.Options)
	}
	if d := c.Column("outlet_id").Relation.Display; d != "city" {
		t.Errorf("outlet display = %q", d)
	}
	if strings.Join(c.BulkEdit, ",") != "status,outlet_id" {
		t.Errorf("bulk edit = %v", c.BulkEdit)
	}
}

func TestBulkEditGuessedUnlessTheConfigSays(t *testing.T) {
	// Without a config: every choice and link people may change; not the
	// key, the email (text) or created_at (filled in).
	if got := strings.Join(resolve(t, "").Table("customers").BulkEdit, ","); got != "outlet_id,membership_id,status" {
		t.Errorf("guessed bulk edit = %q", got)
	}
	if g := resolve(t, "").Table("customers").Guessed; !slices.Contains(g, "bulk_edit") {
		t.Errorf("the guess isn't marked as one: %v", g)
	}
	// Read-only columns are left out of the guess.
	if got := strings.Join(resolve(t, "tables:\n  customers:\n    columns:\n      status: {readonly: true}\n").Table("customers").BulkEdit, ","); got != "outlet_id,membership_id" {
		t.Errorf("with status read-only = %q", got)
	}
	// The config decides when it says, and [] turns it off.
	if got := strings.Join(resolve(t, "tables:\n  customers:\n    bulk_edit: [status]\n").Table("customers").BulkEdit, ","); got != "status" {
		t.Errorf("config's bulk edit = %q", got)
	}
	if got := resolve(t, "tables:\n  customers:\n    bulk_edit: []\n").Table("customers").BulkEdit; len(got) != 0 {
		t.Errorf("bulk_edit: [] should turn it off, got %v", got)
	}
}

func TestARowWithNoNameIsNamedByItsLinks(t *testing.T) {
	s := shop()
	s.Tables = append(s.Tables, &dbschema.Table{
		Name: "project_members", PrimaryKey: []string{"id"},
		Columns: []*dbschema.Column{
			{Name: "id", SQLType: "integer", Kind: dbschema.KindInt, AutoIncrement: true},
			{Name: "customer_id", SQLType: "integer", Kind: dbschema.KindInt},
			{Name: "outlet_id", SQLType: "integer", Kind: dbschema.KindInt},
		},
		ForeignKeys: []dbschema.ForeignKey{
			{Column: "customer_id", RefTable: "customers", RefColumn: "id"},
			{Column: "outlet_id", RefTable: "outlets", RefColumn: "id"},
		},
	})
	m, err := Resolve(dbOf(parse(t, "")), s)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(m.Table("project_members").NameFrom, ","); got != "customer_id,outlet_id" {
		t.Errorf("a linking row's name = %q, want its two links", got)
	}
	// A row with a name of its own, or more than links, keeps its name.
	if got := m.Table("customers").NameFrom; len(got) != 0 {
		t.Errorf("customers have a name (email), got %v", got)
	}
	if got := m.Table("orders").NameFrom; len(got) != 0 {
		t.Errorf("an order is more than its links (it has a total): keep 'Order 12', got %v", got)
	}
}

func TestHiddenTableDropsRelations(t *testing.T) {
	m := resolve(t, "tables:\n  outlets: {hidden: true}\n")
	if m.Table("outlets") != nil {
		t.Fatal("hidden table still listed")
	}
	o := m.Table("customers").Column("outlet_id")
	if o.Relation != nil || o.Type != "int" {
		t.Errorf("a relation to a hidden table must fall back to the raw value: %+v", o)
	}
}

func TestOnlyListed(t *testing.T) {
	m := resolve(t, "only_listed: true\ntables:\n  customers: {}\n  outlets: {}\n")
	if len(m.Tables) != 2 {
		t.Fatalf("got %d tables", len(m.Tables))
	}
	if m.Table("customers").Column("membership_id").Relation != nil {
		t.Error("memberships isn't listed, so the relation should fall back")
	}
}

func TestTypeOverrideDropsForeignKey(t *testing.T) {
	m := resolve(t, "tables:\n  customers:\n    columns:\n      outlet_id: {type: int}\n")
	if c := m.Table("customers").Column("outlet_id"); c.Relation != nil || c.Type != "int" || c.Widget != "number" {
		t.Errorf("outlet_id: %+v", c)
	}
}

func TestManualRelationWithoutForeignKey(t *testing.T) {
	m := resolve(t, "tables:\n  orders:\n    columns:\n      total: {relation: {table: memberships, key: tier}}\n")
	c := m.Table("orders").Column("total")
	if c.Type != "relation" || c.Relation.Key != "tier" || c.Relation.Display != "title" {
		t.Errorf("total: %+v %+v", c, c.Relation)
	}
}

func TestExplicitRelated(t *testing.T) {
	m := resolve(t, "tables:\n  customers:\n    related:\n      - {table: orders, via: customer_id, label: Purchases}\n")
	rel := m.Table("customers").Related
	if len(rel) != 1 || rel[0].Label != "Purchases" {
		t.Errorf("related = %+v", rel)
	}
	m = resolve(t, "tables:\n  customers:\n    related: []\n")
	if len(m.Table("customers").Related) != 0 {
		t.Error("an empty list should turn related lists off")
	}
}

func TestViews(t *testing.T) {
	m := resolve(t, `
views:
  sales_by_city:
    table: orders
    columns: [id, total, customers.email, outlets.city, memberships.title]
`)
	if len(m.Views) != 1 {
		t.Fatalf("views = %+v", m.Views)
	}
	v := m.Views[0]
	if v.Label != "Sales by city" || v.Table != "orders" || len(v.Columns) != 5 {
		t.Fatalf("view: %+v", v)
	}
	city := v.Columns[3]
	if city.Table != "outlets" || city.Column != "city" || strings.Join(city.Path, ">") != "orders.customer_id>customers.outlet_id" {
		t.Errorf("city: %+v", city)
	}
	if city.Label != "Outlet city" {
		t.Errorf("city label = %q", city.Label)
	}
	if id := v.Columns[0]; id.Table != "orders" || len(id.Path) != 0 || id.Label != "ID" {
		t.Errorf("id: %+v", id)
	}
}

func TestErrorsAreAllReported(t *testing.T) {
	cfg := parse(t, `
tables:
  ghosts: {}
  customers:
    sort: missing
    list_columns: [nope]
    bulk_edit: [id, email]
    columns:
      shoe_size: {}
      outlet_id: {relation: {table: outlets, display: zip}}
      email: {options: [a]}
    related: [{table: orders, via: nobody}]
views:
  bad: {table: orders, columns: [planets.name]}
`)
	_, err := Resolve(dbOf(cfg), shop())
	if err == nil {
		t.Fatal("expected errors")
	}
	for _, want := range []string{
		"tables.ghosts: no such table",
		"tables.customers.columns.shoe_size: no such column",
		`relation.display: outlets has no column "zip"`,
		`sort: no such column "missing"`,
		`list_columns: no such column "nope"`,
		"bulk_edit: id is readonly",
		"bulk_edit: email is string",
		"options only apply to enum",
		`orders has no column "nobody"`,
		"planets can't be reached",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing %q in:\n%v", want, err)
		}
	}
}

// TestJSONNamesAreLowercase guards the contract with the web app: a Go
// field without a json name goes out capitalized ("Table"), and the app,
// which reads "table", silently gets nothing.
func TestJSONNamesAreLowercase(t *testing.T) {
	m := resolve(t, "views:\n  v: {table: orders, columns: [total, customers.email]}\ntables:\n  customers:\n    columns:\n      status: {type: enum, options: [a]}\n")
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	var walk func(path string, v any)
	walk = func(path string, v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, child := range x {
				if k != "" && unicode.IsUpper(rune(k[0])) {
					t.Errorf("%s.%s: JSON names must be lowercase", path, k)
				}
				walk(path+"."+k, child)
			}
		case []any:
			for _, child := range x {
				walk(path+"[]", child)
			}
		}
	}
	walk("model", doc)
}

func TestHumanize(t *testing.T) {
	cases := map[string]string{
		"created_at": "Created at",
		"orderItems": "Order items",
		"id":         "ID",
		"api_key":    "API key",
		"user-roles": "User roles",
		"Line2":      "Line2",
		"__weird__":  "Weird",
		"":           "",
	}
	for in, want := range cases {
		if got := Humanize(in); got != want {
			t.Errorf("Humanize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestGroupedViews(t *testing.T) {
	m := resolve(t, `
views:
  by_city: {table: orders, group_by: outlets.city, columns: [count, sum(total), avg(total), max(customers.email)]}
`)
	v := m.Views[0]
	if v.GroupBy == nil || v.GroupBy.Label != "Outlet city" || len(v.Columns) != 4 {
		t.Fatalf("view: %+v", v)
	}
	labels := []string{}
	for _, c := range v.Columns {
		labels = append(labels, c.Label+"/"+c.Aggregate+"/"+c.Type)
	}
	if strings.Join(labels, ", ") != "Orders/count/int, Sum of total/sum/decimal, Average total/avg/decimal, Highest customer email/max/string" {
		t.Errorf("columns: %v", labels)
	}
	_, err := Resolve(dbOf(parse(t, `
views:
  a: {table: orders, group_by: outlets.city, columns: [total]}
  b: {table: orders, columns: [count]}
  c: {table: orders, group_by: outlets.city, columns: [sum(customers.email)]}
`)), shop())
	for _, want := range []string{"views.a.columns: total: a view with group_by shows totals", "views.b.columns: count is a total, for a view with group_by", "views.c.columns: sum(customers.email) adds up customers.email, which isn't a number"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("missing %q in %v", want, err)
		}
	}
}
