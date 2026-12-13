// Package api serves the JSON API and the embedded web app from one handler.
//
//	GET    /api/session                          who is logged in, and whether login is needed
//	POST   /api/login  {username, password}      a database account (Adminer's way)
//	POST   /api/logout
//	GET    /api/schema                           the resolved model the UI renders
//	GET    /api/setup                            the configuration in effect, for reading
//	GET    /api/stats                            each table's rows (estimated when big) and size
//	POST   /api/tables/{table}/list              {page, per_page, sort, search, filters, parent}
//	POST   /api/tables/{table}/csv               {sort, search, filters}: every row, as CSV
//	POST   /api/tables/{table}/xlsx              {sort, search, filters}: every row, as an Excel file
//	POST   /api/tables/{table}/sql               the table and every row, as SQL that makes it again
//	POST   /api/sql                              every table and row, as SQL that makes the database again
//	GET    /api/routines                         the database's triggers, procedures and functions, to read
//	POST   /api/load                             {sql}: runs a SQL file (e.g. a Download as SQL file) on one connection
//	POST   /api/backup                           a full backup with the database's own tool (pg_dump, mysqldump), or SQLite's file
//	POST   /api/tables/{table}/rows              create
//	GET    /api/tables/{table}/rows/{id}
//	PATCH  /api/tables/{table}/rows/{id}         change some columns
//	DELETE /api/tables/{table}/rows/{id}
//	GET    /api/tables/{table}/rows/{id}/files/{column}  a binary column's bytes, as a download
//	POST   /api/tables/{table}/rows/{id}/files/{column}  {data}: put a file there (base64), or empty it (null)
//	POST   /api/tables/{table}/bulk              {ids, set} or {ids, delete: true}
//	POST   /api/tables/{table}/import            {rows, check}: add rows from a file, all or none
//	POST   /api/tables/{table}/empty             {confirm}: delete every row
//	GET    /api/tables/{table}/columns/{column}/options?q=&ids=1,2&limit=
//	POST   /api/tables/{table}/counts            {search, filters}: rows per filter choice
//	GET    /api/tables/{table}/rows/{id}/related rows of each related table pointing here
//	POST   /api/views/{view}/list                {page, per_page, sort, search}
//	GET    /api/people                           who can do what, for accounts that manage accounts
//	POST   /api/people                           {name, password}: a new account
//	PATCH  /api/people/{name}                    {password, tables, columns}: change one
//	DELETE /api/people/{name}                    remove one
//	POST   /api/search                           {q}: the first matches in every table
//	POST   /api/query                            {sql, allow_changes, explain}: one statement
//	GET    /api/processes                        queries running in the database (config processes: true)
//	POST   /api/processes/{id}/stop              stop one
//	POST   /api/query/csv                        {sql}: every row, as CSV
//	POST   /api/query/xlsx                       {sql}: every row, as an Excel file
//
// Errors are {"error": "...", "fields": {"column": "what is wrong"}}.
package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/technoprodev/universal-admin/internal/config"
	"github.com/technoprodev/universal-admin/internal/db"
	"github.com/technoprodev/universal-admin/internal/pagebase"
	"github.com/technoprodev/universal-admin/internal/store"
	"github.com/technoprodev/universal-admin/internal/workspace"
)

const maxBody = 1 << 20

// maxLoadBody is the largest SQL file Load takes (as JSON).
const maxLoadBody = 64 << 20

// maxFileBody is the limit for a file upload: the largest file, in base64.
const maxFileBody = store.MaxFile/3*4 + 1<<10

// Version is this program's version, set by main; the app shows it in the
// sidebar, to people inside only (a login page that names its version tells
// an attacker which holes to try).
var Version = "dev"

type Server struct {
	cfg      *config.Config
	accounts *workspace.Manager
	sessions *sessions
	log      *slog.Logger
	mux      *http.ServeMux
}

