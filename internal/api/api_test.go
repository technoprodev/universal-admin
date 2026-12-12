package api_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/technoprodev/universal-admin/internal/api"
	"github.com/technoprodev/universal-admin/internal/config"
	"github.com/technoprodev/universal-admin/internal/db"
	"github.com/technoprodev/universal-admin/internal/pagebase"
	"github.com/technoprodev/universal-admin/internal/testdb"
	"github.com/technoprodev/universal-admin/internal/workspace"
)

type client struct {
	t    *testing.T
	base string
	http *http.Client
}

type reply struct {
	Status int
	Body   map[string]any
}

func (c *client) do(method, path, body string) reply {
	c.t.Helper()
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req, _ := http.NewRequest(method, c.base+path, rd)
	if method != http.MethodGet {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		c.t.Fatal(err)
	}
	// Every exchange in these tests is held to the API contract.
	checkContract(c.t, method, strings.SplitN(path, "?", 2)[0], body, res.StatusCode, raw)
	var out map[string]any
	json.Unmarshal(raw, &out)
	return reply{res.StatusCode, out}
}

// start serves the API for a config, as the program does.
func start(t *testing.T, cfg *config.Config) *client {
	t.Helper()
	accounts, err := workspace.New(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(accounts.Close)
	web := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if base, ok := pagebase.From(r); ok {
			io.WriteString(w, "app at "+base)
			return
		}
		io.WriteString(w, "app")
	})
	srv := httptest.NewServer(api.New(cfg, accounts, web, nil, slog.New(slog.NewTextHandler(io.Discard, nil))))
	t.Cleanup(srv.Close)
	jar, _ := cookiejar.New(nil)
	return &client{t: t, base: srv.URL, http: &http.Client{Jar: jar}}
}

// serve starts the API on a fresh SQLite shop, where nobody logs in. The
// store tests already cover every engine; these tests are about HTTP.
func serve(t *testing.T, extraConfig string) *client {
	t.Helper()
	e := testdb.Engines(t)[0]
	testdb.Open(t, e)
	cfg, err := config.Parse([]byte("connect: " + e.URL + "\n" + extraConfig))
	if err != nil {
		t.Fatal(err)
	}
	return start(t, cfg)
}

// serveSettings is serve with settings for the shop database, written as
// its own block (tables, views).
func serveSettings(t *testing.T, settings string) *client {
	t.Helper()
	e := testdb.Engines(t)[0]
	name := (&config.Config{Connect: e.URL}).DatabaseName()
	var b strings.Builder
	b.WriteString("databases:\n  " + name + ":\n")
	for _, line := range strings.Split(strings.Trim(settings, "\n"), "\n") {
		b.WriteString("    " + line + "\n")
	}
	return serve(t, b.String())
}

// serveLogins starts the API on a MySQL or Postgres shop with the account
// left out of the URL, so people log in with database accounts.
func serveLogins(t *testing.T, e testdb.Engine, extraConfig string) *client {
	t.Helper()
	testdb.Open(t, e)
	u, err := url.Parse(e.URL)
	if err != nil {
		t.Fatal(err)
	}
	u.User = nil
	cfg, err := config.Parse([]byte("connect: '" + u.String() + "'\n" + extraConfig))
	if err != nil {
		t.Fatal(err)
	}
	return start(t, cfg)
}

