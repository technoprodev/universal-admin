package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/technoprodev/universal-admin/internal/db"
)

// Changing accounts from the People page. Guards: only an account that may
// manage accounts; never its own account, a superuser or a group; only
// tables and columns that exist. Every change is logged (never a password)
// and the changed account's open sessions start again with its new rights.

// managing checks the request may change accounts, and finds the target.
// target "" is for creating one.
func (s *Server) managing(w http.ResponseWriter, r *http.Request, target string) (*db.Access, *db.Account, bool) {
	wsp := ws(r)
	if !wsp.Store.Model.People {
		writeError(w, http.StatusForbidden, "only accounts that may create accounts change them", nil)
		return nil, nil, false
	}
	access, err := wsp.DB.Access(r.Context())
	if err != nil {
		s.respondAccounts(w, err)
		return nil, nil, false
	}
	if target == "" {
		return access, nil, true
	}
	me, err := wsp.DB.CurrentUser(r.Context())
	if err != nil {
		s.respondAccounts(w, err)
		return nil, nil, false
	}
	var a *db.Account
	for _, x := range access.Accounts {
		if x.Name == target {
			a = x
		}
	}
	switch {
	case a == nil:
		writeError(w, http.StatusNotFound, "no account "+target, nil)
	case target == me:
		writeError(w, http.StatusForbidden, "you can't change your own account here: someone else, or the database itself, has to", nil)
	case a.Superuser:
		writeError(w, http.StatusForbidden, "superuser accounts are changed in the database itself, not here", nil)
	case !a.CanLogin:
		writeError(w, http.StatusForbidden, "groups are changed in the database itself, not here", nil)
	case !db.AccountName.MatchString(target):
		writeError(w, http.StatusForbidden, "this page changes accounts with plain names only (letters, digits, _)", nil)
	default:
		return access, a, true
	}
	return nil, nil, false
}

func (s *Server) respondAccounts(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, db.ErrAccountName):
		writeError(w, http.StatusBadRequest, err.Error(), map[string]string{"name": err.Error()})
	case errors.Is(err, db.ErrAccessHidden), db.IsDenied(err):
		writeError(w, http.StatusForbidden, "the database refused: "+err.Error(), nil)
	default:
		// The database's own words: a taken name, a role that still owns tables.
		writeError(w, http.StatusBadRequest, "the database refused: "+err.Error(), nil)
	}
}

// afterChange answers with everyone's rights as they are now.
func (s *Server) afterChange(w http.ResponseWriter, r *http.Request, changed string) {
	if changed != "" {
		s.accounts.Forget(changed)
	}
	access, err := ws(r).DB.Access(r.Context())
	if err != nil {
		s.respondAccounts(w, err)
		return
	}
	writeJSON(w, http.StatusOK, access)
}

func (s *Server) who(r *http.Request) string {
	if a := ws(r).Account; a != "" {
		return a
	}
	return "(the config's account)"
}

func (s *Server) createAccount(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.managing(w, r, ""); !ok {
		return
	}
	var body struct {
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if !s.decode(w, r, &body) {
		return
	}
	body.Name = strings.TrimSpace(body.Name)
	if len(body.Password) < 8 {
		writeError(w, http.StatusBadRequest, "check the form", map[string]string{"password": "at least 8 characters"})
		return
	}
	if err := ws(r).DB.CreateAccount(r.Context(), body.Name, body.Password); err != nil {
		s.respondAccounts(w, err)
		return
	}
	s.log.Info("account created", "by", s.who(r), "account", body.Name)
	s.afterChange(w, r, "")
}

func (s *Server) changeAccount(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	_, current, ok := s.managing(w, r, name)
	if !ok {
		return
	}
	var body struct {
		Password *string `json:"password"`
		db.RightsChange
	}
	if !s.decode(w, r, &body) {
		return
	}
	schema := ws(r).Store.Schema()
	for t, cols := range body.Columns {
		st := schema.Table(t)
		if st == nil {
			writeError(w, http.StatusBadRequest, "no table "+t, nil)
			return
		}
		for c := range cols {
			if st.Column(c) == nil {
				writeError(w, http.StatusBadRequest, "no column "+t+"."+c, nil)
				return
			}
		}
	}
	for t := range body.Tables {
		if schema.Table(t) == nil {
			writeError(w, http.StatusBadRequest, "no table "+t, nil)
			return
		}
	}
	if body.Password != nil {
		if len(*body.Password) < 8 {
			writeError(w, http.StatusBadRequest, "check the form", map[string]string{"password": "at least 8 characters"})
			return
		}
		if err := ws(r).DB.SetPassword(r.Context(), name, *body.Password); err != nil {
			s.respondAccounts(w, err)
			return
		}
		s.log.Info("password set", "by", s.who(r), "account", name)
	}
	done, err := ws(r).DB.SetRights(r.Context(), name, current, body.RightsChange)
	if err != nil {
		s.respondAccounts(w, err)
		return
	}
	if len(done) > 0 {
		s.log.Info("rights changed", "by", s.who(r), "account", name, "sql", strings.Join(done, "; "))
	}
	s.afterChange(w, r, name)
}

func (s *Server) dropAccount(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if _, _, ok := s.managing(w, r, name); !ok {
		return
	}
	if err := ws(r).DB.DropAccount(r.Context(), name); err != nil {
		s.respondAccounts(w, err)
		return
	}
	s.log.Info("account removed", "by", s.who(r), "account", name)
	s.afterChange(w, r, name)
}
