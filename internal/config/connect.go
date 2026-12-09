package config

import (
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
)

// The connect URL: whatever it leaves out, the login page asks for.
//
//	postgres://ana:pw@db/shop   straight into shop, nobody logs in
//	postgres://ana:pw@db        straight in, then pick a database
//	postgres://ana@db/shop      asks for the password
//	postgres://db/shop          asks for username and password
//	postgres://db               ... then pick a database
//	postgres://                 asks for the server too
//	sqlite:./shop.db            straight in: SQLite has no accounts
//	(no config and no --db)     asks for the database type too (AnyServer)
//
// Nobody logging in, or a typed server, means this machine only (LocalOnly).

// Login is what a person typed on the login page.
type Login struct {
	System   string `json:"system"` // the database type, when people pick it
	Server   string `json:"server"`
	Username string `json:"username"`
	Password string `json:"password"`
}

// Login fields the page may ask for.
const (
	AskSystem   = "system"
	AskServer   = "server"
	AskUsername = "username"
	AskPassword = "password"
)

func (c *Config) checkConnect() error {
	driver, _, err := SplitDatabaseURL(c.Connect)
	if err != nil {
		return err
	}
	if driver == "sqlite" {
		return nil
	}
	u, err := url.Parse(c.Connect)
	if err != nil {
		return fmt.Errorf("connect: %q isn't a URL: %v", redact(c.Connect), err)
	}
	if strings.Contains(strings.Trim(u.Path, "/"), "/") {
		return fmt.Errorf("connect: %q names more than a database; the path is just the database name, e.g. postgres://localhost/shop", redact(c.Connect))
	}
	return nil
}

// Driver is sqlite, mysql or postgres.
func (c *Config) Driver() string {
	d, _, _ := SplitDatabaseURL(c.Connect)
	return d
}

// Systems are the database types people may pick at login with AnyServer:
// those with servers and accounts.
var Systems = []string{"postgres", "mysql", "sqlserver"}

// DriverFor is the database type a login uses: the one picked at login
// with AnyServer, the connect URL's otherwise.
func (c *Config) DriverFor(l Login) string {
	if c.AnyServer {
		return l.System
	}
	return c.Driver()
}

// CheckSystem refuses a picked database type that isn't one of Systems.
func CheckSystem(s string) error {
	if !contains(Systems, s) {
		return fmt.Errorf("pick the database type: one of %s", strings.Join(Systems, ", "))
	}
	return nil
}

// ServerFor says where the database is: the server someone typed at login,
// or the one in connect; for SQLite, the file.
func (c *Config) ServerFor(l Login) string {
	if c.Driver() == "sqlite" {
		_, rest, _ := SplitDatabaseURL(c.Connect)
		return rest
	}
	if l.Server != "" {
		return l.Server
	}
	return c.parsed().Host
}

func (c *Config) parsed() *url.URL {
	u, err := url.Parse(c.Connect)
	if err != nil {
		return &url.URL{}
	}
	return u
}

// Asks lists what the login page asks for, in order; empty when nobody
// logs in.
func (c *Config) Asks() []string {
	if c.AnyServer {
		return []string{AskSystem, AskServer, AskUsername, AskPassword}
	}
	if c.Driver() == "sqlite" {
		return nil
	}
	u := c.parsed()
	var out []string
	if u.Host == "" {
		out = append(out, AskServer)
	}
	if u.User == nil || u.User.Username() == "" {
		out = append(out, AskUsername, AskPassword)
	} else if _, has := u.User.Password(); !has {
		out = append(out, AskPassword)
	}
	return out
}

// LoginRequired says whether people log in.
func (c *Config) LoginRequired() bool { return len(c.Asks()) > 0 }

// FixedUsername is the account named in the URL, if any.
func (c *Config) FixedUsername() string {
	if u := c.parsed(); u.User != nil {
		return u.User.Username()
	}
	return ""
}

// AsksServer says whether people type the server's address themselves.
func (c *Config) AsksServer() bool {
	return c.AnyServer || c.Driver() != "sqlite" && c.parsed().Host == ""
}

// LocalOnly says whether the admin may only be opened on the machine it
// runs on: when nobody logs in (anyone who opens it is in), and when people
// type the server (anyone could point it at machines inside the network).
func (c *Config) LocalOnly() bool { return !c.LoginRequired() || c.AsksServer() }

// LocalReason says why the admin is for this machine only, for errors.
func (c *Config) LocalReason() string {
	switch {
	case c.Driver() == "sqlite":
		return "SQLite has no accounts, so nobody logs in: anyone who opens it is in"
	case c.AnyServer:
		return "with no config and no --db, the login page lets anyone type a server and reach machines inside your network: pass --db with the server (postgres://db.internal)"
	case c.AsksServer():
		return "connect names no server, so the login page would let anyone type one and reach machines inside your network: name the server (postgres://db.internal)"
	default:
		return "connect holds an account and its password, so nobody logs in: leave them out (postgres://host/shop) so people log in with their own database accounts"
	}
}

// PicksDatabase says whether people pick a database after logging in: the
// URL names none.
func (c *Config) PicksDatabase() bool {
	return c.Driver() != "sqlite" && strings.Trim(c.parsed().Path, "/") == ""
}

// DatabaseName is the database the URL names ("" when people pick one).
// For SQLite it's the file's name without its extension: shop for shop.db.
func (c *Config) DatabaseName() string {
	if driver, rest, err := SplitDatabaseURL(c.Connect); err == nil && driver == "sqlite" {
		file := filepath.Base(strings.SplitN(strings.TrimPrefix(rest, "//"), "?", 2)[0])
		return strings.TrimSuffix(file, filepath.Ext(file))
	}
	return strings.Trim(c.parsed().Path, "/")
}

// URLFor is the URL to open database for a login: the connect URL with what
// the person typed filled in. database "" keeps the URL's own.
func (c *Config) URLFor(l Login, database string) string {
	if c.Driver() == "sqlite" {
		return c.Connect
	}
	u := *c.parsed()
	if c.AnyServer {
		u = url.URL{Scheme: l.System}
	}
	if u.Host == "" {
		u.Host = l.Server
	}
	user, pass := l.Username, l.Password
	if u.User != nil && u.User.Username() != "" {
		user = u.User.Username()
		if p, has := u.User.Password(); has {
			pass = p
		}
	}
	if user != "" {
		u.User = url.UserPassword(user, pass)
	}
	if database != "" {
		u.Path = "/" + database
	}
	return u.String()
}

// CheckServer refuses a typed server that isn't a plain host or host:port.
func CheckServer(s string) error {
	if s == "" {
		return fmt.Errorf("type the database server's address, e.g. localhost or db.internal:5432")
	}
	if strings.ContainsAny(s, "/@?# ") {
		return fmt.Errorf("%q isn't a server address: just the host, and a port if needed (db.internal:5432)", s)
	}
	return nil
}