// New builds the handler. web serves the app for every path outside /api
// (nil serves nothing there). secret encrypts login cookies; nil makes a
// random one, so logins last until the program stops.
func New(cfg *config.Config, accounts *workspace.Manager, web http.Handler, secret []byte, log *slog.Logger) *Server {
	s := &Server{cfg: cfg, accounts: accounts, sessions: newSessions(secret), log: log, mux: http.NewServeMux()}
	open := func(pattern string, h http.HandlerFunc) { s.mux.Handle(pattern, h) }
	guarded := func(pattern string, h http.HandlerFunc) { s.mux.Handle(pattern, s.requireLogin(h)) }

	open("GET /api/session", s.session)
	open("POST /api/login", s.login)
	open("POST /api/logout", s.logout)
	open("GET /api/databases", s.databases)
	guarded("GET /api/schema", s.schema)
	guarded("GET /api/setup", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, http.StatusOK, ws(r).Setup) })
	guarded("GET /api/routines", func(w http.ResponseWriter, r *http.Request) {
		list, err := ws(r).DB.Routines(r.Context())
		s.respond(w, http.StatusOK, map[string]any{"routines": list}, err)
	})
	guarded("GET /api/stats", func(w http.ResponseWriter, r *http.Request) {
		st, err := ws(r).Store.Stats(r.Context())
		s.respond(w, http.StatusOK, map[string]any{"tables": st}, err)
	})
	guarded("POST /api/tables/{table}/list", s.list)
	guarded("POST /api/tables/{table}/csv", s.listDownload("csv"))
	guarded("POST /api/tables/{table}/xlsx", s.listDownload("xlsx"))
	guarded("POST /api/tables/{table}/sql", s.sqlDownload(true))
	guarded("POST /api/sql", s.sqlDownload(false))
	guarded("POST /api/backup", s.backup)
	guarded("POST /api/load", s.load)
	guarded("POST /api/tables/{table}/rows", s.create)
	guarded("GET /api/tables/{table}/rows/{id}", s.get)
	guarded("GET /api/tables/{table}/rows/{id}/related", s.relatedCounts)
	guarded("PATCH /api/tables/{table}/rows/{id}", s.update)
	guarded("DELETE /api/tables/{table}/rows/{id}", s.delete)
	guarded("GET /api/tables/{table}/rows/{id}/files/{column}", s.file)
	guarded("POST /api/tables/{table}/rows/{id}/files/{column}", s.setFile)
	guarded("POST /api/tables/{table}/bulk", s.bulk)
	guarded("POST /api/tables/{table}/import", s.importRows)
	guarded("POST /api/tables/{table}/empty", s.empty)
	guarded("POST /api/tables/{table}/counts", s.counts)
	guarded("GET /api/tables/{table}/columns/{column}/options", s.options)
	guarded("POST /api/views/{view}/list", s.viewList)
	guarded("GET /api/people", s.people)
	guarded("POST /api/people", s.createAccount)
	guarded("PATCH /api/people/{name}", s.changeAccount)
	guarded("DELETE /api/people/{name}", s.dropAccount)
	guarded("POST /api/search", s.search)
	guarded("POST /api/query", s.query)
	guarded("GET /api/processes", s.processes)
	guarded("POST /api/processes/{id}/stop", s.stopProcess)
	guarded("POST /api/query/csv", s.queryDownload("csv"))
	guarded("POST /api/query/xlsx", s.queryDownload("xlsx"))
	open("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "no such API endpoint: "+r.Method+" "+r.URL.Path, nil)
	})
	if web != nil {
		s.mux.Handle("/", web)
	}
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	defer func() {
		if p := recover(); p != nil {
			s.log.Error("panic", "path", r.URL.Path, "panic", p)
			writeError(w, http.StatusInternalServerError, "something went wrong on the server", nil)
		}
	}()
	if !s.accounts.LoginRequired() {
		if why := notFromThisMachine(r); why != "" {
			s.log.Warn("refused a request from outside this machine", "host", r.Host, "reason", why)
			msg := "This admin has no login, so it only opens on the computer it runs on (http://localhost), and this request " + why + ". To share it, leave the account out of the database URL so people log in with their own."
			if strings.HasPrefix(r.URL.Path, "/api/") {
				writeError(w, http.StatusForbidden, msg, nil)
			} else {
				http.Error(w, msg, http.StatusForbidden)
			}
			return
		}
	}
	if s.cfg.PicksDatabase() {
		// Each database lives under its own path, /shop/..., so links name it
		// and two tabs can show two databases. The app is served with that
		// path as its base, so its own links and API calls stay inside.
		if name, rest, ok := databasePath(r.URL.Path); ok {
			r = r.WithContext(context.WithValue(r.Context(), databaseKey{}, name))
			u := *r.URL
			u.Path, u.RawPath = rest, ""
			r.URL = &u
			r = pagebase.With(r, s.root()+url.PathEscape(name)+"/")
		}
	}
	if strings.HasPrefix(r.URL.Path, "/api/") && r.Method != http.MethodGet && r.Method != http.MethodHead {
		// Another site can't send Content-Type: application/json without the
		// browser asking this server first, which it never allows. With the
		// SameSite cookie, that stops forged requests, even bodiless ones.
		mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if mt != "application/json" {
			writeError(w, http.StatusUnsupportedMediaType, "send JSON with Content-Type: application/json", nil)
			return
		}
		limit := int64(maxBody)
		if strings.Contains(r.URL.Path, "/files/") || strings.HasSuffix(r.URL.Path, "/import") {
			limit = maxFileBody
		}
		if strings.HasSuffix(r.URL.Path, "/api/load") {
			limit = maxLoadBody
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		if limit > maxBody {
			// A big upload (a .sql file, a CSV, a file field) on a slow line
			// takes longer than the server's 30-second read limit; it moves
			// on with each read instead, as a download's does.
			r.Body = idleBody{r.Body, http.NewResponseController(w)}
		}
	}
	s.mux.ServeHTTP(w, r)
	if strings.HasPrefix(r.URL.Path, "/api/") {
		s.log.Debug("request", "method", r.Method, "path", r.URL.Path, "took", time.Since(start))
	}
}

