// Package workspace holds what one database account sees of one database:
// its connection, the tables it may read, the admin built from them, and its
// Setup page. Each login and database gets its own, opened on first use and
// reused; when nobody logs in and the config names the database, there is
// one, opened at start.
package workspace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"sync"
	"time"

	"github.com/technoprodev/universal-admin/internal/config"
	"github.com/technoprodev/universal-admin/internal/db"
	"github.com/technoprodev/universal-admin/internal/model"
	"github.com/technoprodev/universal-admin/internal/store"
)

var (
	ErrBadLogin   = errors.New("wrong username or password")
	ErrSuperuser  = errors.New("superuser accounts can't log in here: use an account with only the rights this admin needs, or set allow_superuser: true in the config")
	ErrNoDatabase = errors.New("no such database, or your account may not open it")
)

// BadServerError is a typed server address that isn't one.
type BadServerError struct{ Err error }

func (e *BadServerError) Error() string { return e.Err.Error() }

type Workspace struct {
	Account  string // the database account; "" when nobody logs in
	Database string
	// address is where the database is, with the account's password: for a
	// full backup, which runs the database's own tool as that account.
	address string
	DB      *db.DB
	Store   *store.Store
	Setup   *model.Setup
	used    time.Time
}

// Choice is a database people may pick.
type Choice struct {
	Name  string `json:"name"`
	Label string `json:"label"`
}

// Manager opens and keeps workspaces.
type Manager struct {
	cfg   *config.Config
	fixed *Workspace

	mu   sync.Mutex
	open map[string]*Workspace // by login and database, hashed
	stop chan struct{}
}

// IdleAfter is how long a connection stays open unused.
const IdleAfter = 30 * time.Minute

// New starts a manager. When nobody logs in it reaches the database now, so
// a wrong config or an unreachable server shows at start.
func New(ctx context.Context, cfg *config.Config) (*Manager, error) {
	m := &Manager{cfg: cfg, open: map[string]*Workspace{}, stop: make(chan struct{})}
	if !cfg.LoginRequired() {
		if !cfg.PicksDatabase() {
			w, err := m.build(ctx, config.Login{}, cfg.DatabaseName())
			if err != nil {
				return nil, err
			}
			m.fixed = w
			return m, nil
		}
		if _, err := m.Databases(ctx, config.Login{}); err != nil {
			return nil, err
		}
	}
	go m.closeIdle()
	return m, nil
}

// LoginRequired says whether people log in.
func (m *Manager) LoginRequired() bool { return m.cfg.LoginRequired() }

// Fixed is the one workspace when nobody logs in and the database is named.
func (m *Manager) Fixed() *Workspace {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.fixed
}

