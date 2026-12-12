package model

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/technoprodev/universal-admin/internal/config"
	"github.com/technoprodev/universal-admin/internal/dbschema"
)

// Setup describes the configuration in effect for people to read: every
// table and column, hidden ones too, which settings the config file set,
// and which were guessed from names (the rest were detected or defaulted).
type Setup struct {
	Database   SetupDatabase `json:"database"`
	Login      SetupLogin    `json:"login"`
	Query      string        `json:"query"`
	Processes  bool          `json:"processes"` // running queries show on the query page
	OnlyListed bool          `json:"only_listed"`
	ConfigFile string        `json:"config_file"` // the file in use; "" when there is none
	Tables     []SetupTable  `json:"tables"`
	Views      []*View       `json:"views"`
	// ViewSQL is each view's query, written out to read (store.ViewSQL).
	ViewSQL map[string]string `json:"view_sql"`
	YAML    string            `json:"yaml"`
	// Types says how this database's column types are read: which become
	// which kind, and the input and filter each kind gets.
	Types         []SetupType `json:"types"`
	TypesFallback string      `json:"types_fallback"`
}

type SetupType struct {
	Kind   string   `json:"kind"`
	Types  []string `json:"types"`
	Widget string   `json:"widget"`
	Filter string   `json:"filter"`
}

// KindDefaults is the input and filter a kind gets when nothing says otherwise.
func KindDefaults(kind string) (widget, filter string) {
	return defaultWidget[kind], defaultFilter[kind]
}

type SetupLogin struct {
	Mode    string   `json:"mode"` // accounts, fixed or none
	Account string   `json:"account"`
	Asks    []string `json:"asks"` // what the login page asks for
	// Picks says people pick a database after logging in.
	Picks bool `json:"picks"`
}

type SetupDatabase struct {
	Driver  string `json:"driver"`
	Name    string `json:"name"`
	Label   string `json:"label"`
	Version string `json:"version"` // the database's own, "" when it won't say
	Server  string `json:"server"`  // where it is: host and port, or SQLite's file
	Account string `json:"account"` // the account the admin reads it with; "" for SQLite
	// Backup is how a full backup is made here: pg_dump, mysqldump (or
	// mariadb-dump), file (SQLite), or "" when no tool is installed.
	Backup string `json:"backup"`
}

type SetupTable struct {
	Name       string `json:"name"`
	Label      string `json:"label"`
	Comment    string `json:"comment,omitempty"`
	Hidden     bool   `json:"hidden"`
	HiddenBy   string `json:"hidden_by"` // "", "config", "only_listed" or "guess"
	PrimaryKey string `json:"primary_key"`
	// KeyFrom says where the row key comes from: "primary" (the primary
	// key), "unique" (a unique column standing in) or "" (none).
	KeyFrom     string        `json:"key_from"`
	Indexes     []SetupIndex  `json:"indexes"`
	Permissions Permissions   `json:"permissions"`
	ListColumns []string      `json:"list_columns"`
	Sort        Sort          `json:"sort"`
	BulkEdit    []string      `json:"bulk_edit"`
	Import      bool          `json:"import"`
	Empty       bool          `json:"empty"`
	Related     []Related     `json:"related"`
	Columns     []SetupColumn `json:"columns"`
	Config      []string      `json:"config"`
	Guessed     []string      `json:"guessed"`
}

type SetupIndex struct {
	Name    string   `json:"name"`
	Columns []string `json:"columns"`
	Unique  bool     `json:"unique"`
	Primary bool     `json:"primary"`
	Partial bool     `json:"partial"`
}

type SetupColumn struct {
	Name     string           `json:"name"`
	Label    string           `json:"label"`
	DBType   string           `json:"db_type"`
	Comment  string           `json:"comment,omitempty"`
	Type     string           `json:"type"`
	Widget   string           `json:"widget"`
	Filter   string           `json:"filter"`
	Required bool             `json:"required"`
	Readonly bool             `json:"readonly"`
	Hidden   bool             `json:"hidden"`
	Auto     string           `json:"auto,omitempty"`
	Options  []config.Option  `json:"options,omitempty"`
	Relation *config.Relation `json:"relation,omitempty"`
	Config   []string         `json:"config"`
	Guessed  []string         `json:"guessed"`
}