// proxyHeaders are added by proxies and tunnels (nginx, Caddy, Cloudflare)
// on the way in.
var proxyHeaders = []string{"Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Real-Ip", "Cf-Connecting-Ip"}

// notFromThisMachine says why a request can't be trusted as coming from the
// computer the admin runs on, or "" when it can. Without a login, listening
// on 127.0.0.1 is the only lock, and two things get around it: a proxy or
// tunnel in front, which brings the internet in, and a web page in the
// browser that points its own site name at 127.0.0.1 (DNS rebinding). The
// first shows in the proxy's headers, the second in the Host the browser
// sends.
func notFromThisMachine(r *http.Request) string {
	for _, h := range proxyHeaders {
		if r.Header.Get(h) != "" {
			return "came through a proxy or tunnel"
		}
	}
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	switch strings.Trim(strings.ToLower(host), "[]") {
	case "localhost", "127.0.0.1", "::1":
		return ""
	}
	return "was addressed to " + r.Host
}

type workspaceKey struct{}

type databaseKey struct{}

// databasePath splits /shop/t/customers into shop and /t/customers. The
// app's own paths at the top (the API, the login page, its files) aren't
// databases.
func databasePath(p string) (name, rest string, ok bool) {
	seg, rest, _ := strings.Cut(strings.TrimPrefix(p, "/"), "/")
	if seg == "" || seg == "api" || seg == "login" || seg == "assets" || strings.Contains(seg, ".") {
		return "", "", false
	}
	return seg, "/" + rest, true
}

// database is the database a request is for: from its path when people
// pick, or the one the config names.
func (s *Server) database(r *http.Request) string {
	if !s.cfg.PicksDatabase() {
		return s.cfg.DatabaseName()
	}
	name, _ := r.Context().Value(databaseKey{}).(string)
	return name
}

// root is the app's own path: base_path, or /.
func (s *Server) root() string {
	if s.cfg.BasePath != "" {
		return s.cfg.BasePath
	}
	return "/"
}

// ws is the workspace of the request's account, set by requireLogin.
func ws(r *http.Request) *workspace.Workspace {
	return r.Context().Value(workspaceKey{}).(*workspace.Workspace)
}

// requireLogin finds the workspace of the logged-in account in the
// request's database (or the one fixed workspace) and hands it to next.
func (s *Server) requireLogin(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var c credentials
		if s.accounts.LoginRequired() {
			var ok bool
			if c, ok = s.sessions.read(r); !ok {
				writeError(w, http.StatusUnauthorized, "log in first", nil)
				return
			}
		}
		database := s.database(r)
		if database == "" {
			writeError(w, http.StatusBadRequest, "pick a database first", nil)
			return
		}
		wsp, err := s.accounts.For(r.Context(), c.login(), database)
		if !s.loginStillGood(w, r, err) {
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), workspaceKey{}, wsp)))
	})
}

// loginStillGood answers for an error from opening the database, and says
// whether to carry on.
func (s *Server) loginStillGood(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case err == nil:
		return true
	case errors.Is(err, workspace.ErrBadLogin) || errors.Is(err, workspace.ErrSuperuser):
		// The password changed since, or the account lost its login.
		s.sessions.setCookie(w, r, "", -1)
		writeError(w, http.StatusUnauthorized, "log in again", nil)
	case errors.Is(err, workspace.ErrNoDatabase):
		writeError(w, http.StatusNotFound, err.Error(), nil)
	default:
		s.log.Error("opening the database", "err", err)
		writeError(w, http.StatusServiceUnavailable, "can't reach the database: "+err.Error(), nil)
	}
	return false
}

