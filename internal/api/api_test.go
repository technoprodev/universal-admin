package api_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/technoprodev/universal-admin/internal/api"
	"github.com/technoprodev/universal-admin/internal/config"
	"github.com/technoprodev/universal-admin/internal/model"
	"github.com/technoprodev/universal-admin/internal/store"
	"github.com/technoprodev/universal-admin/internal/testdb"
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

// serve starts the API on a fresh SQLite shop. The store tests already
// cover every engine; these tests are about HTTP.
func serve(t *testing.T, extraConfig string) *client {
	t.Helper()
	e := testdb.Engines(t)[0]
	d := testdb.Open(t, e)
	schema, err := d.Schema(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Parse([]byte("database: " + e.URL + "\n" + extraConfig))
	if err != nil {
		t.Fatal(err)
	}
	m, err := model.Resolve(cfg, schema)
	if err != nil {
		t.Fatal(err)
	}
	web := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "app") })
	srv := httptest.NewServer(api.New(cfg, store.New(d, schema, m), web, nil, slog.New(slog.NewTextHandler(io.Discard, nil))))
	t.Cleanup(srv.Close)
	jar, _ := cookiejar.New(nil)
	return &client{t: t, base: srv.URL, http: &http.Client{Jar: jar}}
}

func withUser(t *testing.T) string {
	hash, err := bcrypt.GenerateFromPassword([]byte("correct horse"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	return "users:\n  - username: fandy\n    password_hash: '" + string(hash) + "'\n"
}

func TestWithoutUsersEverythingIsOpen(t *testing.T) {
	c := serve(t, "")
	s := c.do("GET", "/api/session", "")
	if s.Status != 200 || s.Body["login_required"] != false || s.Body["user"] != nil || s.Body["app_name"] != "Universal Admin" {
		t.Errorf("session: %+v", s)
	}
	if r := c.do("GET", "/api/schema", ""); r.Status != 200 || len(r.Body["tables"].([]any)) != 7 {
		t.Errorf("schema: %d", r.Status)
	}
	if r := c.do("POST", "/api/login", `{"username":"a","password":"b"}`); r.Status != 400 {
		t.Errorf("login without users: %+v", r)
	}
}

func TestLogin(t *testing.T) {
	c := serve(t, withUser(t))
	if r := c.do("GET", "/api/session", ""); r.Body["login_required"] != true || r.Body["user"] != nil {
		t.Errorf("session before login: %+v", r)
	}
	if r := c.do("GET", "/api/schema", ""); r.Status != 401 {
		t.Errorf("schema before login: %d", r.Status)
	}
	if r := c.do("POST", "/api/tables/customers/list", "{}"); r.Status != 401 {
		t.Errorf("list before login: %d", r.Status)
	}
	if r := c.do("POST", "/api/login", `{"username":"fandy","password":"wrong"}`); r.Status != 401 {
		t.Errorf("wrong password: %+v", r)
	}
	if r := c.do("POST", "/api/login", `{"username":"nobody","password":"correct horse"}`); r.Status != 401 {
		t.Errorf("unknown user: %+v", r)
	}
	if r := c.do("POST", "/api/login", `{"username":"fandy","password":"correct horse"}`); r.Status != 200 || r.Body["user"] != "fandy" {
		t.Fatalf("login: %+v", r)
	}
	if r := c.do("GET", "/api/session", ""); r.Body["user"] != "fandy" {
		t.Errorf("session after login: %+v", r)
	}
	if r := c.do("GET", "/api/schema", ""); r.Status != 200 {
		t.Errorf("schema after login: %d", r.Status)
	}
	c.do("POST", "/api/logout", "")
	if r := c.do("GET", "/api/schema", ""); r.Status != 401 {
		t.Errorf("schema after logout: %d", r.Status)
	}
}

func TestForgedCookieRejected(t *testing.T) {
	c := serve(t, withUser(t))
	req, _ := http.NewRequest("GET", c.base+"/api/schema", nil)
	req.AddCookie(&http.Cookie{Name: "ua_session", Value: "ZmFuZHk.99999999999.forged"})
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
	c := serve(t, "tables:\n  customers:\n    columns:\n      status: {type: enum, options: [active, banned]}\n    bulk_edit: [status]\nviews:\n  sales: {base: orders, columns: [total, customers.email]}\n")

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
	if r := c.do("POST", "/api/tables/customers/rows", `{"email": "ana@x.com"}`); r.Status != 409 {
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

func TestSetupIsForLoggedInUsersOnly(t *testing.T) {
	c := serve(t, withUser(t)+"tables:\n  audit_log: {hidden: true}\n")
	if r := c.do("GET", "/api/setup", ""); r.Status != 401 {
		t.Fatalf("setup before login: %d", r.Status)
	}
	c.do("POST", "/api/login", `{"username":"fandy","password":"correct horse"}`)
	r := c.do("GET", "/api/setup", "")
	if r.Status != 200 || r.Body["users"] != 1.0 || r.Body["database"].(map[string]any)["driver"] != "sqlite" {
		t.Fatalf("setup: %+v", r)
	}
	if y, _ := r.Body["yaml"].(string); !strings.Contains(y, "audit_log:") || strings.Contains(y, "$2a$") {
		t.Errorf("yaml: %s", y)
	}
}