// Explain builds the Setup of one database for a resolved model, as seen
// by account (the logged-in database account, or "" when nobody logs in).
func Explain(cfg *config.Config, database string, s *dbschema.Schema, m *Model, account string) *Setup {
	dc := cfg.DatabaseSettings(database)
	out := &Setup{
		Database:   SetupDatabase{Driver: cfg.Driver(), Name: database, Label: cfg.DatabaseLabel(database)},
		Login:      loginFacts(cfg, account),
		Query:      cfg.QueryMode(),
		Processes:  m.Processes,
		OnlyListed: dc.OnlyListed,
		ConfigFile: cfg.File,
		Tables:     []SetupTable{},
		Views:      m.Views,
	}
	// What the admin would be with no config: a setting is "from the config"
	// only when it changes that, so a file written by init (which spells out
	// every label and guess) doesn't mark everything.
	base, _ := Resolve(nil, s)
	if base == nil {
		base = &Model{HiddenTables: map[string]string{}}
	}
	for _, name := range allTables(s, m) {
		out.Tables = append(out.Tables, explainTable(dc, s.Table(name), m.Table(name), m.HiddenTables[name], base))
	}
	if raw, err := ConfigYAML(cfg, RedactedConnect(cfg.Connect), []Part{{Name: database, Schema: s, Model: m}}); err == nil {
		out.YAML = string(raw)
	}
	return out
}

// allTables is every table: shown ones in sidebar order, then hidden ones
// in database order.
func allTables(s *dbschema.Schema, m *Model) []string {
	var out []string
	for _, t := range m.Tables {
		out = append(out, t.Name)
	}
	for _, t := range s.Tables {
		if m.Table(t.Name) == nil {
			out = append(out, t.Name)
		}
	}
	return out
}

// same tells whether two settings came out the same.
func same(a, b any) bool {
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return string(ja) == string(jb)
}

// columnProvenance says which settings of a column the config changed, and
// which guesses stand (guessed with no config, and still the same).
func columnProvenance(cc *config.Column, c, bc *Column, hidden, baseHidden bool, hiddenByGuess bool) (fromConfig, guessed []string) {
	fromConfig, guessed = []string{}, []string{}
	if cc == nil {
		cc = &config.Column{}
	}
	if cc.Hidden != nil && hidden != baseHidden {
		fromConfig = append(fromConfig, "hidden")
	}
	if hidden {
		if hiddenByGuess || (baseHidden && cc.Hidden != nil) {
			guessed = append(guessed, "hidden")
		}
		return
	}
	if bc == nil {
		bc = &Column{}
	}
	set := func(name string, isSet bool, a, b any) {
		if isSet && !same(a, b) {
			fromConfig = append(fromConfig, name)
		}
	}
	set("label", cc.Label != "", c.Label, bc.Label)
	set("type", cc.Type != "", c.Type, bc.Type)
	set("widget", cc.Widget != "", c.Widget, bc.Widget)
	set("filter", cc.Filter != "", c.Filter, bc.Filter)
	set("required", cc.Required != nil, c.Required, bc.Required)
	set("readonly", cc.Readonly != nil, c.Readonly, bc.Readonly)
	set("options", len(cc.Options) > 0, c.Options, bc.Options)
	set("relation", cc.Relation != nil, c.Relation, bc.Relation)
	set("auto", cc.Auto != "", c.Auto, bc.Auto)
	for _, g := range bc.Guessed {
		var a, b any
		switch g {
		case "relation":
			a, b = c.Relation, bc.Relation
		case "readonly":
			a, b = c.Readonly, bc.Readonly
		case "auto":
			a, b = c.Auto, bc.Auto
		}
		if same(a, b) {
			guessed = append(guessed, g)
		}
	}
	return
}