func (s *Server) session(w http.ResponseWriter, r *http.Request) {
	var user any
	if c, ok := s.sessions.read(r); ok && s.accounts.LoginRequired() {
		user = c.Username
	}
	var database any
	if name := s.database(r); name != "" && s.accounts.Allowed(name) {
		database = workspace.Choice{Name: name, Label: s.cfg.DatabaseLabel(name)}
	}
	asks := s.cfg.Asks()
	if asks == nil {
		asks = []string{}
	}
	out := map[string]any{
		"login_required": s.accounts.LoginRequired(),
		"asks":           asks,
		"user":           user,
		"app_name":       s.cfg.AppLabel(),
		"query":          s.cfg.QueryMode(),
		"picks":          s.cfg.PicksDatabase(),
		"database":       database,
		"root":           s.root(),
		"dev":            s.cfg.Dev,
	}
	if user != nil || !s.accounts.LoginRequired() {
		out["version"] = Version
	}
	if s.cfg.PicksServer() {
		servers := []map[string]string{}
		for _, name := range s.cfg.Servers.Keys {
			servers = append(servers, map[string]string{"name": name, "driver": s.cfg.DriverFor(config.Login{Server: name})})
		}
		out["servers"] = servers
	}
	writeJSON(w, http.StatusOK, out)
}

// databases lists the databases the logged-in account may pick.
func (s *Server) databases(w http.ResponseWriter, r *http.Request) {
	var c credentials
	if s.accounts.LoginRequired() {
		var ok bool
		if c, ok = s.sessions.read(r); !ok {
			writeError(w, http.StatusUnauthorized, "log in first", nil)
			return
		}
	}
	list, err := s.accounts.Databases(r.Context(), c.login())
	if !s.loginStillGood(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"databases": list})
}

// login checks a database account with the database server itself: it
// knows its passwords, and its rights decide what the account sees.
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if !s.accounts.LoginRequired() {
		writeError(w, http.StatusBadRequest, "nobody logs in here: the config's connect URL holds the account", nil)
		return
	}
	var body config.Login
	if !s.decode(w, r, &body) {
		return
	}
	who := body.Username
	if u := s.cfg.FixedUsername(); u != "" {
		who = u
	}
	if s.cfg.AsksServer() || s.cfg.PicksServer() {
		who = body.Server + "/" + who
	}
	if s.cfg.AnyServer {
		who = body.System + "://" + who
	}
	if s.sessions.waiting(who) {
		writeError(w, http.StatusTooManyRequests, "too many wrong passwords for this account: try again in a few minutes", nil)
		return
	}
	login, err := s.accounts.Check(r.Context(), body)
	var badServer *workspace.BadServerError
	switch {
	case errors.As(err, &badServer):
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	case errors.Is(err, workspace.ErrBadLogin):
		s.sessions.failed(who)
		s.log.Warn("failed login", "account", who, "remote", r.RemoteAddr)
		writeError(w, http.StatusUnauthorized, "wrong username or password", nil)
		return
	case errors.Is(err, workspace.ErrSuperuser):
		s.log.Warn("superuser login refused", "account", who, "remote", r.RemoteAddr)
		writeError(w, http.StatusForbidden, err.Error(), nil)
		return
	case errors.Is(err, workspace.ErrNoDatabase):
		writeError(w, http.StatusForbidden, "the password is right, but this account may not open the database: give it rights there first", nil)
		return
	case err != nil:
		s.log.Error("login", "account", who, "err", err)
		writeError(w, http.StatusServiceUnavailable, "can't reach the database: "+err.Error(), nil)
		return
	}
	s.sessions.succeeded(who)
	s.sessions.setCookie(w, r, s.sessions.token(login), int(sessionLength.Seconds()))
	writeJSON(w, http.StatusOK, map[string]any{"user": login.Username})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	s.sessions.setCookie(w, r, "", -1)
	writeJSON(w, http.StatusOK, map[string]any{"user": nil})
}

func (s *Server) schema(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, ws(r).Store.Model)
}

func (s *Server) list(w http.ResponseWriter, r *http.Request) {
	var p store.ListParams
	if !s.decodeOptional(w, r, &p) {
		return
	}
	res, err := ws(r).Store.List(r.Context(), r.PathValue("table"), p)
	s.respond(w, http.StatusOK, res, err)
}

