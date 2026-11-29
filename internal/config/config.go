// Package config reads the YAML config file. Everything in it is optional
// except the database: whatever is left out is filled in from the database's
// own structure (see package model).
package config

import (
	_ "embed"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/technoprodev/universal-admin/internal/dbschema"
)

type Config struct {
	AppName string `yaml:"app_name,omitempty"`
	// Database is where the database is. With an account in it
	// (postgres://ana:pw@host/shop) the admin runs as that account, for
	// this machine only; without one (postgres://host/shop) people log in
	// with their own database accounts, as in Adminer. SQLite has no
	// accounts, so it is always this machine only.
	Database string `yaml:"database"`
	// Listen is the address to serve on. Defaults to :8080 with logins and
	// 127.0.0.1:8080 without.
	Listen string `yaml:"listen,omitempty"`
	// BasePath is the path the admin is reached at, when a proxy serves it
	// under one (/admin/) and strips it before passing requests on.
	BasePath string `yaml:"base_path,omitempty"`
	// AllowSuperuser lets superuser accounts (postgres, root) log in.
	// Off, they are refused: a login page is no place for them.
	AllowSuperuser bool `yaml:"allow_superuser,omitempty"`
	// Query is the query page: "read" (the default), "write" or "off".
	Query string `yaml:"query,omitempty"`
	// QueryTimeout stops a query that runs longer, e.g. "30s" (the default).
	QueryTimeout string `yaml:"query_timeout,omitempty"`
	// OnlyListed hides every table not named under Tables.
	OnlyListed bool            `yaml:"only_listed,omitempty"`
	Tables     Ordered[*Table] `yaml:"tables,omitempty"`
	Views      Ordered[*View]  `yaml:"views,omitempty"`
}

type Table struct {
	Label string `yaml:"label,omitempty"`
	// Hidden leaves the table out. Unset, framework tables such as
	// schema_migrations are hidden by guess; false shows them anyway.
	Hidden      *bool            `yaml:"hidden,omitempty"`
	Columns     Ordered[*Column] `yaml:"columns,omitempty"`
	ListColumns []string         `yaml:"list_columns,omitempty"`
	Sort        string           `yaml:"sort,omitempty"` // "column" or "column desc"
	Permissions *Permissions     `yaml:"permissions,omitempty"`
	BulkEdit    []string         `yaml:"bulk_edit,omitempty"`
	// Related lists child tables shown on a record's page. When unset, every
	// table with a foreign key to this one is shown.
	Related []Related `yaml:"related,omitempty"`
}

type Column struct {
	Label string `yaml:"label,omitempty"`
	// Hidden leaves the column out. Unset, columns that look like secrets
	// (password_digest, reset_password_token) are hidden by guess.
	Hidden   *bool     `yaml:"hidden,omitempty"`
	Readonly *bool     `yaml:"readonly,omitempty"`
	Required *bool     `yaml:"required,omitempty"`
	Type     string    `yaml:"type,omitempty"`   // data kind, overrides the database's
	Widget   string    `yaml:"widget,omitempty"` // how the form shows it
	Filter   string    `yaml:"filter,omitempty"` // how the list filters it
	Options  []Option  `yaml:"options,omitempty"`
	Relation *Relation `yaml:"relation,omitempty"`
	// Auto fills the column on save: "created" on insert, "updated" on every
	// write, "none" never. Unset, created_at and updated_at are guessed.
	Auto string `yaml:"auto,omitempty"`
}

// Relation points a column at a row in another table. Key defaults to that
// table's primary key, Display to its most name-like column.
// It is also sent to the web app as part of the model, hence the json names.
type Relation struct {
	Table   string `yaml:"table" json:"table"`
	Key     string `yaml:"key,omitempty" json:"key"`
	Display string `yaml:"display,omitempty" json:"display"`
}

type Related struct {
	Table string `yaml:"table"`
	Via   string `yaml:"via"` // the column in Table that points back here
	Label string `yaml:"label,omitempty"`
}

type Permissions struct {
	Create *bool `yaml:"create,omitempty"`
	Read   *bool `yaml:"read,omitempty"`
	Update *bool `yaml:"update,omitempty"`
	Delete *bool `yaml:"delete,omitempty"`
}

// View is a page that joins several tables into one list, e.g. orders with
// their customer's name and outlet's city. Columns are "table.column" paths,
// reached through relations from Base.
type View struct {
	Label   string   `yaml:"label,omitempty"`
	Base    string   `yaml:"base"`
	Columns []string `yaml:"columns"`
}

