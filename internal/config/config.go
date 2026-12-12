// Package config reads the YAML config file. Everything in it is optional
// except the database: whatever is left out is filled in from the database's
// own structure (see package model).
package config

import (
	_ "embed"
	"errors"
	"fmt"
	"net"
	"os"
	"regexp"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/technoprodev/universal-admin/internal/dbschema"
)

type Config struct {
	// File is the config file this was read from; "" when there is none
	// (only --db). The Setup page names it.
	File string `yaml:"-"`
	// Label is the app's name, in the sidebar and the browser tab.
	Label string `yaml:"label,omitempty"`
	// Connect is where the database is. Whatever it leaves out, the login
	// page asks for (see Asks): postgres://ana:pw@host/shop opens straight
	// in, postgres://host/shop asks for an account, postgres://host also
	// lets people pick a database, postgres:// asks for the server too.
	Connect string `yaml:"connect"`
	// Servers lists the servers people pick from at login, by name, instead
	// of one connect: each address names a server and its type, without an
	// account (people log in with their own) or a database (they pick one).
	// Only these servers can be reached, so the admin may be opened to the
	// network.
	Servers Ordered[string] `yaml:"servers,omitempty"`
	// AnyServer is set when the program starts with no config and no --db:
	// the login page asks for the database type and the server too, as in
	// Adminer. A config file always names a connect.
	AnyServer bool `yaml:"-"`
	// Listen is the address to serve on. Defaults to :8080 with logins and
	// 127.0.0.1:8080 for this machine only.
	Listen string `yaml:"listen,omitempty"`
	// BasePath is the path the admin is reached at, when a proxy serves it
	// under one (/admin/) and strips it before passing requests on.
	BasePath string `yaml:"base_path,omitempty"`
	// Dev is the mode for a developer on their own machine: everything the
	// guesses hide is shown (marked), every change is allowed (write
	// queries, structure, import, emptying), superusers may log in, and
	// only this machine can reach it. What the config hides stays hidden.
	Dev bool `yaml:"dev,omitempty"`
	// AllowSuperuser lets superuser accounts (postgres, root) log in.
	// Off, they are refused: a login page is no place for them.
	AllowSuperuser bool `yaml:"allow_superuser,omitempty"`
	// Query is the query page: "read" (the default), "write" or "off".
	Query string `yaml:"query,omitempty"`
	// QueryTimeout stops a query that runs longer, e.g. "30s" (the default).
	QueryTimeout string `yaml:"query_timeout,omitempty"`
	// Processes shows the database's running queries on the query page,
	// with a way to stop one; the database's own rights decide which.
	Processes bool `yaml:"processes,omitempty"`
	// OnlyListed limits the database picker to the databases named under
	// Databases.
	OnlyListed bool `yaml:"only_listed,omitempty"`
	// Databases holds the settings of each database, by its name, even when
	// there is only one. A database not named here opens with no settings.
	Databases Ordered[*Database] `yaml:"databases,omitempty"`
}