// people says who can do what in the database, from its own accounts and
// rights. Only accounts that may manage accounts see it.
func (s *Server) people(w http.ResponseWriter, r *http.Request) {
	wsp := ws(r)
	if !wsp.Store.Model.People {
		writeError(w, http.StatusForbidden, "only accounts that may create accounts see who can do what", nil)
		return
	}
	access, err := wsp.DB.Access(r.Context())
	if errors.Is(err, db.ErrAccessHidden) {
		writeError(w, http.StatusForbidden, err.Error(), nil)
		return
	}
	if err != nil {
		s.log.Error("reading accounts", "err", err)
		writeError(w, http.StatusInternalServerError, "reading the accounts: "+err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, access)
}

// relatedCounts says how many rows of each related table point to a row.
func (s *Server) relatedCounts(w http.ResponseWriter, r *http.Request) {
	res, err := ws(r).Store.RelatedCounts(r.Context(), r.PathValue("table"), r.PathValue("id"))
	if err != nil {
		s.respond(w, http.StatusOK, nil, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"counts": res})
}

// counts says how many rows each filter choice has, for the list as filtered.
func (s *Server) counts(w http.ResponseWriter, r *http.Request) {
	var p store.ListParams
	if !s.decodeOptional(w, r, &p) {
		return
	}
	res, err := ws(r).Store.Counts(r.Context(), r.PathValue("table"), p)
	if err != nil {
		s.respond(w, http.StatusOK, nil, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"counts": res})
}

func (s *Server) viewList(w http.ResponseWriter, r *http.Request) {
	var p store.ListParams
	if !s.decodeOptional(w, r, &p) {
		return
	}
	res, err := ws(r).Store.ViewList(r.Context(), r.PathValue("view"), p)
	s.respond(w, http.StatusOK, res, err)
}

func (s *Server) get(w http.ResponseWriter, r *http.Request) {
	row, err := ws(r).Store.Get(r.Context(), r.PathValue("table"), r.PathValue("id"))
	s.respond(w, http.StatusOK, row, err)
}

func (s *Server) create(w http.ResponseWriter, r *http.Request) {
	var data map[string]any
	if !s.decode(w, r, &data) {
		return
	}
	row, err := ws(r).Store.Create(r.Context(), r.PathValue("table"), data)
	s.respond(w, http.StatusCreated, row, err)
}

func (s *Server) update(w http.ResponseWriter, r *http.Request) {
	var data map[string]any
	if !s.decode(w, r, &data) {
		return
	}
	row, err := ws(r).Store.Update(r.Context(), r.PathValue("table"), r.PathValue("id"), data)
	s.respond(w, http.StatusOK, row, err)
}

func (s *Server) delete(w http.ResponseWriter, r *http.Request) {
	err := ws(r).Store.Delete(r.Context(), r.PathValue("table"), r.PathValue("id"))
	s.respond(w, http.StatusOK, map[string]any{"deleted": 1}, err)
}

// file sends a binary column's bytes as a download, typed by what they look
// like (a picture shows as one in the browser's own viewer).
func (s *Server) file(w http.ResponseWriter, r *http.Request) {
	b, err := ws(r).Store.File(r.Context(), r.PathValue("table"), r.PathValue("id"), r.PathValue("column"))
	if err != nil {
		s.respond(w, http.StatusOK, nil, err)
		return
	}
	if b == nil {
		writeError(w, http.StatusNotFound, "there's no file here", nil)
		return
	}
	name := r.PathValue("table") + "-" + r.PathValue("id") + "-" + r.PathValue("column")
	if exts, _ := mime.ExtensionsByType(http.DetectContentType(b)); len(exts) > 0 {
		name += exts[0]
	}
	w.Header().Set("Content-Type", http.DetectContentType(b))
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Write(b)
}

// setFile puts an uploaded file (base64 in JSON) in a binary column, or
// empties it.
func (s *Server) setFile(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Data *string `json:"data"`
	}
	if !s.decode(w, r, &body) {
		return
	}
	var data []byte
	if body.Data != nil {
		var err error
		if data, err = base64.StdEncoding.DecodeString(*body.Data); err != nil {
			writeError(w, http.StatusBadRequest, "data must be base64", nil)
			return
		}
		if data == nil {
			data = []byte{}
		}
	}
	row, err := ws(r).Store.SetFile(r.Context(), r.PathValue("table"), r.PathValue("id"), r.PathValue("column"), data)
	s.respond(w, http.StatusOK, row, err)
}

// importRows adds rows from a file the browser read, all or none; with
// check, it only rehearses.
func (s *Server) importRows(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Rows  []map[string]any `json:"rows"`
		Check bool             `json:"check"`
	}
	if !s.decode(w, r, &body) {
		return
	}
	res, err := ws(r).Store.Import(r.Context(), r.PathValue("table"), body.Rows, body.Check)
	if err == nil && !body.Check && res.Rows > 0 {
		s.log.Info("imported rows", "account", ws(r).Account, "table", r.PathValue("table"), "rows", res.Rows)
	}
	s.respond(w, http.StatusOK, res, err)
}