// serveYAML starts the API with a whole config.
func serveYAML(t *testing.T, text string) *client {
	t.Helper()
	cfg, err := config.Parse([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return start(t, cfg)
}

// serverURL is an engine's URL with no account and no database: people log
// in, then pick a database.
func serverURL(t *testing.T, e testdb.Engine) *url.URL {
	testdb.Open(t, e)
	u, err := url.Parse(e.URL)
	if err != nil {
		t.Fatal(err)
	}
	u.User, u.Path = nil, ""
	return u
}

const readerLogin = `{"username":"ua_reader","password":"reader-pass"}`

// loginEngines are the engines with accounts that are available.
func loginEngines(t *testing.T) []testdb.Engine {
	var out []testdb.Engine
	for _, e := range testdb.Engines(t) {
		if e.Name != "sqlite" {
			out = append(out, e)
		}
	}
	if len(out) == 0 {
		t.Skip("logging in needs MySQL or Postgres: set UA_TEST_MYSQL or UA_TEST_POSTGRES (scripts/test.sh does)")
	}
	return out
}

func tableNames(r reply) string {
	var names []string
	for _, t := range r.Body["tables"].([]any) {
		names = append(names, t.(map[string]any)["name"].(string))
	}
	return strings.Join(names, ",")
}

func TestWithoutLoginsEverythingIsOpen(t *testing.T) {
	c := serve(t, "")
	s := c.do("GET", "/api/session", "")
	if s.Status != 200 || s.Body["login_required"] != false || s.Body["user"] != nil || s.Body["app_name"] != "Universal Admin" {
		t.Errorf("session: %+v", s)
	}
	if r := c.do("GET", "/api/schema", ""); r.Status != 200 || len(r.Body["tables"].([]any)) != 8 {
		t.Errorf("schema: %d", r.Status)
	}
	if r := c.do("POST", "/api/login", `{"username":"a","password":"b"}`); r.Status != 400 {
		t.Errorf("login without logins: %+v", r)
	}
	if r := c.do("GET", "/api/setup", ""); r.Status != 200 || r.Body["login"].(map[string]any)["mode"] != "none" {
		t.Errorf("setup: %+v", r.Body["login"])
	}
}

// Logging in is Adminer's way: a database account, checked by the database,
// whose own rights decide what the admin shows and allows.
func TestLoginWithADatabaseAccount(t *testing.T) {
	for _, e := range loginEngines(t) {
		t.Run(e.Name, func(t *testing.T) {
			c := serveLogins(t, e, "")
			if r := c.do("GET", "/api/session", ""); r.Body["login_required"] != true || r.Body["user"] != nil || r.Body["version"] != nil {
				t.Errorf("session before login (no version for strangers): %+v", r)
			}
			if r := c.do("GET", "/api/schema", ""); r.Status != 401 {
				t.Errorf("schema before login: %d", r.Status)
			}
			if r := c.do("POST", "/api/login", `{"username":"ua_reader","password":"wrong"}`); r.Status != 401 || r.Body["error"] != "wrong username or password" {
				t.Errorf("wrong password: %+v", r)
			}
			if r := c.do("POST", "/api/login", `{"username":"ua_reader","password":"reader-pass"}`); r.Status != 200 || r.Body["user"] != "ua_reader" {
				t.Fatalf("login: %+v", r)
			}
			if r := c.do("GET", "/api/session", ""); r.Body["user"] != "ua_reader" || r.Body["version"] == nil {
				t.Errorf("session after login: %+v", r)
			}

			// The account may read customers and outlets, and nothing else.
			if r := c.do("GET", "/api/schema", ""); r.Status != 200 || tableNames(r) != "customers,outlets" {
				t.Errorf("schema shows what the account may read: %s", tableNames(r))
			}
			r := c.do("POST", "/api/tables/customers/list", `{"sort": {"column": "id"}}`)
			if r.Status != 200 || r.Body["total"] != 3.0 {
				t.Fatalf("list: %+v", r)
			}
			first := r.Body["rows"].([]any)[0].(map[string]any)
			if first["labels"].(map[string]any)["outlet_id"] != "Downtown" {
				t.Errorf("a link to a table it may read shows its name: %+v", first)
			}
			// It may change customers, not add or delete them.
			if r := c.do("PATCH", "/api/tables/customers/rows/3", `{"notes": "by the reader"}`); r.Status != 200 {
				t.Errorf("update, which it may: %+v", r)
			}
			if r := c.do("DELETE", "/api/tables/customers/rows/3", ""); r.Status != 403 || !strings.Contains(r.Body["error"].(string), "database account") {
				t.Errorf("delete, which it may not: %+v", r)
			}
			if r := c.do("POST", "/api/tables/customers/rows", `{"email": "new@x.com"}`); r.Status != 403 {
				t.Errorf("create, which it may not: %+v", r)
			}
			if r := c.do("GET", "/api/setup", ""); r.Body["login"].(map[string]any)["mode"] != "accounts" || r.Body["login"].(map[string]any)["account"] != "ua_reader" {
				t.Errorf("setup: %+v", r.Body["login"])
			}

			c.do("POST", "/api/logout", "")
			if r := c.do("GET", "/api/schema", ""); r.Status != 401 {
				t.Errorf("schema after logout: %d", r.Status)
			}
		})
	}
}

func TestSuperusersAreRefusedUnlessAllowed(t *testing.T) {
	for _, e := range loginEngines(t) {
		t.Run(e.Name, func(t *testing.T) {
			u, _ := url.Parse(e.URL)
			pass, _ := u.User.Password()
			body := `{"username":"` + u.User.Username() + `","password":"` + pass + `"}`
			c := serveLogins(t, e, "")
			if r := c.do("POST", "/api/login", body); r.Status != 403 || !strings.Contains(r.Body["error"].(string), "superuser") {
				t.Errorf("superuser login: %+v", r)
			}
			c = serveLogins(t, e, "allow_superuser: true\n")
			if r := c.do("POST", "/api/login", body); r.Status != 200 {
				t.Errorf("superuser login when allowed: %+v", r)
			}
		})
	}
}

func TestManyWrongPasswordsWait(t *testing.T) {
	e := loginEngines(t)[0]
	c := serveLogins(t, e, "")
	for i := 0; i < 5; i++ {
		c.do("POST", "/api/login", `{"username":"ua_reader","password":"nope"}`)
	}
	if r := c.do("POST", "/api/login", `{"username":"ua_reader","password":"reader-pass"}`); r.Status != 429 {
		t.Errorf("the sixth try waits, even with the right password: %+v", r)
	}
}

func TestForgedCookieRejected(t *testing.T) {
	e := loginEngines(t)[0]
	c := serveLogins(t, e, "")
	req, _ := http.NewRequest("GET", c.base+"/api/schema", nil)
	req.AddCookie(&http.Cookie{Name: "ua_session", Value: "dWFfcmVhZGVy.forged"})
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 401 {
		t.Errorf("forged cookie: %d", res.StatusCode)
	}
}

func TestNonJSONWritesRefused(t *testing.T) {
	c := serve(t, "")
	for _, ct := range []string{"application/x-www-form-urlencoded", "text/plain", ""} {
		req, _ := http.NewRequest("DELETE", c.base+"/api/tables/orders/rows/3", nil)
		if ct != "" {
			req.Header.Set("Content-Type", ct)
		}
		res, err := c.http.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusUnsupportedMediaType {
			t.Errorf("%q: %d", ct, res.StatusCode)
		}
	}
	if r := c.do("GET", "/api/tables/orders/rows/3", ""); r.Status != 200 {
		t.Error("the order must still be there")
	}
}

func TestEndpoints(t *testing.T) {
	c := serveSettings(t, "tables:\n  customers:\n    columns:\n      status: {type: enum, options: [active, banned]}\n    bulk_edit: [status]\nviews:\n  sales: {table: orders, columns: [total, customers.email]}\n")

	r := c.do("POST", "/api/tables/customers/list", `{"filters": {"status": ["active"]}, "sort": {"column": "id"}}`)
	if r.Status != 200 || r.Body["total"] != 2.0 {
		t.Fatalf("list: %+v", r)
	}
	if r := c.do("POST", "/api/tables/customers/list", ""); r.Status != 200 || r.Body["total"] != 3.0 {
		t.Errorf("list without a body: %+v", r)
	}
	if r := c.do("POST", "/api/tables/customers/list", `{"filters": {"nope": 1}}`); r.Status != 400 || !strings.Contains(r.Body["error"].(string), "nope") {
		t.Errorf("bad filter: %+v", r)
	}
	if r := c.do("POST", "/api/tables/planets/list", "{}"); r.Status != 404 {
		t.Errorf("unknown table: %+v", r)
	}

	r = c.do("POST", "/api/tables/customers/rows", `{"email": "dodi@x.com", "outlet_id": 2}`)
	if r.Status != 201 || r.Body["labels"].(map[string]any)["outlet_id"] != "Airport" {
		t.Fatalf("create: %+v", r)
	}
	if r := c.do("POST", "/api/tables/customers/rows", `{"status": "gone"}`); r.Status != 400 || r.Body["fields"].(map[string]any)["email"] != "is required" {
		t.Errorf("create with errors: %+v", r)
	}
	if r := c.do("POST", "/api/tables/customers/rows", `{"email": "ana@x.com"}`); r.Status != 400 || r.Body["fields"].(map[string]any)["email"] != `Another row already has "ana@x.com".` {
		t.Errorf("duplicate: %+v", r)
	}
	if r := c.do("POST", "/api/tables/customers/rows", `{not json`); r.Status != 400 {
		t.Errorf("bad json: %+v", r)
	}

	if r := c.do("GET", "/api/tables/customers/rows/4", ""); r.Status != 200 || r.Body["values"].(map[string]any)["email"] != "dodi@x.com" {
		t.Errorf("get: %+v", r)
	}
	if r := c.do("PATCH", "/api/tables/customers/rows/4", `{"notes": "hi"}`); r.Status != 200 || r.Body["values"].(map[string]any)["notes"] != "hi" {
		t.Errorf("update: %+v", r)
	}
	if r := c.do("DELETE", "/api/tables/customers/rows/1", ""); r.Status != 409 {
		t.Errorf("delete with orders: %+v", r)
	}
	if r := c.do("DELETE", "/api/tables/customers/rows/4", ""); r.Status != 200 {
		t.Errorf("delete: %+v", r)
	}
	if r := c.do("GET", "/api/tables/customers/rows/4", ""); r.Status != 404 {
		t.Errorf("get deleted: %+v", r)
	}
	if r := c.do("PATCH", "/api/tables/audit_log/rows/1", `{"message": "x"}`); r.Status != 403 {
		t.Errorf("table without a key: %+v", r)
	}

	if r := c.do("POST", "/api/tables/customers/bulk", `{"ids": [1, 3], "set": {"status": "banned"}}`); r.Status != 200 || r.Body["affected"] != 2.0 {
		t.Errorf("bulk set: %+v", r)
	}
	if r := c.do("POST", "/api/tables/orders/bulk", `{"ids": [3], "delete": true}`); r.Status != 200 || r.Body["affected"] != 1.0 {
		t.Errorf("bulk delete: %+v", r)
	}
	if r := c.do("POST", "/api/tables/orders/bulk", `{"ids": [1], "delete": true, "set": {"total": 1}}`); r.Status != 400 {
		t.Errorf("both: %+v", r)
	}

	r = c.do("GET", "/api/tables/customers/columns/outlet_id/options?q=port", "")
	if opts := r.Body["options"].([]any); r.Status != 200 || len(opts) != 1 || opts[0].(map[string]any)["label"] != "Airport" || r.Body["more"] != false {
		t.Errorf("options search: %+v", r)
	}
	r = c.do("GET", "/api/tables/customers/columns/outlet_id/options?ids=1,3", "")
	if opts := r.Body["options"].([]any); len(opts) != 2 {
		t.Errorf("options by ids: %+v", r)
	}

	r = c.do("POST", "/api/views/sales/list", `{"search": "ana"}`) // budi's only order was bulk deleted above
	if r.Status != 200 || r.Body["total"] != 2.0 {
		t.Errorf("view: %+v", r)
	}

	if r := c.do("GET", "/api/nothing", ""); r.Status != 404 || r.Body["error"] == nil {
		t.Errorf("unknown endpoint: %+v", r)
	}
}

func TestWebAppServedOutsideAPI(t *testing.T) {
	c := serve(t, "")
	res, err := c.http.Get(c.base + "/tables/customers")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if string(b) != "app" {
		t.Errorf("got %q", b)
	}
}

// Without a login, only requests from this computer get in: not through a
// proxy or tunnel, and not from a web page that renamed 127.0.0.1.
func TestWithoutLoginsOnlyThisMachineGetsIn(t *testing.T) {
	c := serve(t, "")
	get := func(host string, header ...string) int {
		req, _ := http.NewRequest("GET", c.base+"/api/session", nil)
		if host != "" {
			req.Host = host
		}
		if len(header) == 2 {
			req.Header.Set(header[0], header[1])
		}
		res, err := c.http.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if s := get(""); s != 200 {
		t.Errorf("127.0.0.1: %d", s)
	}
	if s := get("localhost:8080"); s != 200 {
		t.Errorf("localhost: %d", s)
	}
	if s := get("evil.example:8080"); s != 403 {
		t.Errorf("another site name: %d", s)
	}
	if s := get("", "X-Forwarded-For", "203.0.113.9"); s != 403 {
		t.Errorf("through a proxy: %d", s)
	}
	if s := get("", "Cf-Connecting-Ip", "203.0.113.9"); s != 403 {
		t.Errorf("through a Cloudflare tunnel: %d", s)
	}
	req, _ := http.NewRequest("GET", c.base+"/t/customers", nil)
	req.Host = "evil.example"
	res, _ := c.http.Do(req)
	res.Body.Close()
	if res.StatusCode != 403 {
		t.Errorf("the page too: %d", res.StatusCode)
	}
}

// With logins, the database checks every person, so proxies are fine.
func TestWithLoginsProxiesAreFine(t *testing.T) {
	for _, e := range loginEngines(t) {
		t.Run(e.Name, func(t *testing.T) {
			c := serveLogins(t, e, "")
			req, _ := http.NewRequest("GET", c.base+"/api/session", nil)
			req.Host = "admin.example.com"
			req.Header.Set("X-Forwarded-For", "203.0.113.9")
			res, err := c.http.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			res.Body.Close()
			if res.StatusCode != 200 {
				t.Errorf("got %d", res.StatusCode)
			}
		})
	}
}

func TestQueryReadsByDefault(t *testing.T) {
	c := serve(t, "")
	if r := c.do("GET", "/api/session", ""); r.Body["query"] != "read" {
		t.Errorf("session: %+v", r.Body)
	}
	r := c.do("POST", "/api/query", `{"sql": "SELECT email FROM customers ORDER BY id"}`)
	if r.Status != 200 || len(r.Body["rows"].([]any)) != 3 || r.Body["changed"] != nil {
		t.Fatalf("select: %+v", r)
	}
	if r := c.do("POST", "/api/query", `{"sql": "DELETE FROM orders"}`); r.Status != 403 || !strings.Contains(r.Body["error"].(string), "query: write") {
		t.Errorf("a change in read mode: %+v", r)
	}
	if r := c.do("POST", "/api/query", `{"sql": "DELETE FROM orders", "allow_changes": true}`); r.Status != 403 {
		t.Errorf("allow_changes can't get around the config: %+v", r)
	}
	if r := c.do("POST", "/api/query", `{"sql": "  "}`); r.Status != 400 {
		t.Errorf("empty: %+v", r)
	}
	if r := c.do("POST", "/api/query", `{"sql": "SELEC 1"}`); r.Status != 400 || r.Body["error"] == "" {
		t.Errorf("a typo shows the database's message: %+v", r)
	}

	req, _ := http.NewRequest("POST", c.base+"/api/query/csv", strings.NewReader(`{"sql": "SELECT id, email FROM customers ORDER BY id"}`))
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.Header.Get("Content-Type") != "text/csv; charset=utf-8" || !strings.HasPrefix(string(b), "id,email\n1,ana@x.com\n") {
		t.Errorf("csv: %s %q", res.Header.Get("Content-Type"), b)
	}
}

func TestQueryChangesAskFirst(t *testing.T) {
	c := serve(t, "query: write\n")
	r := c.do("POST", "/api/query", `{"sql": "UPDATE customers SET notes = 'q' WHERE id = 3"}`)
	if r.Status != 409 || r.Body["needs_confirm"] != true {
		t.Fatalf("not confirmed yet: %+v", r)
	}
	r = c.do("POST", "/api/query", `{"sql": "UPDATE customers SET notes = 'q' WHERE id = 3", "allow_changes": true}`)
	if r.Status != 200 || r.Body["changed"] != 1.0 {
		t.Fatalf("confirmed: %+v", r)
	}
}

func TestQueryOff(t *testing.T) {
	c := serve(t, "query: \"off\"\n")
	if r := c.do("POST", "/api/query", `{"sql": "SELECT 1"}`); r.Status != 404 {
		t.Errorf("query off: %+v", r)
	}
}

// Even where changes are allowed, the account's own rights decide.
func TestQueryKeepsTheAccountsRights(t *testing.T) {
	for _, e := range loginEngines(t) {
		t.Run(e.Name, func(t *testing.T) {
			c := serveLogins(t, e, "query: write\n")
			c.do("POST", "/api/login", `{"username":"ua_reader","password":"reader-pass"}`)
			if r := c.do("POST", "/api/query", `{"sql": "SELECT count(*) AS n FROM customers"}`); r.Status != 200 {
				t.Errorf("a table it may read: %+v", r)
			}
			if r := c.do("POST", "/api/query", `{"sql": "SELECT * FROM orders"}`); r.Status != 403 || !strings.Contains(r.Body["error"].(string), "database account") {
				t.Errorf("a table it may not read: %+v", r)
			}
			if r := c.do("POST", "/api/query", `{"sql": "UPDATE customers SET notes = 'r' WHERE id = 3", "allow_changes": true}`); r.Status != 200 || r.Body["changed"] != 1.0 {
				t.Errorf("a change it may make: %+v", r)
			}
			if r := c.do("POST", "/api/query", `{"sql": "DELETE FROM customers WHERE id = 3", "allow_changes": true}`); r.Status != 403 {
				t.Errorf("a change it may not make: %+v", r)
			}
		})
	}
}

// With no database in the connect URL, people log in, then pick one; each
// database lives under its own path.
func TestPickADatabase(t *testing.T) {
	for _, e := range loginEngines(t) {
		t.Run(e.Name, func(t *testing.T) {
			u := serverURL(t, e)
			c := serveYAML(t, "connect: '"+u.String()+"'\ndatabases:\n  ua_test:\n    label: Test shop\n")
			s := c.do("GET", "/api/session", "")
			if s.Body["picks"] != true || s.Body["database"] != nil || fmt.Sprint(s.Body["asks"]) != "[username password]" {
				t.Fatalf("session: %+v", s.Body)
			}
			if r := c.do("GET", "/api/databases", ""); r.Status != 401 {
				t.Errorf("the list needs a login: %+v", r)
			}
			if r := c.do("POST", "/api/login", `{"username":"ua_reader","password":"nope"}`); r.Status != 401 {
				t.Errorf("wrong password: %+v", r)
			}
			if r := c.do("POST", "/api/login", readerLogin); r.Status != 200 {
				t.Fatalf("login: %+v", r)
			}
			r := c.do("GET", "/api/databases", "")
			found := false
			for _, d := range r.Body["databases"].([]any) {
				if d := d.(map[string]any); d["name"] == "ua_test" && d["label"] == "Test shop" {
					found = true
				}
			}
			if r.Status != 200 || !found {
				t.Errorf("databases: %+v", r)
			}
			if r := c.do("GET", "/api/schema", ""); r.Status != 400 {
				t.Errorf("no database picked yet: %+v", r)
			}
			if r := c.do("GET", "/ua_test/api/schema", ""); r.Status != 200 || tableNames(r) != "customers,outlets" {
				t.Errorf("inside ua_test, the account's own tables: %+v", r)
			}
			if r := c.do("GET", "/ua_test/api/session", ""); r.Body["database"].(map[string]any)["label"] != "Test shop" {
				t.Errorf("session inside ua_test: %+v", r.Body)
			}
			if r := c.do("GET", "/no_such_db/api/schema", ""); r.Status != 404 {
				t.Errorf("a database that isn't there: %+v", r)
			}
			res, err := c.http.Get(c.base + "/ua_test/t/customers")
			if err != nil {
				t.Fatal(err)
			}
			b, _ := io.ReadAll(res.Body)
			res.Body.Close()
			if string(b) != "app at /ua_test/" {
				t.Errorf("the page inside a database gets its path as base: %q", b)
			}
		})
	}
}

func TestOnlyListedDatabases(t *testing.T) {
	for _, e := range loginEngines(t) {
		t.Run(e.Name, func(t *testing.T) {
			u := serverURL(t, e)
			c := serveYAML(t, "connect: '"+u.String()+"'\nonly_listed: true\ndatabases:\n  ua_test: {}\n")
			c.do("POST", "/api/login", readerLogin)
			if r := c.do("GET", "/api/databases", ""); fmt.Sprint(r.Body["databases"]) != "[map[label:ua_test name:ua_test]]" {
				t.Errorf("only the listed one: %+v", r.Body)
			}
			other := map[string]string{"postgres": "postgres", "mysql": "information_schema", "sqlserver": "master"}[e.Name]
			if r := c.do("GET", "/"+other+"/api/schema", ""); r.Status != 404 {
				t.Errorf("an unlisted database can't be opened by path: %+v", r)
			}
		})
	}
}

// With no server in the connect URL, people type it; the admin is then for
// this machine only.
func TestTypeTheServer(t *testing.T) {
	for _, e := range loginEngines(t) {
		t.Run(e.Name, func(t *testing.T) {
			u := serverURL(t, e)
			host := u.Host
			u.Host = ""
			c := serveYAML(t, "connect: '"+u.String()+"'\n")
			if s := c.do("GET", "/api/session", ""); fmt.Sprint(s.Body["asks"]) != "[server username password]" {
				t.Fatalf("session: %+v", s.Body)
			}
			if r := c.do("POST", "/api/login", `{"server":"x@evil/y","username":"ua_reader","password":"reader-pass"}`); r.Status != 400 {
				t.Errorf("not a server address: %+v", r)
			}
			if r := c.do("POST", "/api/login", `{"server":"`+host+`","username":"ua_reader","password":"reader-pass"}`); r.Status != 200 {
				t.Fatalf("login: %+v", r)
			}
			if r := c.do("GET", "/ua_test/api/schema", ""); r.Status != 200 || tableNames(r) != "customers,outlets" {
				t.Errorf("inside ua_test: %+v", r)
			}
		})
	}
}

// With no config and no --db, people pick the database type and type the
// server too, as in Adminer.
func TestPickTheDatabaseType(t *testing.T) {
	for _, e := range loginEngines(t) {
		t.Run(e.Name, func(t *testing.T) {
			host := serverURL(t, e).Host
			c := start(t, &config.Config{AnyServer: true})
			if s := c.do("GET", "/api/session", ""); fmt.Sprint(s.Body["asks"]) != "[system server username password]" {
				t.Fatalf("session: %+v", s.Body)
			}
			if r := c.do("POST", "/api/login", `{"system":"oracle","server":"`+host+`","username":"ua_reader","password":"reader-pass"}`); r.Status != 400 {
				t.Errorf("not a database type: %+v", r)
			}
			if r := c.do("POST", "/api/login", `{"system":"`+e.Name+`","server":"`+host+`","username":"ua_reader","password":"wrong"}`); r.Status != 401 {
				t.Errorf("wrong password: %+v", r)
			}
			if r := c.do("POST", "/api/login", `{"system":"`+e.Name+`","server":"`+host+`","username":"ua_reader","password":"reader-pass"}`); r.Status != 200 {
				t.Fatalf("login: %+v", r)
			}
			if r := c.do("GET", "/ua_test/api/schema", ""); r.Status != 200 || tableNames(r) != "customers,outlets" {
				t.Errorf("inside ua_test: %+v", r)
			}
			if r := c.do("GET", "/ua_test/api/setup", ""); r.Status != 200 || r.Body["database"].(map[string]any)["driver"] != e.Name {
				t.Errorf("setup names the picked type: %+v", r.Body["database"])
			}
		})
	}
}

// servers lists the servers people pick from at login; nothing else can be
// reached.
func TestPickAServer(t *testing.T) {
	engines := loginEngines(t)
	var b strings.Builder
	b.WriteString("servers:\n")
	for _, e := range engines {
		b.WriteString("  " + e.Name + "_box: '" + serverURL(t, e).String() + "'\n")
	}
	cfg, err := config.Parse([]byte(b.String()))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range engines {
		t.Run(e.Name, func(t *testing.T) {
			c := start(t, cfg)
			s := c.do("GET", "/api/session", "")
			if fmt.Sprint(s.Body["asks"]) != "[server username password]" || len(s.Body["servers"].([]any)) != len(engines) {
				t.Fatalf("session: %+v", s.Body)
			}
			if r := c.do("POST", "/api/login", `{"server":"`+serverURL(t, e).Host+`","username":"ua_reader","password":"reader-pass"}`); r.Status != 400 {
				t.Errorf("a typed address isn't a listed server: %+v", r)
			}
			if r := c.do("POST", "/api/login", `{"server":"`+e.Name+`_box","username":"ua_reader","password":"reader-pass"}`); r.Status != 200 {
				t.Fatalf("login: %+v", r)
			}
			if r := c.do("GET", "/ua_test/api/setup", ""); r.Status != 200 || r.Body["database"].(map[string]any)["driver"] != e.Name {
				t.Errorf("inside ua_test on %s: %+v", e.Name, r.Body["database"])
			}
		})
	}
}

// With no config, SQLite is a type too: the address is a file on this
// machine, and there's no account.
func TestOpenASQLiteFileAtLogin(t *testing.T) {
	file := filepath.Join(t.TempDir(), "notes.db")
	conn, err := db.Open(context.Background(), "sqlite:"+file)
	if err != nil {
		t.Fatal(err)
	}
	conn.SQL.Exec(`CREATE TABLE notes (id INTEGER PRIMARY KEY, title TEXT)`)
	conn.Close()
	c := start(t, &config.Config{AnyServer: true})
	if r := c.do("POST", "/api/login", `{"system":"sqlite","server":"`+file+`.missing","password":""}`); r.Status != 400 {
		t.Errorf("a missing file is never made: %+v", r)
	}
	if r := c.do("POST", "/api/login", `{"system":"sqlite","server":"`+file+`","password":""}`); r.Status != 200 {
		t.Fatalf("open: %+v", r)
	}
	if r := c.do("GET", "/api/databases", ""); fmt.Sprint(r.Body["databases"]) != "[map[label:notes name:notes]]" {
		t.Errorf("databases: %+v", r.Body)
	}
	if r := c.do("GET", "/notes/api/schema", ""); r.Status != 200 || tableNames(r) != "notes" {
		t.Errorf("inside: %+v", r)
	}
}

// A table made or dropped on the query page shows on every page at once,
// with nobody logging in and with logins alike.
func TestStructureChangesShowAtOnce(t *testing.T) {
	check := func(t *testing.T, c *client, prefix string) {
		t.Helper()
		if r := c.do("POST", prefix+"/api/query", `{"sql": "CREATE TABLE notes (id INTEGER PRIMARY KEY, body VARCHAR(200))", "allow_changes": true}`); r.Status != 200 {
			t.Fatalf("create: %+v", r)
		}
		if r := c.do("GET", prefix+"/api/schema", ""); !strings.Contains(","+tableNames(r)+",", ",notes,") {
			t.Errorf("the new table isn't there: %s", tableNames(r))
		}
		if r := c.do("POST", prefix+"/api/query", `{"sql": "DROP TABLE notes", "allow_changes": true}`); r.Status != 200 {
			t.Fatalf("drop: %+v", r)
		}
		if r := c.do("GET", prefix+"/api/schema", ""); strings.Contains(","+tableNames(r)+",", ",notes,") {
			t.Errorf("the dropped table is still there: %s", tableNames(r))
		}
	}
	t.Run("no login", func(t *testing.T) { check(t, serve(t, "query: write\n"), "") })
	for _, e := range loginEngines(t) {
		t.Run(e.Name, func(t *testing.T) {
			// The engine's own superuser may make tables; the config lets it in.
			c := serveLogins(t, e, "query: write\nallow_superuser: true\n")
			u, _ := url.Parse(e.URL)
			pass, _ := u.User.Password()
			body, _ := json.Marshal(map[string]string{"username": u.User.Username(), "password": pass})
			if r := c.do("POST", "/api/login", string(body)); r.Status != 200 {
				t.Fatalf("login: %+v", r)
			}
			check(t, c, "")
		})
	}
}

// Dev mode: the session says so, and changes are allowed (after a confirm).
func TestDevMode(t *testing.T) {
	c := serve(t, "dev: true\n")
	if s := c.do("GET", "/api/session", ""); s.Body["dev"] != true || s.Body["query"] != "write" {
		t.Errorf("session: %+v", s.Body)
	}
	if r := c.do("POST", "/api/query", `{"sql": "DELETE FROM orders WHERE id = 0"}`); r.Status != 409 {
		t.Errorf("a change asks to be confirmed, not refused: %+v", r)
	}
}

// A .sql file loads as a whole where changes are allowed, and every page
// shows what it made at once; read-only, it's refused.
func TestLoadASQLFile(t *testing.T) {
	script := `{"sql": "CREATE TABLE notes (id INTEGER PRIMARY KEY, body VARCHAR(50));\nINSERT INTO notes (id, body) VALUES (1, 'a;b'), (2, 'c');\n"}`
	if r := serve(t, "").do("POST", "/api/load", script); r.Status != 403 {
		t.Errorf("read-only: %+v", r)
	}
	c := serve(t, "query: write\n")
	if r := c.do("POST", "/api/load", script); r.Status != 200 {
		t.Fatalf("load: %+v", r)
	}
	if r := c.do("GET", "/api/schema", ""); !strings.Contains(","+tableNames(r)+",", ",notes,") {
		t.Errorf("the loaded table isn't there: %s", tableNames(r))
	}
	if r := c.do("POST", "/api/tables/notes/list", `{}`); r.Body["total"] != 2.0 {
		t.Errorf("its rows: %+v", r.Body)
	}
	if r := c.do("POST", "/api/load", `{"sql": "INSERT INTO nowhere VALUES (1);"}`); r.Status < 400 {
		t.Errorf("a broken file says so: %+v", r)
	}
}

func TestCountsAndGroupedViews(t *testing.T) {
	c := serveSettings(t, "views:\n  by_city: {table: orders, group_by: outlets.city, columns: [count, sum(total)]}\n")
	r := c.do("POST", "/api/tables/customers/counts", `{}`)
	counts, _ := r.Body["counts"].(map[string]any)
	if r.Status != 200 || counts["vip"] == nil {
		t.Errorf("counts: %+v", r)
	}
	r = c.do("POST", "/api/views/by_city/list", `{}`)
	rows, _ := r.Body["rows"].([]any)
	if r.Status != 200 || len(rows) != 2 || rows[0].(map[string]any)["values"].(map[string]any)["outlets.city"] != "Jakarta" {
		t.Errorf("grouped view: %+v", r)
	}
	if r := c.do("POST", "/api/tables/orders/list", `{"filters": {"outlets.city": ["Jakarta"]}}`); r.Status != 200 || r.Body["total"] != 2.0 {
		t.Errorf("a group's rows: %+v", r)
	}
	r = c.do("GET", "/api/schema", "")
	for _, v := range r.Body["views"].([]any) {
		if v := v.(map[string]any); v["name"] == "by_city" && v["group_by"].(map[string]any)["key"] != "outlets.city" {
			t.Errorf("schema: %+v", v)
		}
	}
}

// Who can do what: for accounts that may manage accounts, read from the
// database's own rights.
func TestPeoplePage(t *testing.T) {
	c := serve(t, "")
	if r := c.do("GET", "/api/schema", ""); r.Body["people"] != false {
		t.Errorf("SQLite has no accounts: %+v", r.Body["people"])
	}
	if r := c.do("GET", "/api/people", ""); r.Status != 403 {
		t.Errorf("no page without accounts: %+v", r)
	}
	for _, e := range loginEngines(t) {
		t.Run(e.Name, func(t *testing.T) {
			c := serveLogins(t, e, "")
			c.do("POST", "/api/login", readerLogin)
			if r := c.do("GET", "/api/people", ""); r.Status != 403 {
				t.Errorf("a plain account doesn't see it: %+v", r)
			}
			admin := serveYAML(t, "connect: '"+e.URL+"'\n")
			if r := admin.do("GET", "/api/schema", ""); r.Body["people"] != true {
				t.Errorf("the admin account may manage accounts")
			}
			r := admin.do("GET", "/api/people", "")
			found := false
			for _, a := range r.Body["accounts"].([]any) {
				a := a.(map[string]any)
				if a["name"] == "ua_reader" {
					found = a["tables"].(map[string]any)["customers"].(map[string]any)["edit"] == true
				}
			}
			if r.Status != 200 || !found {
				t.Errorf("people: %+v", r)
			}
		})
	}
}

// Changing accounts through the page, with its guards.
func TestManageAccountsThroughThePage(t *testing.T) {
	for _, e := range loginEngines(t) {
		t.Run(e.Name, func(t *testing.T) {
			const name = "ua_page_made"
			d := testdb.Open(t, e)
			d.DropAccount(context.Background(), name)
			t.Cleanup(func() { d.DropAccount(context.Background(), name) })
			person := serveLogins(t, e, "") // loads the test tables afresh, so before any rights
			admin := serveYAML(t, "connect: '"+e.URL+"'\n")
			if r := admin.do("POST", "/api/people", `{"name":"`+name+`","password":"short"}`); r.Status != 400 {
				t.Errorf("a short password: %+v", r)
			}
			if r := admin.do("POST", "/api/people", `{"name":"`+name+`","password":"Long-enough1"}`); r.Status != 200 {
				t.Fatalf("create: %+v", r)
			}
			if r := admin.do("POST", "/api/people", `{"name":"`+name+`","password":"Long-enough1"}`); r.Status != 400 || !strings.Contains(r.Body["error"].(string), "database refused") {
				t.Errorf("a taken name, in the database's words: %+v", r)
			}
			if r := admin.do("PATCH", "/api/people/"+name, `{"tables":{"customers":{"view":true,"add":false,"edit":true,"delete":false}}}`); r.Status != 200 {
				t.Fatalf("rights: %+v", r)
			}
			if r := admin.do("PATCH", "/api/people/"+name, `{"tables":{"nope":{"view":true,"add":false,"edit":false,"delete":false}}}`); r.Status != 400 {
				t.Errorf("a table that isn't there: %+v", r)
			}
			super := map[string]string{"postgres": "postgres", "mysql": "root", "sqlserver": "dbo"}[e.Name] // SQL Server: sa is the database's dbo
			if r := admin.do("PATCH", "/api/people/"+super, `{"password":"Whatever-123"}`); r.Status != 403 {
				t.Errorf("your own account, a superuser: %+v", r)
			}

			// The new account logs in and sees what it was given.
			if r := person.do("POST", "/api/login", `{"username":"`+name+`","password":"Long-enough1"}`); r.Status != 200 {
				t.Fatalf("login: %+v", r)
			}
			if r := person.do("GET", "/api/schema", ""); tableNames(r) != "customers" {
				t.Errorf("sees customers only: %s", tableNames(r))
			}
			if r := person.do("GET", "/api/people", ""); r.Status != 403 {
				t.Errorf("a plain account can't see or change accounts: %+v", r)
			}
			if r := admin.do("DELETE", "/api/people/"+name, ""); r.Status != 200 {
				t.Fatalf("remove: %+v", r)
			}
		})
	}
}

func TestRelatedCountsRoute(t *testing.T) {
	c := serve(t, "")
	r := c.do("GET", "/api/tables/customers/rows/1/related", "")
	if r.Status != 200 || r.Body["counts"].(map[string]any)["orders.customer_id"] != 2.0 {
		t.Errorf("counts: %+v", r)
	}
}

func TestListCSVDownload(t *testing.T) {
	c := serve(t, "")
	req, _ := http.NewRequest("POST", c.base+"/api/tables/customers/csv", strings.NewReader(`{"search": "ana", "sort": {"column": "id"}}`))
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.Header.Get("Content-Type") != "text/csv; charset=utf-8" || !strings.Contains(res.Header.Get("Content-Disposition"), "customers.csv") || strings.Count(string(b), "\n") != 2 || !strings.Contains(string(b), "ana@x.com") {
		t.Errorf("csv: %s %s %q", res.Header.Get("Content-Type"), res.Header.Get("Content-Disposition"), b)
	}
	if r := c.do("POST", "/api/tables/customers/csv", `{"filters": {"nope": "x"}}`); r.Status != 400 {
		t.Errorf("a bad filter is answered in JSON before any row: %+v", r)
	}
	if r := c.do("POST", "/api/tables/planets/csv", ``); r.Status != 404 {
		t.Errorf("no such table: %+v", r)
	}
}

func TestSearchEverywhere(t *testing.T) {
	c := serve(t, "")
	r := c.do("POST", "/api/search", `{"q": "budi"}`)
	if r.Status != 200 || len(r.Body["results"].([]any)) == 0 {
		t.Fatalf("search: %+v", r)
	}
	if r := c.do("POST", "/api/search", `{"q": ""}`); r.Status != 400 {
		t.Errorf("empty: %+v", r)
	}
}

func TestStats(t *testing.T) {
	c := serve(t, "")
	r := c.do("GET", "/api/stats", "")
	tables, _ := r.Body["tables"].(map[string]any)
	if r.Status != 200 || tables["customers"].(map[string]any)["rows"] != 3.0 {
		t.Errorf("stats: %+v", r)
	}
}

func TestFileUploadAndDownload(t *testing.T) {
	c := serve(t, "")
	gif := "GIF89a tiny"
	body := `{"data": "` + base64.StdEncoding.EncodeToString([]byte(gif)) + `"}`
	if r := c.do("POST", "/api/tables/outlets/rows/2/files/logo", body); r.Status != 200 {
		t.Fatalf("upload: %+v", r)
	}
	res, err := c.http.Get(c.base + "/api/tables/outlets/rows/2/files/logo")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if string(b) != gif || res.Header.Get("Content-Type") != "image/gif" || !strings.Contains(res.Header.Get("Content-Disposition"), "outlets-2-logo.gif") {
		t.Errorf("download: %q %s %s", b, res.Header.Get("Content-Type"), res.Header.Get("Content-Disposition"))
	}
	if r := c.do("POST", "/api/tables/outlets/rows/2/files/logo", `{"data": "not base64!"}`); r.Status != 400 {
		t.Errorf("bad base64: %+v", r)
	}
	if r := c.do("GET", "/api/tables/outlets/rows/3/files/logo", ""); r.Status != 404 {
		t.Errorf("no file: %+v", r)
	}
}

func TestImportAndEmpty(t *testing.T) {
	c := serveSettings(t, "tables:\n  outlets: {import: true, empty: true}\n")
	if r := c.do("POST", "/api/tables/outlets/import", `{"rows": [{"name": "Mall"}, {"city": "X"}], "check": true}`); r.Status != 200 || len(r.Body["errors"].([]any)) != 1 {
		t.Errorf("check: %+v", r)
	}
	if r := c.do("POST", "/api/tables/outlets/import", `{"rows": [{"name": "Mall"}]}`); r.Status != 200 || r.Body["rows"] != 1.0 {
		t.Errorf("import: %+v", r)
	}
	if r := c.do("POST", "/api/tables/orders/import", `{"rows": [{"total": "1"}]}`); r.Status != 403 {
		t.Errorf("not allowed: %+v", r)
	}
	if r := c.do("POST", "/api/tables/outlets/empty", `{"confirm": "nope"}`); r.Status != 400 {
		t.Errorf("wrong name: %+v", r)
	}
}

func TestProcessesNeedTheSettingAndAnEngineThatHasThem(t *testing.T) {
	c := serve(t, "processes: true\n")
	engine := testdb.Engines(t)[0].Name
	r := c.do("GET", "/api/schema", "")
	want := engine != "sqlite"
	if r.Body["processes"] != want {
		t.Errorf("schema processes = %v on %s", r.Body["processes"], engine)
	}
	if !want {
		if r := c.do("GET", "/api/processes", ""); r.Status != 404 {
			t.Errorf("sqlite: %+v", r)
		}
		return
	}
	if r := c.do("GET", "/api/processes", ""); r.Status != 200 {
		t.Errorf("list: %+v", r)
	}
	if r := c.do("POST", "/api/processes/999999/stop", ""); r.Status != 409 {
		t.Errorf("stop nothing: %+v", r)
	}
}
