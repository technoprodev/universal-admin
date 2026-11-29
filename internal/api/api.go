// Package api serves the JSON API and the embedded web app from one handler.
//
//	GET    /api/session                          who is logged in, and whether login is needed
//	POST   /api/login  {username, password}
//	POST   /api/logout
//	GET    /api/schema                           the resolved model the UI renders
//	GET    /api/setup                            the configuration in effect, for reading
//	POST   /api/tables/{table}/list              {page, per_page, sort, search, filters, parent}
//	POST   /api/tables/{table}/rows              create
//	GET    /api/tables/{table}/rows/{id}
//	PATCH  /api/tables/{table}/rows/{id}         change some columns
//	DELETE /api/tables/{table}/rows/{id}
//	POST   /api/tables/{table}/bulk              {ids, set} or {ids, delete: true}
//	GET    /api/tables/{table}/columns/{column}/options?q=&ids=1,2&limit=
//	POST   /api/views/{view}/list                {page, per_page, sort, search}
//
// Errors are {"error": "...", "fields": {"column": "what is wrong"}}.
package api

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/technoprodev/universal-admin/internal/config"
	"github.com/technoprodev/universal-admin/internal/model"
	"github.com/technoprodev/universal-admin/internal/store"
)

const maxBody = 1 << 20

type Server struct {
	store    *store.Store
	sessions *sessions
	log      *slog.Logger
	mux      *http.ServeMux
	setup    *model.Setup // fixed for the life of the process, like the model
}

// New builds the handler. web serves the app for every path outside /api
// (nil serves nothing there). secret signs login cookies; nil makes a random
// one, so logins last until the program stops.
func New(cfg *config.Config, st *store.Store, web http.Handler, secret []byte, log *slog.Logger) *Server {
	s := &Server{store: st, sessions: newSessions(cfg.Users, secret), log: log, mux: http.NewServeMux()}
	s.setup = model.Explain(cfg, st.Schema(), st.Model)
	open := func(pattern string, h http.HandlerFunc) { s.mux.Handle(pattern, h) }
	guarded := func(pattern string, h http.HandlerFunc) { s.mux.Handle(pattern, s.requireLogin(h)) }

	open("GET /api/session", s.session)
	open("POST /api/login", s.login)
	open("POST /api/logout", s.logout)
	guarded("GET /api/schema", s.schema)
	guarded("GET /api/setup", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, http.StatusOK, s.setup) })
	guarded("POST /api/tables/{table}/list", s.list)
	guarded("POST /api/tables/{table}/rows", s.create)
	guarded("GET /api/tables/{table}/rows/{id}", s.get)
	guarded("PATCH /api/tables/{table}/rows/{id}", s.update)
	guarded("DELETE /api/tables/{table}/rows/{id}", s.delete)
	guarded("POST /api/tables/{table}/bulk", s.bulk)
	guarded("GET /api/tables/{table}/columns/{column}/options", s.options)
	guarded("POST /api/views/{view}/list", s.viewList)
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
	if strings.HasPrefix(r.URL.Path, "/api/") && r.Method != http.MethodGet && r.Method != http.MethodHead {
		// Another site can't send Content-Type: application/json without the
		// browser asking this server first, which it never allows. With the
		// SameSite cookie, that stops forged requests, even bodiless ones.
		mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if mt != "application/json" {
			writeError(w, http.StatusUnsupportedMediaType, "send JSON with Content-Type: application/json", nil)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	}
	s.mux.ServeHTTP(w, r)
	if strings.HasPrefix(r.URL.Path, "/api/") {
		s.log.Debug("request", "method", r.Method, "path", r.URL.Path, "took", time.Since(start))
	}
}

func (s *Server) requireLogin(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.sessions.enabled() && s.sessions.user(r) == "" {
			writeError(w, http.StatusUnauthorized, "log in first", nil)
			return
		}
		next(w, r)
	})
}

func (s *Server) session(w http.ResponseWriter, r *http.Request) {
	user := s.sessions.user(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"login_required": s.sessions.enabled(),
		"user":           nullable(user),
		"app_name":       s.store.Model.AppName,
	})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if !s.sessions.enabled() {
		writeError(w, http.StatusBadRequest, "this admin has no users, so there is nothing to log in to", nil)
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !s.decode(w, r, &body) {
		return
	}
	if !s.sessions.check(body.Username, body.Password) {
		s.log.Warn("failed login", "username", body.Username, "remote", r.RemoteAddr)
		writeError(w, http.StatusUnauthorized, "wrong username or password", nil)
		return
	}
	s.sessions.setCookie(w, r, s.sessions.token(body.Username), int(sessionLength.Seconds()))
	writeJSON(w, http.StatusOK, map[string]any{"user": body.Username})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	s.sessions.setCookie(w, r, "", -1)
	writeJSON(w, http.StatusOK, map[string]any{"user": nil})
}

func (s *Server) schema(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Model)
}

func (s *Server) list(w http.ResponseWriter, r *http.Request) {
	var p store.ListParams
	if !s.decodeOptional(w, r, &p) {
		return
	}
	res, err := s.store.List(r.Context(), r.PathValue("table"), p)
	s.respond(w, http.StatusOK, res, err)
}

func (s *Server) viewList(w http.ResponseWriter, r *http.Request) {
	var p store.ListParams
	if !s.decodeOptional(w, r, &p) {
		return
	}
	res, err := s.store.ViewList(r.Context(), r.PathValue("view"), p)
	s.respond(w, http.StatusOK, res, err)
}

func (s *Server) get(w http.ResponseWriter, r *http.Request) {
	row, err := s.store.Get(r.Context(), r.PathValue("table"), r.PathValue("id"))
	s.respond(w, http.StatusOK, row, err)
}

func (s *Server) create(w http.ResponseWriter, r *http.Request) {
	var data map[string]any
	if !s.decode(w, r, &data) {
		return
	}
	row, err := s.store.Create(r.Context(), r.PathValue("table"), data)
	s.respond(w, http.StatusCreated, row, err)
}

func (s *Server) update(w http.ResponseWriter, r *http.Request) {
	var data map[string]any
	if !s.decode(w, r, &data) {
		return
	}
	row, err := s.store.Update(r.Context(), r.PathValue("table"), r.PathValue("id"), data)
	s.respond(w, http.StatusOK, row, err)
}

func (s *Server) delete(w http.ResponseWriter, r *http.Request) {
	err := s.store.Delete(r.Context(), r.PathValue("table"), r.PathValue("id"))
	s.respond(w, http.StatusOK, map[string]any{"deleted": 1}, err)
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
		n, err := s.store.BulkDelete(r.Context(), table, body.IDs)
		s.respond(w, http.StatusOK, map[string]any{"affected": n}, err)
	default:
		n, err := s.store.BulkUpdate(r.Context(), table, body.IDs, body.Set)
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
	opts, more, err := s.store.Options(r.Context(), r.PathValue("table"), r.PathValue("column"), q.Get("q"), ids, limit)
	s.respond(w, http.StatusOK, map[string]any{"options": opts, "more": more}, err)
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

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}