// empty deletes every row of a table, once its name is typed.
func (s *Server) empty(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Confirm string `json:"confirm"`
	}
	if !s.decode(w, r, &body) {
		return
	}
	n, err := ws(r).Store.EmptyTable(r.Context(), r.PathValue("table"), body.Confirm)
	if err == nil {
		s.log.Info("emptied a table", "account", ws(r).Account, "table", r.PathValue("table"), "rows", n)
	}
	s.respond(w, http.StatusOK, map[string]any{"deleted": n}, err)
}

func (s *Server) bulk(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs    []any          `json:"ids"`
		Set    map[string]any `json:"set"`
		Delete bool           `json:"delete"`
	}
	if !s.decode(w, r, &body) {
		return
	}
	table := r.PathValue("table")
	switch {
	case body.Delete && body.Set != nil:
		writeError(w, http.StatusBadRequest, "send either set or delete, not both", nil)
	case body.Delete:
		n, err := ws(r).Store.BulkDelete(r.Context(), table, body.IDs)
		s.respond(w, http.StatusOK, map[string]any{"affected": n}, err)
	default:
		n, err := ws(r).Store.BulkUpdate(r.Context(), table, body.IDs, body.Set)
		s.respond(w, http.StatusOK, map[string]any{"affected": n}, err)
	}
}

func (s *Server) options(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var ids []any
	if q.Has("ids") {
		ids = []any{}
		for _, id := range strings.Split(q.Get("ids"), ",") {
			if id = strings.TrimSpace(id); id != "" {
				ids = append(ids, id)
			}
		}
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	opts, more, err := ws(r).Store.Options(r.Context(), r.PathValue("table"), r.PathValue("column"), q.Get("q"), ids, limit)
	s.respond(w, http.StatusOK, map[string]any{"options": opts, "more": more}, err)
}

// search looks for text in every table, within the query time limit.
func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Q string `json:"q"`
	}
	if !s.decode(w, r, &body) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.cfg.QueryLimit())
	defer cancel()
	hits, err := ws(r).Store.Search(ctx, body.Q)
	s.respond(w, http.StatusOK, map[string]any{"results": hits}, err)
}

// processes lists the queries running in the database, as the account's
// rights let it see them.
func (s *Server) processes(w http.ResponseWriter, r *http.Request) {
	wsp := ws(r)
	if !wsp.Store.Model.Processes {
		writeError(w, http.StatusNotFound, "running queries aren't shown here: set processes: true in the config (not on SQLite)", nil)
		return
	}
	list, err := wsp.DB.Processes(r.Context())
	if err != nil {
		s.log.Error("listing processes", "err", err)
		writeError(w, http.StatusInternalServerError, "reading the running queries: "+err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"processes": list})
}

// stopProcess asks the database to stop one running query.
func (s *Server) stopProcess(w http.ResponseWriter, r *http.Request) {
	wsp := ws(r)
	if !wsp.Store.Model.Processes {
		writeError(w, http.StatusNotFound, "running queries aren't shown here", nil)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "no such query", nil)
		return
	}
	if err := wsp.DB.StopQuery(r.Context(), id); err != nil {
		if errors.Is(err, db.ErrNotStopped) {
			writeError(w, http.StatusConflict, err.Error(), nil)
			return
		}
		s.log.Error("stopping a query", "err", err)
		writeError(w, http.StatusInternalServerError, "stopping the query: "+err.Error(), nil)
		return
	}
	s.log.Info("stopped a query", "account", wsp.Account, "process", id)
	writeJSON(w, http.StatusOK, map[string]any{"stopped": true})
}

type queryBody struct {
	SQL          string `json:"sql"`
	AllowChanges bool   `json:"allow_changes"`
	Explain      bool   `json:"explain"`
}

func (s *Server) queryBody(w http.ResponseWriter, r *http.Request) (queryBody, bool) {
	var body queryBody
	if s.cfg.QueryMode() == "off" {
		writeError(w, http.StatusNotFound, "the query page is off in the config", nil)
		return body, false
	}
	if !s.decode(w, r, &body) {
		return body, false
	}
	if strings.TrimSpace(body.SQL) == "" {
		writeError(w, http.StatusBadRequest, "write a query first", nil)
		return body, false
	}
	return body, true
}