// Option is one choice of an enum column. In YAML it is either a bare value
// (`- active`) or `{value: 1, label: Admin}`.
type Option struct {
	Value any    `yaml:"value" json:"value"`
	Label string `yaml:"label,omitempty" json:"label"`
}

func (o *Option) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		if err := n.Decode(&o.Value); err != nil {
			return err
		}
		o.Label = n.Value
		return nil
	}
	type plain Option
	var p plain
	if err := n.Decode(&p); err != nil {
		return err
	}
	if p.Value == nil {
		return fmt.Errorf("line %d: option needs a value", n.Line)
	}
	if p.Label == "" {
		p.Label = fmt.Sprint(p.Value)
	}
	*o = Option(p)
	return nil
}

// envRef matches ${NAME}. Bare $NAME is left alone on purpose: password hashes
// look like $2a$10$... and must survive untouched.
var envRef = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// Load reads a config file, replacing ${NAME} with environment variables.
func Load(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(raw)
}

func Parse(raw []byte) (*Config, error) {
	var missing []string
	text := envRef.ReplaceAllStringFunc(string(raw), func(m string) string {
		name := envRef.FindStringSubmatch(m)[1]
		v, ok := os.LookupEnv(name)
		if !ok {
			missing = append(missing, name)
		}
		return v
	})
	if len(missing) > 0 {
		return nil, fmt.Errorf("environment variables not set: %s", strings.Join(missing, ", "))
	}

	var c Config
	dec := yaml.NewDecoder(strings.NewReader(text))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return &c, nil
}

// Validate checks what can be checked without the database. Names of tables
// and columns are checked later, against the real schema.
func (c *Config) Validate() error {
	var errs []error
	if c.Database == "" {
		errs = append(errs, errors.New("database is required, e.g. database: sqlite:./app.db"))
	} else if _, _, err := SplitDatabaseURL(c.Database); err != nil {
		errs = append(errs, err)
	}
	if c.BasePath != "" && (!strings.HasPrefix(c.BasePath, "/") || !strings.HasSuffix(c.BasePath, "/")) {
		errs = append(errs, fmt.Errorf("base_path: %q should start and end with /, e.g. /admin/", c.BasePath))
	}
	if c.Database != "" && !c.LoginRequired() && c.Listen != "" && !isLoopback(c.Listen) {
		errs = append(errs, fmt.Errorf("listen: %s is reachable from other machines, but nobody logs in: leave the account out of the database URL (postgres://host/db) so people log in with their own database accounts", c.Listen))
	}
	if c.Query != "" && !contains(QueryModes, c.Query) {
		errs = append(errs, fmt.Errorf("query: unknown %q (one of %s)", c.Query, strings.Join(QueryModes, ", ")))
	}
	if c.QueryTimeout != "" {
		if d, err := time.ParseDuration(c.QueryTimeout); err != nil || d <= 0 {
			errs = append(errs, fmt.Errorf("query_timeout: %q should be a duration such as 30s or 2m", c.QueryTimeout))
		}
	}
	for _, name := range c.Tables.Keys {
		t := c.Tables.Values[name]
		if t == nil {
			continue
		}
		for _, col := range t.Columns.Keys {
			cc := t.Columns.Values[col]
			if cc == nil {
				continue
			}
			if cc.Type != "" && !validKind(cc.Type) {
				errs = append(errs, fmt.Errorf("tables.%s.columns.%s: unknown type %q", name, col, cc.Type))
			}
			if cc.Widget != "" && !contains(Widgets, cc.Widget) {
				errs = append(errs, fmt.Errorf("tables.%s.columns.%s: unknown widget %q (one of %s)", name, col, cc.Widget, strings.Join(Widgets, ", ")))
			}
			if cc.Filter != "" && !contains(Filters, cc.Filter) {
				errs = append(errs, fmt.Errorf("tables.%s.columns.%s: unknown filter %q (one of %s)", name, col, cc.Filter, strings.Join(Filters, ", ")))
			}
			if cc.Auto != "" && !contains(Autos, cc.Auto) {
				errs = append(errs, fmt.Errorf("tables.%s.columns.%s: unknown auto %q (one of %s)", name, col, cc.Auto, strings.Join(Autos, ", ")))
			}
			if cc.Relation != nil && cc.Relation.Table == "" {
				errs = append(errs, fmt.Errorf("tables.%s.columns.%s: relation needs a table", name, col))
			}
		}
		if t.Sort != "" {
			if _, _, err := ParseSort(t.Sort); err != nil {
				errs = append(errs, fmt.Errorf("tables.%s.sort: %w", name, err))
			}
		}
	}
	for _, name := range c.Views.Keys {
		v := c.Views.Values[name]
		if v == nil || v.Base == "" || len(v.Columns) == 0 {
			errs = append(errs, fmt.Errorf("views.%s: base and columns are required", name))
		}
	}
	return errors.Join(errs...)
}