func explainTable(cfg *config.Database, dt *dbschema.Table, t *Table, hiddenBy string, base *Model) SetupTable {
	tc, _ := cfg.Tables.Get(dt.Name)
	if tc == nil {
		tc = &config.Table{}
	}
	bt := base.Table(dt.Name)
	st := SetupTable{Name: dt.Name, Comment: dt.Comment, PrimaryKey: dt.RowKey(), Columns: []SetupColumn{}, Indexes: []SetupIndex{}, Config: []string{}, Guessed: []string{}}
	switch {
	case st.PrimaryKey == "":
	case st.PrimaryKey == dt.SinglePrimaryKey():
		st.KeyFrom = "primary"
	default:
		st.KeyFrom = "unique"
	}
	for _, ix := range dt.Indexes {
		st.Indexes = append(st.Indexes, SetupIndex{Name: ix.Name, Columns: ix.Columns, Unique: ix.Unique, Primary: ix.Primary, Partial: ix.Partial})
	}
	if tc.Hidden != nil && (t == nil) != (bt == nil) {
		st.Config = append(st.Config, "hidden")
	}

	if t == nil {
		st.Hidden, st.HiddenBy = true, hiddenBy
		if hiddenBy == "guess" || (hiddenBy == "config" && base.HiddenTables[dt.Name] == "guess") {
			st.HiddenBy = "guess"
			st.Guessed = append(st.Guessed, "hidden")
			st.Config = []string{}
		}
		st.Label = tc.Label
		if st.Label == "" {
			st.Label = Humanize(dt.Name)
		}
		st.ListColumns, st.BulkEdit, st.Related = []string{}, []string{}, []Related{}
		for _, dc := range dt.Columns {
			st.Columns = append(st.Columns, SetupColumn{
				Name: dc.Name, Label: Humanize(dc.Name), DBType: dc.SQLType, Comment: dc.Comment, Type: string(dc.Kind),
				Widget: defaultWidget[string(dc.Kind)], Filter: defaultFilter[string(dc.Kind)], Config: []string{}, Guessed: []string{},
			})
		}
		return st
	}

	st.Label, st.Permissions, st.ListColumns, st.Sort, st.BulkEdit, st.Related = t.Label, t.Permissions, t.ListColumns, t.Sort, t.BulkEdit, t.Related
	if bt == nil {
		bt = &Table{}
	}
	set := func(name string, isSet bool, a, b any) {
		if isSet && !same(a, b) {
			st.Config = append(st.Config, name)
		}
	}
	set("label", tc.Label != "", t.Label, bt.Label)
	set("list_columns", len(tc.ListColumns) > 0, t.ListColumns, bt.ListColumns)
	set("sort", tc.Sort != "", t.Sort, bt.Sort)
	set("permissions", tc.Permissions != nil, t.Permissions, bt.Permissions)
	set("bulk_edit", len(tc.BulkEdit) > 0, t.BulkEdit, bt.BulkEdit)
	st.Import, st.Empty = t.Import, t.Empty
	set("import", tc.Import, t.Import, bt.Import)
	set("empty", tc.Empty, t.Empty, bt.Empty)
	set("related", tc.Related != nil, t.Related, bt.Related)
	if contains(bt.Guessed, "list_columns") && same(t.ListColumns, bt.ListColumns) {
		st.Guessed = append(st.Guessed, "list_columns")
	}
	if contains(bt.Guessed, "bulk_edit") && same(t.BulkEdit, bt.BulkEdit) {
		st.Guessed = append(st.Guessed, "bulk_edit")
	}
	for _, dc := range dt.Columns {
		cc, _ := tc.Columns.Get(dc.Name)
		c, bc := t.Column(dc.Name), bt.Column(dc.Name)
		sc := SetupColumn{Name: dc.Name, DBType: dc.SQLType, Comment: dc.Comment}
		_, baseHidden := bt.HiddenColumns[dc.Name]
		sc.Config, sc.Guessed = columnProvenance(cc, c, bc, c == nil, baseHidden, t.HiddenColumns[dc.Name] == "guess")
		if c != nil {
			sc.Label, sc.Type, sc.Widget, sc.Filter = c.Label, c.Type, c.Widget, c.Filter
			sc.Required, sc.Readonly, sc.Auto, sc.Options, sc.Relation = c.Required, c.Readonly, c.Auto, c.Options, c.Relation
		} else {
			sc.Hidden = true
			sc.Label = Humanize(dc.Name)
			if cc != nil && cc.Label != "" {
				sc.Label = cc.Label
			}
			sc.Type = string(dc.Kind)
			sc.Widget, sc.Filter = "none", "none"
		}
		st.Columns = append(st.Columns, sc)
	}
	return st
}

// Part is one database to write into a config file.
type Part struct {
	Name   string
	Schema *dbschema.Schema
	Model  *Model
}