// query runs one statement with the logged-in account's own rights. Reading
// is always allowed; a statement that changes data runs only where the config
// says query: write, and only after the person confirms it.
func (s *Server) query(w http.ResponseWriter, r *http.Request) {
	body, ok := s.queryBody(w, r)
	if !ok {
		return
	}
	res, err := ws(r).Store.Query(r.Context(), body.SQL, store.QueryOptions{
		Write:        s.cfg.QueryMode() == "write",
		AllowChanges: body.AllowChanges,
		Explain:      body.Explain,
		Timeout:      s.cfg.QueryLimit(),
	})
	var timeout *store.QueryTimeoutError
	switch {
	case errors.Is(err, store.ErrQueryNeedsConfirm):
		writeJSON(w, http.StatusConflict, map[string]any{"error": "This query changes data. Run it?", "needs_confirm": true})
		return
	case errors.Is(err, store.ErrQueryReadOnly):
		writeError(w, http.StatusForbidden, "Queries here can only read, and this one changes data. To allow changes, set query: write in the config.", nil)
		return
	case errors.As(err, &timeout):
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}
	if err == nil && res.Changed != nil {
		// Changes made by hand are worth a line in the log: who, and what.
		s.log.Info("query changed data", "account", ws(r).Account, "rows", *res.Changed, "sql", body.SQL)
	}
	if err == nil && changesStructure.MatchString(body.SQL) {
		// A table made, changed or dropped: read the database again, so
		// every page shows it as it is now.
		if rerr := s.accounts.Refresh(r.Context(), ws(r).Database); rerr != nil {
			s.log.Error("rereading the database", "err", rerr)
		}
	}
	s.respond(w, http.StatusOK, res, err)
}

// changesStructure spots statements that change tables rather than rows.
var changesStructure = regexp.MustCompile(`(?im)^\s*(create|alter|drop|rename|comment\s+on|exec(ute)?\s+sp_rename)\b`)

// queryDownload sends every row of a reading statement as a CSV or Excel
// download. Errors before the first row still come back as JSON.
func (s *Server) queryDownload(format string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, ok := s.queryBody(w, r)
		if !ok {
			return
		}
		out := &lazyDownload{w: w, name: "query." + format, format: format}
		err := ws(r).Store.QueryExport(r.Context(), body.SQL, s.cfg.QueryLimit(), out.sheet("Query"))
		if err == nil || out.started {
			if err != nil {
				s.log.Error("query download", "err", err)
			}
			return
		}
		if errors.Is(err, store.ErrQueryReadOnly) {
			writeError(w, http.StatusForbidden, "A download only reads, and this query changes data.", nil)
			return
		}
		s.respond(w, http.StatusOK, nil, err)
	}
}

// listDownload sends a table's list as filtered, every row, as a CSV or
// Excel download.
func (s *Server) listDownload(format string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var p store.ListParams
		if !s.decodeOptional(w, r, &p) {
			return
		}
		table := r.PathValue("table")
		out := &lazyDownload{w: w, name: table + "." + format, format: format}
		err := ws(r).Store.ListExport(r.Context(), table, p, out.sheet(table))
		if err == nil || out.started {
			if err != nil {
				s.log.Error("list download", "err", err)
			}
			return
		}
		s.respond(w, http.StatusOK, nil, err)
	}
}

// sqlDownload sends a table, or the whole database, as SQL that makes it
// again with every row. It reads every column, hidden ones too (the file
// couldn't be loaded back without them), as the query page can, so it's
// there only where the query page is.
func (s *Server) sqlDownload(oneTable bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.QueryMode() == "off" {
			writeError(w, http.StatusForbidden, "SQL downloads come with the query page, which is off here.", nil)
			return
		}
		var names []string
		name := ws(r).Database
		if name == "" {
			name = "database"
		}
		if oneTable {
			names = []string{r.PathValue("table")}
			name = names[0]
		}
		out := &lazyDownload{w: w, name: name + ".sql", format: "sql"}
		err := ws(r).Store.Dump(r.Context(), names, out)
		if err == nil {
			return
		}
		if out.started {
			s.log.Error("sql download", "err", err)
			fmt.Fprintf(out, "\n-- Stopped here: %v\n", err)
			return
		}
		s.respond(w, http.StatusOK, nil, err)
	}
}

// load runs a SQL file on the database, on one connection and in order, as
// the account: a Download as SQL file loads back as it was. It changes data
// and structure, so it needs query: write; every page then shows the result.
func (s *Server) load(w http.ResponseWriter, r *http.Request) {
	if s.cfg.QueryMode() != "write" {
		writeError(w, http.StatusForbidden, "Loading a SQL file changes the database, so it needs query: write in the config.", nil)
		return
	}
	var body struct {
		SQL string `json:"sql"`
	}
	if !s.decode(w, r, &body) {
		return
	}
	work := ws(r)
	err := work.Load(r.Context(), body.SQL)
	if rerr := s.accounts.Refresh(r.Context(), work.Database); rerr != nil {
		s.log.Error("rereading the database", "err", rerr)
	}
	if err == nil {
		s.log.Info("loaded a SQL file", "account", work.Account, "bytes", len(body.SQL))
	}
	s.respond(w, http.StatusOK, map[string]any{"loaded": true}, err)
}

