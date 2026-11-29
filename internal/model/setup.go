package model

import (
	"net/url"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/technoprodev/universal-admin/internal/config"
	"github.com/technoprodev/universal-admin/internal/dbschema"
)

// Setup describes the configuration in effect for people to read: every
// table and column, hidden ones too, and which settings the config file set
// (the rest were detected from the database or defaulted).
type Setup struct {
	Database   SetupDatabase `json:"database"`
	Users      int           `json:"users"`
	OnlyListed bool          `json:"only_listed"`
	Tables     []SetupTable  `json:"tables"`
	Views      []*View       `json:"views"`
	YAML       string        `json:"yaml"`
}

type SetupDatabase struct {
	Driver string `json:"driver"`
	Name   string `json:"name"`
}

type SetupTable struct {
	Name        string        `json:"name"`
	Label       string        `json:"label"`
	Hidden      bool          `json:"hidden"`
	HiddenBy    string        `json:"hidden_by"` // "", "config" or "only_listed"
	PrimaryKey  string        `json:"primary_key"`
	Permissions Permissions   `json:"permissions"`
	ListColumns []string      `json:"list_columns"`
	Sort        Sort          `json:"sort"`
	BulkEdit    []string      `json:"bulk_edit"`
	Related     []Related     `json:"related"`
	Columns     []SetupColumn `json:"columns"`
	Config      []string      `json:"config"`
}

type SetupColumn struct {
	Name     string           `json:"name"`
	Label    string           `json:"label"`
	DBType   string           `json:"db_type"`
	Type     string           `json:"type"`
	Widget   string           `json:"widget"`
	Filter   string           `json:"filter"`
	Required bool             `json:"required"`
	Readonly bool             `json:"readonly"`
	Hidden   bool             `json:"hidden"`
	Options  []config.Option  `json:"options,omitempty"`
	Relation *config.Relation `json:"relation,omitempty"`
	Config   []string         `json:"config"`
}

// Explain builds the Setup for a resolved model.
func Explain(cfg *config.Config, s *dbschema.Schema, m *Model) *Setup {
	driver, rest, _ := config.SplitDatabaseURL(cfg.Database)
	out := &Setup{
		Database:   SetupDatabase{Driver: driver, Name: databaseName(driver, rest)},
		Users:      len(cfg.Users),
		OnlyListed: cfg.OnlyListed,
		Tables:     explainSetupOrder(cfg, s, m),
		Views:      m.Views,
	}
	// Users are left out of the copy: their password hashes stay on the server.
	eff := EffectiveConfig(cfg, s, m, redactedDatabase(cfg.Database))
	eff.Users = nil
	if raw, err := yaml.Marshal(eff); err == nil {
		out.YAML = string(raw)
	}
	return out
}

func explainTable(cfg *config.Config, dt *dbschema.Table, t *Table) SetupTable {
	tc, listed := cfg.Tables.Get(dt.Name)
	if tc == nil {
		tc = &config.Table{}
	}
	st := SetupTable{
		Name:       dt.Name,
		PrimaryKey: dt.SinglePrimaryKey(),
		Columns:    []SetupColumn{},
		Config:     []string{},
	}
	set := func(name string, isSet bool) {
		if isSet {
			st.Config = append(st.Config, name)
		}
	}
	set("label", tc.Label != "")
	set("hidden", tc.Hidden)
	set("list_columns", len(tc.ListColumns) > 0)
	set("sort", tc.Sort != "")
	set("permissions", tc.Permissions != nil)
	set("bulk_edit", len(tc.BulkEdit) > 0)
	set("related", tc.Related != nil)

	if t == nil {
		st.Hidden = true
		st.HiddenBy = "config"
		if !listed && cfg.OnlyListed {
			st.HiddenBy = "only_listed"
		}
		st.Label = tc.Label
		if st.Label == "" {
			st.Label = Humanize(dt.Name)
		}
		st.ListColumns, st.BulkEdit, st.Related = []string{}, []string{}, []Related{}
		for _, dc := range dt.Columns {
			st.Columns = append(st.Columns, SetupColumn{
				Name: dc.Name, Label: Humanize(dc.Name), DBType: dc.SQLType, Type: string(dc.Kind),
				Widget: defaultWidget[string(dc.Kind)], Filter: defaultFilter[string(dc.Kind)], Config: []string{},
			})
		}
		return st
	}

	st.Label, st.Permissions, st.ListColumns, st.Sort, st.BulkEdit, st.Related = t.Label, t.Permissions, t.ListColumns, t.Sort, t.BulkEdit, t.Related
	for _, dc := range dt.Columns {
		cc, _ := tc.Columns.Get(dc.Name)
		if cc == nil {
			cc = &config.Column{}
		}
		sc := SetupColumn{Name: dc.Name, DBType: dc.SQLType, Config: []string{}}
		mark := func(name string, isSet bool) {
			if isSet {
				sc.Config = append(sc.Config, name)
			}
		}
		mark("label", cc.Label != "")
		mark("hidden", cc.Hidden)
		mark("type", cc.Type != "")
		mark("widget", cc.Widget != "")
		mark("filter", cc.Filter != "")
		mark("required", cc.Required != nil)
		mark("readonly", cc.Readonly != nil)
		mark("options", len(cc.Options) > 0)
		mark("relation", cc.Relation != nil)

		if c := t.Column(dc.Name); c != nil {
			sc.Label, sc.Type, sc.Widget, sc.Filter = c.Label, c.Type, c.Widget, c.Filter
			sc.Required, sc.Readonly, sc.Options, sc.Relation = c.Required, c.Readonly, c.Options, c.Relation
		} else {
			sc.Hidden = true
			sc.Label = cc.Label
			if sc.Label == "" {
				sc.Label = Humanize(dc.Name)
			}
			sc.Type = string(dc.Kind)
			sc.Widget, sc.Filter = "none", "none"
		}
		st.Columns = append(st.Columns, sc)
	}
	return st
}