// ConfigYAML writes the configuration in effect as a config file people
// can edit: one line per column with its label and anything set or guessed,
// and what was found in the database as a comment beside it. Loaded back,
// it gives exactly the same admin. connect goes in as given.
func ConfigYAML(cfg *config.Config, connect string, parts []Part) ([]byte, error) {
	root := &yaml.Node{Kind: yaml.MappingNode}
	if cfg.Label != "" {
		add(root, "label", scalar(cfg.Label))
	}
	add(root, "connect", scalar(connect))
	if cfg.Listen != "" {
		add(root, "listen", scalar(cfg.Listen))
	}
	if cfg.BasePath != "" {
		add(root, "base_path", scalar(cfg.BasePath))
	}
	if cfg.AllowSuperuser {
		add(root, "allow_superuser", encode(true, false))
	}
	if cfg.Query != "" {
		add(root, "query", scalar(cfg.Query))
	}
	if cfg.QueryTimeout != "" {
		add(root, "query_timeout", scalar(cfg.QueryTimeout))
	}
	if cfg.Processes {
		add(root, "processes", encode(true, false))
	}
	if cfg.OnlyListed {
		add(root, "only_listed", encode(true, false))
	}
	dbs := &yaml.Node{Kind: yaml.MappingNode}
	for _, p := range parts {
		add(dbs, p.Name, databaseYAML(cfg.DatabaseSettings(p.Name), p.Schema, p.Model))
	}
	add(root, "databases", dbs)

	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(root); err != nil {
		return nil, err
	}
	enc.Close()
	return buf.Bytes(), nil
}

func add(parent *yaml.Node, key string, value *yaml.Node) {
	parent.Content = append(parent.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: key}, value)
}

func scalar(v string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Value: v} }

func encode(v any, flow bool) *yaml.Node {
	n := &yaml.Node{}
	if err := n.Encode(v); err != nil {
		return scalar(fmt.Sprint(v))
	}
	if flow {
		n.Style = yaml.FlowStyle
	}
	return n
}

// databaseYAML is one database's block: its tables, a line per column, and
// its views.
func databaseYAML(cfg *config.Database, s *dbschema.Schema, m *Model) *yaml.Node {
	root := &yaml.Node{Kind: yaml.MappingNode}
	if cfg.Label != "" {
		add(root, "label", scalar(cfg.Label))
	}
	if cfg.OnlyListed {
		add(root, "only_listed", encode(true, false))
	}

	tables := &yaml.Node{Kind: yaml.MappingNode}
	for _, name := range allTables(s, m) {
		dt, t := s.Table(name), m.Table(name)
		tc, _ := cfg.Tables.Get(name)
		if tc == nil {
			tc = &config.Table{}
		}
		if t == nil {
			switch m.HiddenTables[name] {
			case "only_listed":
				continue // only_listed hides it already
			case "guess":
				v := encode(map[string]bool{"hidden": true}, true)
				v.LineComment = frameworkTable(s, name) + " bookkeeping, hidden by guess"
				add(tables, name, v)
			default:
				add(tables, name, encode(map[string]bool{"hidden": true}, true))
			}
			continue
		}

		tn := &yaml.Node{Kind: yaml.MappingNode}
		add(tn, "label", scalar(t.Label))
		if len(tc.ListColumns) > 0 || contains(t.Guessed, "list_columns") {
			v := encode(t.ListColumns, true)
			if len(tc.ListColumns) == 0 {
				v.LineComment = fmt.Sprintf("picked from %d columns; the record page shows them all", len(t.Columns))
			}
			add(tn, "list_columns", v)
		}
		if tc.Sort != "" {
			add(tn, "sort", scalar(tc.Sort))
		}
		if tc.Permissions != nil {
			add(tn, "permissions", encode(tc.Permissions, true))
		}
		if len(tc.BulkEdit) > 0 {
			add(tn, "bulk_edit", encode(tc.BulkEdit, true))
		}
		if tc.Import {
			add(tn, "import", encode(true, false))
		}
		if tc.Empty {
			add(tn, "empty", encode(true, false))
		}
		if tc.Related != nil {
			rel := &yaml.Node{Kind: yaml.SequenceNode}
			for _, r := range tc.Related {
				rel.Content = append(rel.Content, encode(r, true))
			}
			add(tn, "related", rel)
		}

		cols := &yaml.Node{Kind: yaml.MappingNode}
		for _, dc := range dt.Columns {
			cc, _ := tc.Columns.Get(dc.Name)
			if cc == nil {
				cc = &config.Column{}
			}
			c := t.Column(dc.Name)
			v := &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle}
			if c == nil { // hidden
				if cc.Label != "" {
					add(v, "label", scalar(cc.Label))
				}
				add(v, "hidden", encode(true, false))
				v.LineComment = string(dc.Kind)
				if t.HiddenColumns[dc.Name] == "guess" {
					v.LineComment += ", looks like a secret, hidden by guess"
				}
				add(cols, dc.Name, v)
				continue
			}
			add(v, "label", scalar(c.Label))
			if cc.Type != "" {
				add(v, "type", scalar(cc.Type))
			}
			if cc.Widget != "" {
				add(v, "widget", scalar(cc.Widget))
			}
			if cc.Filter != "" {
				add(v, "filter", scalar(cc.Filter))
			}
			if cc.Required != nil {
				add(v, "required", encode(*cc.Required, false))
			}
			if cc.Readonly != nil {
				add(v, "readonly", encode(*cc.Readonly, false))
			}
			if cc.Auto != "" {
				add(v, "auto", scalar(cc.Auto))
			}
			if len(cc.Options) > 0 {
				add(v, "options", encode(cc.Options, true))
			}
			if cc.Relation != nil {
				add(v, "relation", encode(cc.Relation, true))
			} else if contains(c.Guessed, "relation") {
				add(v, "relation", encode(map[string]string{"table": c.Relation.Table}, true))
			}
			v.LineComment = columnFacts(dt, dc, c)
			add(cols, dc.Name, v)
		}
		add(tn, "columns", cols)
		if len(t.Related) > 0 && tc.Related == nil {
			// Tabs follow the links, so they stay automatic: listed for reading.
			var tabs []string
			for _, r := range t.Related {
				tabs = append(tabs, r.Label)
			}
			tn.Content[len(tn.Content)-2].HeadComment = "Tabs on a record, from links in other tables: " + strings.Join(tabs, ", ") + ".\nTo choose them yourself, add related: [{table: ..., via: ...}]."
		}
		add(tables, name, tn)
	}
	add(root, "tables", tables)

	if cfg.Views.Len() > 0 {
		add(root, "views", encode(cfg.Views, false))
	}
	return root
}