// backup sends a full backup made by the database's own tool, where one is
// installed (Setup says which), or a copy of a SQLite file. Like a SQL
// download it reads everything, so it's there only where the query page is.
func (s *Server) backup(w http.ResponseWriter, r *http.Request) {
	if s.cfg.QueryMode() == "off" {
		writeError(w, http.StatusForbidden, "Backups come with the query page, which is off here.", nil)
		return
	}
	work := ws(r)
	name := work.Database
	if name == "" {
		name = "database"
	}
	out := &lazyDownload{w: w, name: name + ".sql", format: "sql"}
	if work.Setup.Database.Backup == "file" {
		out.name, out.format = name+".db", "sqlite"
	}
	err := work.Backup(r.Context(), out)
	if err == nil {
		return
	}
	if out.started {
		s.log.Error("backup", "err", err)
		return
	}
	writeError(w, http.StatusBadRequest, err.Error(), nil)
}

// lazyDownload sets the download's headers on the first write, so an error
// that comes before any row can still be sent as JSON.
type lazyDownload struct {
	w       http.ResponseWriter
	name    string
	format  string // csv, xlsx or sql
	started bool
}

var downloadType = map[string]string{
	"csv":    "text/csv; charset=utf-8",
	"xlsx":   "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	"sql":    "application/sql; charset=utf-8",
	"sqlite": "application/vnd.sqlite3",
}

// sheet is where the rows go, in the download's format; title names an
// Excel file's sheet.
func (l *lazyDownload) sheet(title string) store.Sheet {
	if l.format == "xlsx" {
		return store.NewXLSX(l, title)
	}
	return store.NewCSV(l)
}

// idleBody moves the read limit on with each read, so an upload that keeps
// moving isn't cut off, and one that stalls still ends.
type idleBody struct {
	io.ReadCloser
	rc *http.ResponseController
}

func (b idleBody) Read(p []byte) (int, error) {
	_ = b.rc.SetReadDeadline(time.Now().Add(downloadIdle))
	return b.ReadCloser.Read(p)
}

// downloadIdle is how long a download may stall before it's given up. The
// server's own 60-second write limit would cut a big download (a million
// rows, a slow phone) halfway, with nothing to show the file is short; so
// each write moves the limit on instead, and a download that keeps moving
// runs as long as it needs.
const downloadIdle = 60 * time.Second

func (l *lazyDownload) Write(p []byte) (int, error) {
	_ = http.NewResponseController(l.w).SetWriteDeadline(time.Now().Add(downloadIdle))
	if !l.started {
		l.started = true
		l.w.Header().Set("Content-Type", downloadType[l.format])
		l.w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": l.name}))
		l.w.Header().Set("Cache-Control", "no-store")
		l.w.WriteHeader(http.StatusOK)
	}
	return l.w.Write(p)
}

// decode reads a JSON body, keeping numbers exact.
func (s *Server) decode(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(r.Body)
	d.UseNumber()
	if err := d.Decode(v); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "the request is too large", nil)
		} else {
			writeError(w, http.StatusBadRequest, "the request body isn't valid JSON: "+err.Error(), nil)
		}
		return false
	}
	return true
}

// decodeOptional is decode for bodies that may be left out entirely.
func (s *Server) decodeOptional(w http.ResponseWriter, r *http.Request, v any) bool {
	if r.ContentLength == 0 {
		return true
	}
	d := json.NewDecoder(r.Body)
	d.UseNumber()
	if err := d.Decode(v); err != nil && !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "the request body isn't valid JSON: "+err.Error(), nil)
		return false
	}
	return true
}

func (s *Server) respond(w http.ResponseWriter, status int, v any, err error) {
	if err == nil {
		writeJSON(w, status, v)
		return
	}
	var ve *store.ValidationError
	var ce *store.ConflictError
	switch {
	case errors.As(err, &ve):
		writeError(w, http.StatusBadRequest, ve.Error(), ve.Fields)
	case errors.As(err, &ce):
		writeError(w, http.StatusConflict, ce.Message, nil)
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not found", nil)
	case errors.Is(err, store.ErrDenied):
		writeError(w, http.StatusForbidden, "your database account isn't allowed to do this", nil)
	case errors.Is(err, store.ErrForbidden):
		writeError(w, http.StatusForbidden, "this isn't allowed on this table", nil)
	default:
		s.log.Error("request failed", "err", err)
		writeError(w, http.StatusInternalServerError, "database error: "+err.Error(), nil)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string, fields map[string]string) {
	body := map[string]any{"error": msg}
	if len(fields) > 0 {
		body["fields"] = fields
	}
	writeJSON(w, status, body)
}