// Refresh rereads a database's structure after it changed (a table made or
// altered from the admin): its open workspaces are dropped, so the next
// request reads the database again. Their connections close a minute
// later, once requests still using them are done.
func (m *Manager) Refresh(ctx context.Context, database string) error {
	closeLater := func(w *Workspace) { time.AfterFunc(time.Minute, func() { w.DB.Close() }) }
	if f := m.Fixed(); f != nil {
		w, err := m.build(ctx, config.Login{}, m.cfg.DatabaseName())
		if err != nil {
			return err
		}
		m.mu.Lock()
		m.fixed = w
		m.mu.Unlock()
		closeLater(f)
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for key, w := range m.open {
		if w.Database == database {
			delete(m.open, key)
			closeLater(w)
		}
	}
	return nil
}

// complete fills in what the config's URL already says, so the account a
// login stands for is the one that connects.
func (m *Manager) complete(l config.Login) config.Login {
	if !m.cfg.LoginRequired() {
		return config.Login{}
	}
	if u := m.cfg.FixedUsername(); u != "" {
		l.Username = u
	}
	if !m.cfg.AsksServer() && !m.cfg.PicksServer() {
		l.Server = ""
	}
	if !m.cfg.AnyServer {
		l.System = ""
	}
	return l
}

// Check verifies a login with the database server itself, and refuses
// superusers unless the config allows them.
func (m *Manager) Check(ctx context.Context, l config.Login) (config.Login, error) {
	l = m.complete(l)
	if !m.cfg.LoginRequired() {
		return l, nil
	}
	if m.cfg.AnyServer {
		if err := config.CheckSystem(l.System); err != nil {
			return l, &BadServerError{err}
		}
		if l.System == "sqlite" {
			// A file has no account: opening it is the check, and the
			// file's name stands in for the account (the sidebar shows it,
			// with Log out to close it).
			if err := config.CheckFile(l.Server); err != nil {
				return l, &BadServerError{err}
			}
			l.Username, l.Password = filepath.Base(l.Server), ""
			_, err := m.For(ctx, l, config.FileDatabase(l.Server))
			return l, err
		}
	}
	if m.cfg.PicksServer() {
		if err := m.cfg.CheckPickedServer(l.Server); err != nil {
			return l, &BadServerError{err}
		}
	}
	if m.cfg.AsksServer() {
		if err := config.CheckServer(l.Server); err != nil {
			return l, &BadServerError{err}
		}
	}
	if l.Username == "" {
		return l, ErrBadLogin
	}
	if !m.cfg.PicksDatabase() {
		_, err := m.For(ctx, l, m.cfg.DatabaseName())
		return l, err
	}
	conn, err := m.serverConn(ctx, l)
	if err != nil {
		return l, err
	}
	defer conn.Close()
	return l, m.refuseSuperuser(ctx, conn)
}

// serverConn connects to the server only (no particular database).
func (m *Manager) serverConn(ctx context.Context, l config.Login) (*db.DB, error) {
	var last error
	for _, name := range db.ServerDatabase(m.cfg.DriverFor(l)) {
		conn, err := db.Open(ctx, m.cfg.URLFor(l, name))
		if err == nil {
			return conn, nil
		}
		if db.IsBadLogin(err) && m.cfg.LoginRequired() {
			return nil, ErrBadLogin
		}
		last = err
		if !db.IsNoDatabase(err) {
			break
		}
	}
	return nil, last
}

func (m *Manager) refuseSuperuser(ctx context.Context, conn *db.DB) error {
	if !m.cfg.LoginRequired() || m.cfg.SuperusersAllowed() {
		return nil
	}
	super, err := conn.Superuser(ctx)
	if err != nil {
		return fmt.Errorf("checking the account's rights: %w", err)
	}
	if super {
		return ErrSuperuser
	}
	return nil
}

// Databases lists the databases a login may pick: those the account may
// open, and with only_listed, only those named in the config, in its order.
func (m *Manager) Databases(ctx context.Context, l config.Login) ([]Choice, error) {
	if !m.cfg.PicksDatabase() {
		name := m.cfg.DatabaseName()
		return []Choice{{Name: name, Label: m.cfg.DatabaseLabel(name)}}, nil
	}
	l = m.complete(l)
	if m.cfg.AnyServer && l.System == "sqlite" {
		name := config.FileDatabase(l.Server)
		return []Choice{{Name: name, Label: m.cfg.DatabaseLabel(name)}}, nil
	}
	conn, err := m.serverConn(ctx, l)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	names, err := conn.Databases(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing databases: %w", err)
	}
	if m.cfg.OnlyListed {
		has := map[string]bool{}
		for _, n := range names {
			has[n] = true
		}
		names = names[:0]
		for _, n := range m.cfg.Databases.Keys {
			if has[n] {
				names = append(names, n)
			}
		}
	}
	out := []Choice{}
	for _, n := range names {
		out = append(out, Choice{Name: n, Label: m.cfg.DatabaseLabel(n)})
	}
	return out, nil
}

// Allowed says whether the config lets people open a database at all.
func (m *Manager) Allowed(database string) bool {
	if !m.cfg.PicksDatabase() {
		return database == m.cfg.DatabaseName()
	}
	if m.cfg.OnlyListed {
		_, ok := m.cfg.Databases.Get(database)
		return ok
	}
	return database != ""
}

// For returns the workspace of a login in a database, opening it if
// needed. The first time, the database checks the password itself.
func (m *Manager) For(ctx context.Context, l config.Login, database string) (*Workspace, error) {
	if f := m.Fixed(); f != nil {
		return f, nil
	}
	if !m.Allowed(database) {
		return nil, ErrNoDatabase
	}
	l = m.complete(l)
	if m.cfg.LoginRequired() && l.Username == "" && m.cfg.DriverFor(l) != "sqlite" {
		return nil, ErrBadLogin
	}
	sum := sha256.Sum256([]byte(l.System + "\x00" + l.Server + "\x00" + l.Username + "\x00" + l.Password + "\x00" + database))
	key := hex.EncodeToString(sum[:])

	m.mu.Lock()
	if w, ok := m.open[key]; ok {
		w.used = time.Now()
		m.mu.Unlock()
		return w, nil
	}
	m.mu.Unlock()

	w, err := m.build(ctx, l, database)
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

func (m *Manager) build(ctx context.Context, l config.Login, database string) (*Workspace, error) {
	login := m.cfg.LoginRequired()
	address := m.cfg.URLFor(l, database)
	conn, err := db.Open(ctx, address)
	if err != nil {
		switch {
		case db.IsNoDatabase(err):
			return nil, ErrNoDatabase
		case login && db.IsBadLogin(err):
			return nil, ErrBadLogin
		}
		return nil, err
	}
	fail := func(err error) (*Workspace, error) {
		conn.Close()
		return nil, err
	}
	if err := m.refuseSuperuser(ctx, conn); err != nil {
		return fail(err)
	}
	schema, err := conn.Schema(ctx)
	if err != nil {
		return fail(fmt.Errorf("reading the database's tables: %w", err))
	}
	// An account may see only part of the database: settings about the rest
	// are left out for it, not an error.
	resolve := model.Resolve
	if login {
		resolve = model.ResolveFor
	}
	settings := m.cfg.DatabaseSettings(database)
	if m.cfg.Dev {
		// Dev mode: a copy, so the config itself stays as written.
		dev := config.Database{}
		if settings != nil {
			dev = *settings
		}
		dev.ShowAll = true
		settings = &dev
	}
	mdl, err := resolve(settings, schema)
	if err != nil {
		return fail(fmt.Errorf("the settings under databases.%s don't match the database:\n%w", database, err))
	}
	if manages, err := conn.ManagesAccounts(ctx); err == nil {
		mdl.People = manages
	}
	mdl.Processes = m.cfg.ProcessesOn() && conn.Driver != "sqlite"
	setup := model.Explain(m.cfg, database, schema, mdl, l.Username)
	setup.Database.Driver, setup.Database.Version, setup.Database.Server = conn.Driver, conn.Version(ctx), m.cfg.ServerFor(l)
	setup.Database.Backup = conn.BackupTool(ctx)
	if conn.Driver != "sqlite" {
		setup.Database.Account = setup.Login.Account
	} else {
		setup.Login.Mode, setup.Login.Account = "none", ""
	}
	rows, fallback := db.TypeTable(conn.Driver)
	setup.Types, setup.TypesFallback = []model.SetupType{}, string(fallback)
	for _, r := range rows {
		w, f := model.KindDefaults(string(r.Kind))
		setup.Types = append(setup.Types, model.SetupType{Kind: string(r.Kind), Types: r.Types, Widget: w, Filter: f})
	}
	st := store.New(conn, schema, mdl)
	setup.ViewSQL = map[string]string{}
	for _, v := range mdl.Views {
		setup.ViewSQL[v.Name] = st.ViewSQL(v)
	}
	return &Workspace{
		address:  address,
		Account:  l.Username,
		Database: database,
		DB:       conn,
		Store:    st,
		Setup:    setup,
		used:     time.Now(),
	}, nil
}

// Forget closes an account's open workspaces, so its next request sees its
// rights as they are now.
func (m *Manager) Forget(account string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for key, w := range m.open {
		if w.Account == account {
			w.DB.Close()
			delete(m.open, key)
		}
	}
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

// Backup writes a full backup of the workspace's database with its own
// tool, as the workspace's account (see db.Backup).
func (w *Workspace) Backup(ctx context.Context, out io.Writer) error {
	return w.DB.Backup(ctx, w.address, out)
}

// Load runs a SQL script on the workspace's database, as its account (see
// db.Load).
func (w *Workspace) Load(ctx context.Context, script string) error {
	return w.DB.Load(ctx, w.address, script)
}