// columnFacts is the comment beside a column: what the database says about
// it and what was guessed, in a few words.
func columnFacts(dt *dbschema.Table, dc *dbschema.Column, c *Column) string {
	facts := []string{string(dc.Kind)}
	switch {
	case c.Relation != nil && contains(c.Guessed, "relation"):
		facts = append(facts, "link guessed from the name, shows "+c.Relation.Display)
	case c.Relation != nil:
		facts = append(facts, "link to "+c.Relation.Table+", shows "+c.Relation.Display)
	case polymorphic(dt, dc.Name):
		facts = append(facts, "points at different tables (with its _type), shown as is")
	}
	switch c.Auto {
	case "created":
		facts = append(facts, "filled in on create")
	case "updated":
		facts = append(facts, "filled in on every save")
	}
	if contains(c.Guessed, "readonly") {
		facts = append(facts, "a counter, read-only")
	} else if c.Readonly && c.Auto == "" {
		facts = append(facts, "read-only")
	}
	if c.Required {
		facts = append(facts, "required")
	}
	if len(dc.EnumValues) > 0 {
		facts = append(facts, "choices: "+strings.Join(dc.EnumValues, ", "))
	} else if len(dc.CheckValues) > 0 {
		facts = append(facts, "choices from its CHECK: "+strings.Join(dc.CheckValues, ", "))
	} else if c.Type != "enum" && c.Relation == nil && statusLike(dc.Name) && (dc.Kind == dbschema.KindInt || dc.Kind == dbschema.KindString) {
		// The names of the states live in the app's code, not the database.
		facts = append(facts, "if it's a fixed list, add type: enum and options")
	}
	return strings.Join(facts, ", ")
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func loginFacts(cfg *config.Config, account string) SetupLogin {
	asks := cfg.Asks()
	if asks == nil {
		asks = []string{}
	}
	out := SetupLogin{Asks: asks, Picks: cfg.PicksDatabase()}
	switch {
	case cfg.Driver() == "sqlite":
		out.Mode = "none"
	case cfg.LoginRequired():
		out.Mode, out.Account = "accounts", account
	default:
		out.Mode, out.Account = "fixed", cfg.FixedUsername()
	}
	return out
}

// RedactedConnect keeps a connect URL's shape but swaps its password for
// an environment variable, so copied YAML never carries a secret.
func RedactedConnect(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.User == nil {
		return raw
	}
	if _, has := u.User.Password(); !has {
		return raw
	}
	u.User = url.UserPassword(u.User.Username(), "PASSWORD")
	return strings.Replace(u.String(), ":PASSWORD@", ":${DB_PASSWORD}@", 1)
}