// ListenAddr is the address to serve on, after defaults.
func (c *Config) ListenAddr() string {
	if c.Listen != "" {
		return c.Listen
	}
	if !c.LoginRequired() {
		return "127.0.0.1:8080"
	}
	return ":8080"
}

// LoginRequired says whether people log in with database accounts: when the
// database URL names no account, and the database has accounts at all.
func (c *Config) LoginRequired() bool {
	driver, _, err := SplitDatabaseURL(c.Database)
	if err != nil || driver == "sqlite" {
		return false
	}
	u, err := url.Parse(c.Database)
	return err == nil && (u.User == nil || u.User.Username() == "")
}

// QueryModes are the settings of the query page.
var QueryModes = []string{"read", "write", "off"}

// QueryMode is the query page's setting, after the default.
func (c *Config) QueryMode() string {
	if c.Query == "" {
		return "read"
	}
	return c.Query
}

// QueryLimit is how long a query may run.
func (c *Config) QueryLimit() time.Duration {
	if d, err := time.ParseDuration(c.QueryTimeout); err == nil && d > 0 {
		return d
	}
	return 30 * time.Second
}

// DatabaseAs is the database URL with an account put in, for a login.
func (c *Config) DatabaseAs(username, password string) string {
	u, err := url.Parse(c.Database)
	if err != nil {
		return c.Database
	}
	u.User = url.UserPassword(username, password)
	return u.String()
}

// Drivers are the database URL schemes Universal Admin understands.
var Drivers = []string{"sqlite", "mysql", "postgres"}

// SplitDatabaseURL returns the driver and the rest, e.g. "sqlite:./app.db"
// gives ("sqlite", "./app.db"). "postgresql" is accepted as "postgres".
func SplitDatabaseURL(u string) (driver, rest string, err error) {
	scheme, rest, ok := strings.Cut(u, ":")
	if !ok {
		return "", "", fmt.Errorf("database: %q needs a driver prefix, e.g. sqlite:./app.db or postgres://user:pass@host/db", redact(u))
	}
	scheme = strings.ToLower(scheme)
	if scheme == "postgresql" {
		scheme = "postgres"
	}
	if !contains(Drivers, scheme) {
		return "", "", fmt.Errorf("database: unknown driver %q (one of %s)", scheme, strings.Join(Drivers, ", "))
	}
	return scheme, rest, nil
}

// ParseSort reads "column" or "column asc|desc".
func ParseSort(s string) (column string, desc bool, err error) {
	f := strings.Fields(s)
	switch {
	case len(f) == 1:
		return f[0], false, nil
	case len(f) == 2 && strings.EqualFold(f[1], "asc"):
		return f[0], false, nil
	case len(f) == 2 && strings.EqualFold(f[1], "desc"):
		return f[0], true, nil
	}
	return "", false, fmt.Errorf("%q should be \"column\" or \"column desc\"", s)
}

// Widgets are the form inputs a column can use.
var Widgets = []string{"text", "textarea", "number", "toggle", "date", "datetime", "time", "select", "relation", "json", "none"}

// Autos are the ways a column can fill itself on save.
var Autos = []string{"created", "updated", "none"}

// Filters are the ways a list can filter a column.
var Filters = []string{"contains", "range", "in", "equals", "none"}

// Types are the values a column's type can take: every data kind, plus relation.
var Types = append(kindNames(), "relation")

func kindNames() []string {
	out := make([]string, len(dbschema.Kinds))
	for i, k := range dbschema.Kinds {
		out[i] = string(k)
	}
	return out
}

func validKind(s string) bool { return contains(Types, s) }

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func isLoopback(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// redact hides a password in a database URL before it goes into an error.
func redact(u string) string {
	at := strings.LastIndex(u, "@")
	scheme := strings.Index(u, "://")
	if at < 0 || scheme < 0 || at < scheme {
		return u
	}
	creds := u[scheme+3 : at]
	if user, _, ok := strings.Cut(creds, ":"); ok {
		return u[:scheme+3] + user + ":***" + u[at:]
	}
	return u
}

// JSONSchema describes the config file for editors and AI tools.
//
//go:embed schema.json
var JSONSchema []byte
