package config

import (
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestMinimalConfig(t *testing.T) {
	c, err := Parse([]byte("connect: sqlite:./app.db\n"))
	if err != nil {
		t.Fatal(err)
	}
	if c.ListenAddr() != "127.0.0.1:8080" {
		t.Errorf("without logins it should only listen locally, got %s", c.ListenAddr())
	}
	if c.AppLabel() != "Universal Admin" || c.DatabaseName() != "app" || c.DatabaseLabel("app") != "app" {
		t.Errorf("defaults: %q %q", c.AppLabel(), c.DatabaseName())
	}
}

func TestConnectRequired(t *testing.T) {
	_, err := Parse([]byte("label: X\n"))
	if err == nil || !strings.Contains(err.Error(), "connect is required") {
		t.Fatalf("got %v", err)
	}
}

func TestUnknownFieldRejected(t *testing.T) {
	_, err := Parse([]byte("connect: sqlite:a.db\ndatabases: {a: {tabels: {}}}\n"))
	if err == nil || !strings.Contains(err.Error(), "tabels") {
		t.Fatalf("a typo in a key should be reported, got %v", err)
	}
	_, err = Parse([]byte("connect: sqlite:a.db\ndatabases:\n  a:\n    tables:\n      t:\n        columns:\n          c: {lable: X}\n"))
	if err == nil || !strings.Contains(err.Error(), "line 7: databases.a.tables.t.columns.c.lable isn't a setting (did you mean label?)") {
		t.Errorf("a typo deep inside: %v", err)
	}
}

func TestEnvExpansion(t *testing.T) {
	t.Setenv("DB_PASS", "s3cret")
	c, err := Parse([]byte("connect: postgres://admin:${DB_PASS}@localhost/app\n"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Connect != "postgres://admin:s3cret@localhost/app" {
		t.Errorf("connect = %q", c.Connect)
	}
}

// Whatever the URL leaves out, the login page asks for.
func TestConnectURLDecidesTheLogin(t *testing.T) {
	cases := []struct {
		url   string
		asks  string
		picks bool
		local bool
		name  string
	}{
		{"postgres://ana:pw@db/shop", "", false, true, "shop"},
		{"postgres://ana:pw@db", "", true, true, ""},
		{"postgres://ana@db/shop", "password", false, false, "shop"},
		{"postgres://db/shop", "username,password", false, false, "shop"},
		{"mysql://db.internal:3306/shop", "username,password", false, false, "shop"},
		{"postgres://db", "username,password", true, false, ""},
		{"postgres://db/", "username,password", true, false, ""},
		{"postgres://", "server,username,password", true, true, ""},
		{"postgres:///shop", "server,username,password", false, true, "shop"},
		{"sqlite:./data/shop.db", "", false, true, "shop"},
	}
	for _, tc := range cases {
		c := &Config{Connect: tc.url}
		if got := strings.Join(c.Asks(), ","); got != tc.asks {
			t.Errorf("%s asks %q, want %q", tc.url, got, tc.asks)
		}
		if c.PicksDatabase() != tc.picks || c.LocalOnly() != tc.local || c.DatabaseName() != tc.name {
			t.Errorf("%s: picks %v local %v name %q", tc.url, c.PicksDatabase(), c.LocalOnly(), c.DatabaseName())
		}
	}
}

func TestURLForFillsInTheLogin(t *testing.T) {
	c := &Config{Connect: "postgres://localhost?sslmode=disable"}
	if got := c.URLFor(Login{Username: "ana", Password: "p@ss word"}, "shop"); got != "postgres://ana:p%40ss%20word@localhost/shop?sslmode=disable" {
		t.Errorf("got %s", got)
	}
	c = &Config{Connect: "postgres://"}
	if got := c.URLFor(Login{Server: "db:5433", Username: "ana", Password: "pw"}, "crm"); got != "postgres://ana:pw@db:5433/crm" {
		t.Errorf("typed server: %s", got)
	}
	c = &Config{Connect: "postgres://ana@db/shop"}
	if got := c.URLFor(Login{Username: "eve", Password: "pw"}, ""); got != "postgres://ana:pw@db/shop" {
		t.Errorf("the URL's account wins: %s", got)
	}
	if CheckServer("db.internal:5432") != nil || CheckServer("evil@x/y") == nil || CheckServer("") == nil {
		t.Error("server check")
	}
}

// With no config and no --db, the login page asks for everything, the
// database type too, and the admin is for this machine only.
func TestAnyServer(t *testing.T) {
	c := &Config{AnyServer: true}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(c.Asks(), ","); got != "system,server,username,password" {
		t.Errorf("asks %q", got)
	}
	if !c.PicksDatabase() || !c.LocalOnly() || !c.AsksServer() {
		t.Error("picks a database, this machine only")
	}
	l := Login{System: "mysql", Server: "db:3307", Username: "ana", Password: "pw"}
	if got := c.URLFor(l, "shop"); got != "mysql://ana:pw@db:3307/shop" {
		t.Errorf("url: %s", got)
	}
	if c.DriverFor(l) != "mysql" {
		t.Errorf("driver: %s", c.DriverFor(l))
	}
	if CheckSystem("sqlserver") != nil || CheckSystem("sqlite") == nil || CheckSystem("") == nil {
		t.Error("system check: servers only")
	}
	c.Listen = ":8080"
	if err := c.Validate(); err == nil || !strings.Contains(err.Error(), "reachable from other machines") {
		t.Errorf("listening for other machines: %v", err)
	}
	if err := (&Config{}).Validate(); err == nil {
		t.Error("a config without connect still fails")
	}
}

func TestLoginsListenPublicly(t *testing.T) {
	login := &Config{Connect: "postgres://localhost/app"}
	if login.ListenAddr() != ":8080" {
		t.Errorf("with logins it listens on all interfaces: %s", login.ListenAddr())
	}
}

func TestQuerySettings(t *testing.T) {
	c, err := Parse([]byte("connect: sqlite:a.db\n"))
	if err != nil {
		t.Fatal(err)
	}
	if c.QueryMode() != "read" || c.QueryLimit().String() != "30s" {
		t.Errorf("defaults: %s %s", c.QueryMode(), c.QueryLimit())
	}
	if _, err := Parse([]byte("connect: sqlite:a.db\nquery: everything\nquery_timeout: soon\n")); err == nil || !strings.Contains(err.Error(), "query:") || !strings.Contains(err.Error(), "query_timeout") {
		t.Errorf("bad query settings: %v", err)
	}
}

func TestMissingEnvReported(t *testing.T) {
	_, err := Parse([]byte("connect: postgres://a:${NOPE_NOT_SET}@h/d\n"))
	if err == nil || !strings.Contains(err.Error(), "NOPE_NOT_SET") {
		t.Fatalf("got %v", err)
	}
}

func TestPublicListenNeedsLogins(t *testing.T) {
	_, err := Parse([]byte("connect: sqlite:a.db\nlisten: 0.0.0.0:8080\n"))
	if err == nil || !strings.Contains(err.Error(), "nobody logs in") {
		t.Fatalf("got %v", err)
	}
	if _, err := Parse([]byte("connect: postgres://ana:pw@h/d\nlisten: :8080\n")); err == nil {
		t.Error("a fixed account must not listen publicly")
	}
	if _, err := Parse([]byte("connect: postgres://\nlisten: :8080\n")); err == nil || !strings.Contains(err.Error(), "names no server") {
		t.Errorf("a typed server must not listen publicly: %v", err)
	}
	if _, err := Parse([]byte("connect: postgres://h/d\nlisten: :8080\n")); err != nil {
		t.Errorf("logins may listen publicly: %v", err)
	}
	if _, err := Parse([]byte("connect: postgres://h\nlisten: :8080\n")); err != nil {
		t.Errorf("logins with a picker may listen publicly: %v", err)
	}
	if _, err := Parse([]byte("connect: sqlite:a.db\nlisten: localhost:9000\n")); err != nil {
		t.Fatalf("localhost is fine without logins: %v", err)
	}
}

// Settings for a database nobody can open are a mistake worth naming.
func TestSettingsForAnotherDatabase(t *testing.T) {
	_, err := Parse([]byte("connect: postgres://h/shop\ndatabases: {shop: {}, crm: {}}\n"))
	if err == nil || !strings.Contains(err.Error(), "databases.crm: connect names shop") {
		t.Errorf("got %v", err)
	}
	_, err = Parse([]byte("connect: postgres://h/shop\nonly_listed: true\n"))
	if err == nil || !strings.Contains(err.Error(), "under databases.shop") {
		t.Errorf("only_listed at the top with one database: %v", err)
	}
	c, err := Parse([]byte("connect: postgres://h\nonly_listed: true\ndatabases: {shop: {label: Main shop}, crm: {}}\n"))
	if err != nil || c.DatabaseLabel("shop") != "Main shop" || c.DatabaseLabel("crm") != "crm" {
		t.Errorf("several: %v", err)
	}
}

func TestDatabaseURL(t *testing.T) {
	cases := map[string]string{
		"sqlite:./app.db":             "sqlite",
		"postgresql://u:p@h/d":        "postgres",
		"MYSQL://u:p@tcp(h:3306)/d":   "mysql",
		"postgres://u:p@h:5432/d?x=1": "postgres",
	}
	for in, want := range cases {
		got, _, err := SplitDatabaseURL(in)
		if err != nil || got != want {
			t.Errorf("%s: got %q, %v", in, got, err)
		}
	}
	_, _, err := SplitDatabaseURL("oracle://scott:tiger@h/d")
	if err == nil {
		t.Error("unknown driver should fail")
	}
	_, _, err = SplitDatabaseURL("nodriver")
	if err == nil {
		t.Error("missing driver should fail")
	}
}

func TestRedactHidesPassword(t *testing.T) {
	got := redact("postgres://admin:s3cret@localhost/app")
	if strings.Contains(got, "s3cret") {
		t.Errorf("password leaked: %s", got)
	}
}

func TestOrderAndOptions(t *testing.T) {
	src := `
connect: sqlite:a.db
databases:
  a:
    tables:
      zebras:
        label: Zebras
      apples:
        columns:
          status:
            type: enum
            options: [active, {value: 2, label: Banned}]
          role:
            type: enum
            options:
              - {value: 1, label: Admin}
              - 2
`
	c, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	d := c.DatabaseSettings("a")
	if strings.Join(d.Tables.Keys, ",") != "zebras,apples" {
		t.Errorf("order lost: %v", d.Tables.Keys)
	}
	apples, _ := d.Tables.Get("apples")
	status, _ := apples.Columns.Get("status")
	if status.Options[0].Value != "active" || status.Options[0].Label != "active" {
		t.Errorf("bare option: %+v", status.Options[0])
	}
	if status.Options[1].Value != 2 || status.Options[1].Label != "Banned" {
		t.Errorf("labeled option: %+v", status.Options[1])
	}
	role, _ := apples.Columns.Get("role")
	if role.Options[1].Value != 2 || role.Options[1].Label != "2" {
		t.Errorf("bare int option: %+v", role.Options[1])
	}
}

func TestDuplicateKeyRejected(t *testing.T) {
	_, err := Parse([]byte("connect: sqlite:a.db\ndatabases:\n  a:\n    tables:\n      t: {}\n      t: {}\n"))
	if err == nil {
		t.Fatal("duplicate table should fail")
	}
}

func TestBadColumnSettings(t *testing.T) {
	src := `
connect: sqlite:a.db
databases:
  a:
    tables:
      users:
        sort: name sideways
        columns:
          a: {type: money}
          b: {widget: slider}
          c: {filter: fuzzy}
          d: {relation: {display: name}}
    views:
      empty: {}
`
	_, err := Parse([]byte(src))
	if err == nil {
		t.Fatal("expected errors")
	}
	for _, want := range []string{`databases.a.tables.users.columns.a: unknown type "money"`, `unknown widget "slider"`, `unknown filter "fuzzy"`, "relation needs a table", "sort", "databases.a.views.empty"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing %q in:\n%v", want, err)
		}
	}
}

func TestMarshalKeepsOrder(t *testing.T) {
	var c Config
	c.Connect = "sqlite:a.db"
	d := &Database{}
	d.Tables.Set("b", &Table{Label: "B"})
	d.Tables.Set("a", &Table{Label: "A"})
	c.Databases.Set("a", d)
	out, err := yaml.Marshal(&c)
	if err != nil {
		t.Fatal(err)
	}
	back, err := Parse(out)
	if err != nil {
		t.Fatalf("output doesn't parse back: %v\n%s", err, out)
	}
	if strings.Join(back.DatabaseSettings("a").Tables.Keys, ",") != "b,a" {
		t.Errorf("round trip: %v\n%s", back.DatabaseSettings("a").Tables.Keys, out)
	}
}
