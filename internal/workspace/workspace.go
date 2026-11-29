// Package workspace holds what one database account sees: its connection,
// the tables it may read, the admin built from them, and its Setup page.
// With logins (Adminer's way) each account gets its own, opened at login
// and reused; without, there is one, opened at start.
package workspace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/technoprodev/universal-admin/internal/config"
	"github.com/technoprodev/universal-admin/internal/db"
	"github.com/technoprodev/universal-admin/internal/model"
	"github.com/technoprodev/universal-admin/internal/store"
)

var (
	ErrBadLogin  = errors.New("wrong username or password")
	ErrSuperuser = errors.New("superuser accounts can't log in here: use an account with only the rights this admin needs, or set allow_superuser: true in the config")
)

type Workspace struct {
	Account string // the database account; "" without logins
	DB      *db.DB
	Store   *store.Store
	Setup   *model.Setup
	used    time.Time
}

// Manager opens and keeps workspaces.
type Manager struct {
	cfg   *config.Config
	fixed *Workspace

	mu   sync.Mutex
	open map[string]*Workspace // by account and a hash of its password
	stop chan struct{}
}

// IdleAfter is how long an account's connection stays open unused.
const IdleAfter = 30 * time.Minute

// New starts a manager. Without logins it opens the one workspace now, so
// a wrong config or an unreachable database shows at start.
func New(ctx context.Context, cfg *config.Config) (*Manager, error) {
	m := &Manager{cfg: cfg, open: map[string]*Workspace{}, stop: make(chan struct{})}
	if !cfg.LoginRequired() {
		w, err := m.build(ctx, cfg.Database, "", false)
		if err != nil {
			return nil, err
		}
		m.fixed = w
		return m, nil
	}
	go m.closeIdle()
	return m, nil
}

// LoginRequired says whether people log in with database accounts.
func (m *Manager) LoginRequired() bool { return m.fixed == nil }

// Fixed is the one workspace when nobody logs in.
func (m *Manager) Fixed() *Workspace { return m.fixed }

// For returns the workspace of an account, opening it if needed. The first
// time, it checks the password with the database itself and refuses
// superusers unless the config allows them.
func (m *Manager) For(ctx context.Context, username, password string) (*Workspace, error) {
	if m.fixed != nil {
		return m.fixed, nil
	}
	if username == "" {
		return nil, ErrBadLogin
	}
	sum := sha256.Sum256([]byte(username + "\x00" + password))
	key := hex.EncodeToString(sum[:])

	m.mu.Lock()
	if w, ok := m.open[key]; ok {
		w.used = time.Now()
		m.mu.Unlock()
		return w, nil
	}
	m.mu.Unlock()

	w, err := m.build(ctx, m.cfg.DatabaseAs(username, password), username, true)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if existing, ok := m.open[key]; ok { // opened meanwhile by another request
		w.DB.Close()
		return existing, nil
	}
	m.open[key] = w
	return w, nil
}

func (m *Manager) build(ctx context.Context, url, account string, login bool) (*Workspace, error) {
	conn, err := db.Open(ctx, url)
	if err != nil {
		if login && db.IsBadLogin(err) {
			return nil, ErrBadLogin
		}
		return nil, err
	}
	fail := func(err error) (*Workspace, error) {
		conn.Close()
		return nil, err
	}
	if login && !m.cfg.AllowSuperuser {
		super, err := conn.Superuser(ctx)
		if err != nil {
			return fail(fmt.Errorf("checking the account's rights: %w", err))
		}
		if super {
			return fail(ErrSuperuser)
		}
	}
	schema, err := conn.Schema(ctx)
	if err != nil {
		return fail(fmt.Errorf("reading the database's tables: %w", err))
	}
	// An account may see only part of the database: config about the rest
	// is left out for it, not an error.
	resolve := model.Resolve
	if login {
		resolve = model.ResolveFor
	}
	mdl, err := resolve(m.cfg, schema)
	if err != nil {
		return fail(fmt.Errorf("the config doesn't match the database:\n%w", err))
	}
	return &Workspace{
		Account: account,
		DB:      conn,
		Store:   store.New(conn, schema, mdl),
		Setup:   model.Explain(m.cfg, schema, mdl, account),
		used:    time.Now(),
	}, nil
}

func (m *Manager) closeIdle() {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		select {
		case <-m.stop:
			return
		case <-tick.C:
			m.mu.Lock()
			for key, w := range m.open {
				if time.Since(w.used) > IdleAfter {
					w.DB.Close()
					delete(m.open, key)
				}
			}
			m.mu.Unlock()
		}
	}
}

// Close closes every connection.
func (m *Manager) Close() {
	if m.fixed != nil {
		m.fixed.DB.Close()
		return
	}
	close(m.stop)
	m.mu.Lock()
	defer m.mu.Unlock()
	for key, w := range m.open {
		w.DB.Close()
		delete(m.open, key)
	}
}
