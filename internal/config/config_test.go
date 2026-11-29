package config

import (
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestMinimalConfig(t *testing.T) {
	c, err := Parse([]byte("database: sqlite:./app.db\n"))
	if err != nil {
		t.Fatal(err)
	}
	if c.ListenAddr() != "127.0.0.1:8080" {
		t.Errorf("without users it should only listen locally, got %s", c.ListenAddr())
	}
}

func TestDatabaseRequired(t *testing.T) {
	_, err := Parse([]byte("app_name: X\n"))
	if err == nil || !strings.Contains(err.Error(), "database is required") {
		t.Fatalf("got %v", err)
	}
}

func TestUnknownFieldRejected(t *testing.T) {
	_, err := Parse([]byte("database: sqlite:a.db\ntabels: {}\n"))
	if err == nil || !strings.Contains(err.Error(), "tabels") {
		t.Fatalf("a typo in a key should be reported, got %v", err)
	}
}

func TestEnvExpansion(t *testing.T) {
	t.Setenv("DB_PASS", "s3cret")
	c, err := Parse([]byte("database: postgres://admin:${DB_PASS}@localhost/app\n"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Database != "postgres://admin:s3cret@localhost/app" {
		t.Errorf("database = %q", c.Database)
	}
}

func TestLoginMode(t *testing.T) {
	for url, want := range map[string]bool{
		"postgres://localhost/app":        true,
		"mysql://db.internal:3306/shop":   true,
		"postgres://ana:pw@localhost/app": false,
		"postgres://ana@localhost/app":    false,
		"sqlite:./app.db":                 false,
	} {
		c := &Config{Database: url}
		if got := c.LoginRequired(); got != want {
			t.Errorf("%s: login %v, want %v", url, got, want)
		}
	}
	login := &Config{Database: "postgres://localhost/app"}
	if login.ListenAddr() != ":8080" {
		t.Errorf("with logins it listens on all interfaces: %s", login.ListenAddr())
	}
	if got := login.DatabaseAs("ana", "p@ss word"); got != "postgres://ana:p%40ss%20word@localhost/app" {
		t.Errorf("DatabaseAs = %s", got)
	}
}

func TestQuerySettings(t *testing.T) {
	c, err := Parse([]byte("database: sqlite:a.db\n"))
	if err != nil {
		t.Fatal(err)
	}
	if c.QueryMode() != "read" || c.QueryLimit().String() != "30s" {
		t.Errorf("defaults: %s %s", c.QueryMode(), c.QueryLimit())
	}
	if _, err := Parse([]byte("database: sqlite:a.db\nquery: everything\nquery_timeout: soon\n")); err == nil || !strings.Contains(err.Error(), "query:") || !strings.Contains(err.Error(), "query_timeout") {
		t.Errorf("bad query settings: %v", err)
	}
}

func TestMissingEnvReported(t *testing.T) {
	_, err := Parse([]byte("database: postgres://a:${NOPE_NOT_SET}@h/d\n"))
	if err == nil || !strings.Contains(err.Error(), "NOPE_NOT_SET") {
		t.Fatalf("got %v", err)
	}
}

func TestPublicListenNeedsLogins(t *testing.T) {
	_, err := Parse([]byte("database: sqlite:a.db\nlisten: 0.0.0.0:8080\n"))
	if err == nil || !strings.Contains(err.Error(), "nobody logs in") {
		t.Fatalf("got %v", err)
	}
	if _, err := Parse([]byte("database: postgres://ana:pw@h/d\nlisten: :8080\n")); err == nil {
		t.Error("a fixed account must not listen publicly")
	}
	if _, err := Parse([]byte("database: postgres://h/d\nlisten: :8080\n")); err != nil {
		t.Errorf("logins may listen publicly: %v", err)
	}
	if _, err := Parse([]byte("database: sqlite:a.db\nlisten: localhost:9000\n")); err != nil {
		t.Fatalf("localhost is fine without logins: %v", err)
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
database: sqlite:a.db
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
	if strings.Join(c.Tables.Keys, ",") != "zebras,apples" {
		t.Errorf("order lost: %v", c.Tables.Keys)
	}
	apples, _ := c.Tables.Get("apples")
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
	_, err := Parse([]byte("database: sqlite:a.db\ntables:\n  a: {}\n  a: {}\n"))
	if err == nil {
		t.Fatal("duplicate table should fail")
	}
}

func TestBadColumnSettings(t *testing.T) {
	src := `
database: sqlite:a.db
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
	for _, want := range []string{`unknown type "money"`, `unknown widget "slider"`, `unknown filter "fuzzy"`, "relation needs a table", "sort", "views.empty"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing %q in:\n%v", want, err)
		}
	}
}

func TestMarshalKeepsOrder(t *testing.T) {
	var c Config
	c.Database = "sqlite:a.db"
	c.Tables.Set("b", &Table{Label: "B"})
	c.Tables.Set("a", &Table{Label: "A"})
	out, err := yaml.Marshal(&c)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if strings.Index(s, "b:") > strings.Index(s, "a:") {
		t.Errorf("order lost:\n%s", s)
	}
	back, err := Parse(out)
	if err != nil {
		t.Fatalf("output doesn't parse back: %v\n%s", err, s)
	}
	if strings.Join(back.Tables.Keys, ",") != "b,a" {
		t.Errorf("round trip: %v", back.Tables.Keys)
	}
}