// EffectiveConfig writes out the configuration in effect as a config file:
// every table and column with what was detected or set, so it can be
// edited instead of written from nothing. database goes in as given.
func EffectiveConfig(cfg *config.Config, s *dbschema.Schema, m *Model, database string) *config.Config {
	out := &config.Config{
		AppName:    m.AppName,
		Database:   database,
		Listen:     cfg.Listen,
		Users:      cfg.Users,
		OnlyListed: cfg.OnlyListed,
		Views:      cfg.Views,
	}
	if out.AppName == "Universal Admin" && cfg.AppName == "" {
		out.AppName = ""
	}
	yes, no := true, false
	boolPtr := func(b bool) *bool {
		if b {
			return &yes
		}
		return &no
	}

	for _, st := range explainSetupOrder(cfg, s, m) {
		t := m.Table(st.Name)
		tc := &config.Table{Label: st.Label}
		if st.Hidden {
			if st.HiddenBy == "config" {
				tc.Hidden = true
				out.Tables.Set(st.Name, tc)
			}
			continue // only_listed hides it already
		}
		tc.ListColumns = t.ListColumns
		if t.Sort.Column != "" {
			tc.Sort = t.Sort.Column
			if t.Sort.Desc {
				tc.Sort += " desc"
			}
		}
		tc.Permissions = &config.Permissions{Create: boolPtr(t.Permissions.Create), Read: boolPtr(t.Permissions.Read), Update: boolPtr(t.Permissions.Update), Delete: boolPtr(t.Permissions.Delete)}
		if len(t.BulkEdit) > 0 {
			tc.BulkEdit = t.BulkEdit
		}
		if len(t.Related) > 0 {
			for _, r := range t.Related {
				tc.Related = append(tc.Related, config.Related{Table: r.Table, Via: r.Via, Label: r.Label})
			}
		}
		for _, sc := range st.Columns {
			if sc.Hidden {
				tc.Columns.Set(sc.Name, &config.Column{Hidden: true})
				continue
			}
			c := &config.Column{Label: sc.Label, Type: sc.Type, Required: boolPtr(sc.Required), Readonly: boolPtr(sc.Readonly), Relation: sc.Relation}
			if sc.Relation != nil {
				c.Type = "" // a relation says so itself
			}
			if sc.Type == "enum" {
				c.Options = sc.Options
			}
			if cc, ok := cfg.Tables.Get(st.Name); ok && cc != nil {
				if orig, ok := cc.Columns.Get(sc.Name); ok && orig != nil {
					c.Widget, c.Filter = orig.Widget, orig.Filter
				}
			}
			tc.Columns.Set(sc.Name, c)
		}
		out.Tables.Set(st.Name, tc)
	}
	return out
}

// explainSetupOrder explains every table: shown ones in sidebar order, then
// hidden ones in database order.
func explainSetupOrder(cfg *config.Config, s *dbschema.Schema, m *Model) []SetupTable {
	out := []SetupTable{}
	for _, t := range m.Tables {
		out = append(out, explainTable(cfg, s.Table(t.Name), t))
	}
	for _, dt := range s.Tables {
		if m.Table(dt.Name) == nil {
			out = append(out, explainTable(cfg, dt, nil))
		}
	}
	return out
}

// databaseName is what to call the database on screen: its name, or the
// file for SQLite.
func databaseName(driver, rest string) string {
	if driver == "sqlite" {
		return filepath.Base(strings.TrimPrefix(rest, "//"))
	}
	if u, err := url.Parse(driver + ":" + rest); err == nil {
		return strings.TrimPrefix(u.Path, "/")
	}
	return ""
}

// redactedDatabase keeps a database URL's shape but swaps its password for
// an environment variable, so copied YAML never carries a secret.
func redactedDatabase(raw string) string {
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