// Database is everything about one database.
type Database struct {
	Label string `yaml:"label,omitempty"` // its name in the database picker
	// ShowAll is dev mode for this database (set by the program, not the
	// file): what the guesses hide is shown, and import and emptying are
	// on for every table.
	ShowAll bool `yaml:"-"`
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
	// Import lets people add rows from a CSV file, checked before saving.
	Import bool `yaml:"import,omitempty"`
	// Empty lets people delete every row at once, after typing the table's
	// name.
	Empty bool `yaml:"empty,omitempty"`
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
// their customer's name and outlet's city: one row per row of Table.
// Columns are Table's own, or "table.column" paths reached through links.
type View struct {
	Label string `yaml:"label,omitempty"`
	Table string `yaml:"table"`
	// GroupBy makes one row per value of a column (outlets.city) instead of
	// one per row of Table; Columns are then totals: count, sum(total),
	// avg(total), min(total), max(total).
	GroupBy string   `yaml:"group_by,omitempty"`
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

	if errs := unknownKeys(text); len(errs) > 0 {
		return nil, fmt.Errorf("config: %w", errors.Join(errs...))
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
	if c.AnyServer {
		// Nothing to check: the login page asks for everything.
	} else if len(c.Servers.Keys) > 0 {
		if c.Connect != "" {
			errs = append(errs, errors.New("connect and servers: use one; connect is one server, servers lets people pick"))
		}
		for _, name := range c.Servers.Keys {
			if err := checkServerEntry(c.Servers.Values[name]); err != nil {
				errs = append(errs, fmt.Errorf("servers.%s: %w", name, err))
			}
		}
	} else if c.Connect == "" {
		errs = append(errs, errors.New("connect is required, e.g. connect: sqlite:./app.db or connect: postgres://localhost/shop (or servers, to let people pick one)"))
	} else if err := c.checkConnect(); err != nil {
		errs = append(errs, err)
	}
	if c.BasePath != "" && (!strings.HasPrefix(c.BasePath, "/") || !strings.HasSuffix(c.BasePath, "/")) {
		errs = append(errs, fmt.Errorf("base_path: %q should start and end with /, e.g. /admin/", c.BasePath))
	}
	if (c.AnyServer || c.PicksServer() || c.Connect != "" && c.checkConnect() == nil) && c.LocalOnly() && c.Listen != "" && !isLoopback(c.Listen) {
		errs = append(errs, fmt.Errorf("listen: %s is reachable from other machines, but %s", c.Listen, c.LocalReason()))
	}
	if c.Query != "" && !contains(QueryModes, c.Query) {
		errs = append(errs, fmt.Errorf("query: unknown %q (one of %s)", c.Query, strings.Join(QueryModes, ", ")))
	}
	if c.QueryTimeout != "" {
		if d, err := time.ParseDuration(c.QueryTimeout); err != nil || d <= 0 {
			errs = append(errs, fmt.Errorf("query_timeout: %q should be a duration such as 30s or 2m", c.QueryTimeout))
		}
	}
	if c.Connect != "" && c.checkConnect() == nil && !c.PicksDatabase() {
		named := c.DatabaseName()
		if c.OnlyListed {
			errs = append(errs, fmt.Errorf("only_listed: at the top it limits the database picker, but connect names one database; to show only some tables, put it under databases.%s", named))
		}
		for _, name := range c.Databases.Keys {
			if name != named {
				errs = append(errs, fmt.Errorf("databases.%s: connect names %s, so %s is never opened", name, named, name))
			}
		}
	}
	for _, name := range c.Databases.Keys {
		errs = append(errs, c.Databases.Values[name].validate("databases."+name)...)
	}
	return errors.Join(errs...)
}

func (d *Database) validate(where string) []error {
	if d == nil {
		return nil
	}
	var errs []error
	for _, name := range d.Tables.Keys {
		t := d.Tables.Values[name]
		if t == nil {
			continue
		}
		at := where + ".tables." + name
		for _, col := range t.Columns.Keys {
			cc := t.Columns.Values[col]
			if cc == nil {
				continue
			}
			cw := at + ".columns." + col
			if cc.Type != "" && !validKind(cc.Type) {
				errs = append(errs, fmt.Errorf("%s: unknown type %q", cw, cc.Type))
			}
			if cc.Widget != "" && !contains(Widgets, cc.Widget) {
				errs = append(errs, fmt.Errorf("%s: unknown widget %q (one of %s)", cw, cc.Widget, strings.Join(Widgets, ", ")))
			}
			if cc.Filter != "" && !contains(Filters, cc.Filter) {
				errs = append(errs, fmt.Errorf("%s: unknown filter %q (one of %s)", cw, cc.Filter, strings.Join(Filters, ", ")))
			}
			if cc.Auto != "" && !contains(Autos, cc.Auto) {
				errs = append(errs, fmt.Errorf("%s: unknown auto %q (one of %s)", cw, cc.Auto, strings.Join(Autos, ", ")))
			}
			if cc.Relation != nil && cc.Relation.Table == "" {
				errs = append(errs, fmt.Errorf("%s: relation needs a table", cw))
			}
		}
		if t.Sort != "" {
			if _, _, err := ParseSort(t.Sort); err != nil {
				errs = append(errs, fmt.Errorf("%s.sort: %w", at, err))
			}
		}
	}
	for _, name := range d.Views.Keys {
		v := d.Views.Values[name]
		if v == nil || v.Table == "" || len(v.Columns) == 0 {
			errs = append(errs, fmt.Errorf("%s.views.%s: table and columns are required", where, name))
		}
	}
	return errs
}

// ListenAddr is the address to serve on, after defaults.
func (c *Config) ListenAddr() string {
	if c.Listen != "" {
		return c.Listen
	}
	if c.LocalOnly() {
		return "127.0.0.1:8080"
	}
	return ":8080"
}

// AppLabel is the app's name, after the default.
func (c *Config) AppLabel() string {
	if c.Label != "" {
		return c.Label
	}
	return "Universal Admin"
}

// DatabaseSettings is the config of one database; empty when it has none.
func (c *Config) DatabaseSettings(name string) *Database {
	if d, ok := c.Databases.Get(name); ok && d != nil {
		return d
	}
	return &Database{}
}

// DatabaseLabel is a database's name on screen.
func (c *Config) DatabaseLabel(name string) string {
	if d := c.DatabaseSettings(name); d.Label != "" {
		return d.Label
	}
	return name
}

// QueryModes are the settings of the query page.
var QueryModes = []string{"read", "write", "off"}

// QueryMode is the query page's setting, after the default.
func (c *Config) QueryMode() string {
	if c.Dev {
		return "write"
	}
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

// Drivers are the database URL schemes Universal Admin understands.
var Drivers = []string{"sqlite", "mysql", "postgres", "sqlserver"}

// SplitDatabaseURL returns the driver and the rest, e.g. "sqlite:./app.db"
// gives ("sqlite", "./app.db"). "postgresql" is accepted as "postgres", "mssql" as "sqlserver".
func SplitDatabaseURL(u string) (driver, rest string, err error) {
	scheme, rest, ok := strings.Cut(u, ":")
	if !ok {
		return "", "", fmt.Errorf("connect: %q needs a driver prefix, e.g. sqlite:./app.db or postgres://ana:secret@localhost/shop", redact(u))
	}
	scheme = strings.ToLower(scheme)
	switch scheme {
	case "postgresql":
		scheme = "postgres"
	case "mssql":
		scheme = "sqlserver"
	}
	if !contains(Drivers, scheme) {
		return "", "", fmt.Errorf("connect: unknown driver %q (one of %s)", scheme, strings.Join(Drivers, ", "))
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
