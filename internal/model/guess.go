package model

import (
	"regexp"
	"sort"
	"strings"

	"github.com/technoprodev/universal-admin/internal/dbschema"
)

// Guesses: what the database doesn't say but its names give away. Each is
// only a default; any setting in the config wins. Measured on a real Rails
// app (176 tables): without them, every New form asked for created_at.

// frameworkTables are bookkeeping tables of common frameworks and migration
// tools: nobody edits them by hand.
var frameworkTables = map[string]string{
	"schema_migrations": "Rails", "ar_internal_metadata": "Rails",
	"migrations": "Laravel", "failed_jobs": "Laravel", "password_resets": "Laravel", "password_reset_tokens": "Laravel",
	"personal_access_tokens": "Laravel", "job_batches": "Laravel", "cache_locks": "Laravel",
	"django_migrations": "Django", "django_session": "Django", "django_content_type": "Django", "django_admin_log": "Django",
	"_prisma_migrations": "Prisma", "knex_migrations": "Knex", "knex_migrations_lock": "Knex",
	"goose_db_version": "goose", "flyway_schema_history": "Flyway", "doctrine_migration_versions": "Doctrine",
	"__efmigrationshistory": "Entity Framework", "sequelizemeta": "Sequelize", "typeorm_metadata": "TypeORM",
}

// frameworkCompanions are bookkeeping tables a framework makes under
// ordinary names: Laravel 11's cache, jobs and sessions. They count as the
// framework's only with its column shape (a job board's jobs table is
// data) and beside one of its unmistakable tables.
var frameworkCompanions = map[string]struct {
	framework string
	columns   []string
}{
	"cache":    {"Laravel", []string{"key", "value", "expiration"}},
	"jobs":     {"Laravel", []string{"queue", "payload", "attempts", "available_at"}},
	"sessions": {"Laravel", []string{"payload", "last_activity"}},
}

// frameworkSigns are the tables that settle which framework made a database.
var frameworkSigns = map[string][]string{"Laravel": {"failed_jobs", "cache_locks", "job_batches", "password_reset_tokens"}}

// frameworkTable names the framework a table of s belongs to, or "".
func frameworkTable(s *dbschema.Schema, name string) string {
	lower := strings.ToLower(name)
	if f := frameworkTables[lower]; f != "" {
		return f
	}
	c, ok := frameworkCompanions[lower]
	t := s.Table(name)
	if !ok || t == nil {
		return ""
	}
	for _, col := range c.columns {
		if t.Column(col) == nil {
			return ""
		}
	}
	for _, sign := range frameworkSigns[c.framework] {
		if s.Table(sign) != nil {
			return c.framework
		}
	}
	return ""
}

var secretName = regexp.MustCompile(`(?i)^(password|passwd|pass_hash|secret|api_key|token|otp_secret|salt)$|(password|_digest|_token|_secret|_hash|_salt)$|^encrypted_`)

// secretColumn is a text column that holds a password hash, a token or a
// key: never worth showing, and dangerous to edit. (A flag such as
// is_temp_password is a bool, so it stays.)
func secretColumn(name string, kind dbschema.Kind) bool {
	return (kind == dbschema.KindString || kind == dbschema.KindText || kind == dbschema.KindBinary) && secretName.MatchString(name)
}

// counterColumn is a cached count kept by the app (Rails counter_cache):
// readable, but editing it by hand only makes it wrong.
func counterColumn(name string, kind dbschema.Kind) bool {
	return kind == dbschema.KindInt && strings.HasSuffix(name, "_count")
}

// autoColumn says how a timestamp column fills itself: "created" or
// "updated", or "" for none.
func autoColumn(name string, kind dbschema.Kind) string {
	if kind != dbschema.KindDateTime && kind != dbschema.KindDate {
		return ""
	}
	switch strings.ToLower(name) {
	case "created_at", "inserted_at", "date_created", "createdat":
		return "created"
	case "updated_at", "modified_at", "date_modified", "updatedat":
		return "updated"
	}
	return ""
}

// polymorphicType is the *_type column beside a polymorphic *_id, or "".
func polymorphicType(dt *dbschema.Table, column string) string {
	if prefix, ok := strings.CutSuffix(column, "_id"); ok && prefix != "" && dt.Column(prefix+"_type") != nil {
		return prefix + "_type"
	}
	return ""
}

// polymorphic is a *_id with a *_type beside it (Rails polymorphic): it
// points at rows of different tables, so it can't be one link.
func polymorphic(dt *dbschema.Table, column string) bool {
	if prefix, ok := strings.CutSuffix(column, "_id"); ok {
		return dt.Column(prefix+"_type") != nil
	}
	if prefix, ok := strings.CutSuffix(column, "_type"); ok {
		return dt.Column(prefix+"_id") != nil
	}
	return false
}

// guessTarget finds the table a *_id column without a foreign key points
// at by its name: user_id to users, category_id to categories, parent_id
// to the table itself. It returns "" when no table fits.
func guessTarget(s *dbschema.Schema, dt *dbschema.Table, dc *dbschema.Column) string {
	prefix, ok := strings.CutSuffix(dc.Name, "_id")
	if !ok || prefix == "" || polymorphic(dt, dc.Name) {
		return ""
	}
	if dc.Kind != dbschema.KindInt && dc.Kind != dbschema.KindString {
		return ""
	}
	if prefix == "parent" {
		return dt.Name
	}
	for _, name := range plurals(prefix) {
		if t := s.Table(name); t != nil && t.SinglePrimaryKey() != "" {
			if pk := t.Column(t.SinglePrimaryKey()); pk != nil && pk.Kind == dc.Kind {
				return name
			}
		}
	}
	return ""
}

// plurals lists the table names a singular could have: user -> users,
// category -> categories, address -> addresses, person -> person.
func plurals(word string) []string {
	out := []string{word + "s"}
	switch {
	case strings.HasSuffix(word, "y") && !strings.HasSuffix(word, "ay") && !strings.HasSuffix(word, "ey") && !strings.HasSuffix(word, "oy"):
		out = append(out, word[:len(word)-1]+"ies")
	case strings.HasSuffix(word, "s") || strings.HasSuffix(word, "x") || strings.HasSuffix(word, "ch") || strings.HasSuffix(word, "sh"):
		out = append(out, word+"es")
	}
	return append(out, word)
}

// nameLikeColumn is text a person reads a row by. Exact names only:
// country_code or unconfirmed_email would crowd out links and dates.
func nameLikeColumn(name string) bool {
	switch name {
	case "name", "title", "email", "phone", "phone_number", "mobile", "first_name", "last_name", "full_name",
		"display_name", "username", "code", "slug", "label", "subject", "company", "company_name":
		return true
	}
	return false
}

// statusLike is a column that holds one of a few states.
func statusLike(name string) bool {
	switch name {
	case "status", "state", "kind", "role", "level", "category", "gender", "visibility", "platform", "priority", "stage":
		return true
	}
	return strings.HasSuffix(name, "_status") || strings.HasSuffix(name, "_state") || strings.HasSuffix(name, "_role") || strings.HasSuffix(name, "_kind")
}

// wellNamedFlag is a yes/no column worth a list column: active, is_*, published...
func wellNamedFlag(name string) bool {
	switch name {
	case "active", "enabled", "published", "visible", "verified", "approved", "archived", "blocked", "confirmed", "featured":
		return true
	}
	return strings.HasPrefix(name, "is_") || strings.HasPrefix(name, "has_")
}

// maxListColumns is how many columns a list shows when the config doesn't
// say: enough to tell rows apart without scrolling sideways.
const maxListColumns = 8

// guessListColumns picks the columns a list shows for a wide table: the key
// and the name first, then what people filter and scan by (choices, links,
// yes/no, short text, dates), skipping what nobody reads in a list.
func guessListColumns(dt *dbschema.Table, t *Table) []string {
	flags := 0
	rank := func(c *Column) int {
		switch {
		case c.Name == t.PrimaryKey:
			return 0
		case c.Name == t.Display:
			return 1
		case c.Type == "text" || c.Type == "json" || c.Type == "binary" || c.Auto == "updated":
			return -1
		case polymorphic(dt, c.Name) || counterColumn(c.Name, dbschema.Kind(c.Type)) || c.Name == "type":
			return -1
		case c.Type == "string" && nameLikeColumn(c.Name), statusLike(c.Name):
			return 2 // what people read a row by: names, email, phone, status
		case c.Type == "enum" || c.Type == "relation":
			return 3
		case c.Auto == "created":
			return 4
		case c.Type == "bool" && wellNamedFlag(c.Name):
			if flags++; flags > 2 {
				return -1 // a list of flags tells rows apart badly
			}
			return 5
		case c.Type == "date" || c.Type == "string" && !strings.HasSuffix(c.Name, "_ip"):
			return 6
		case c.Type == "bool":
			return 8
		}
		return 7
	}
	type pick struct {
		idx  int
		rank int
	}
	var picks []pick
	for i, c := range t.Columns {
		if r := rank(c); r >= 0 {
			picks = append(picks, pick{i, r})
		}
	}
	sort.SliceStable(picks, func(a, b int) bool { return picks[a].rank < picks[b].rank })
	if len(picks) > maxListColumns {
		picks = picks[:maxListColumns]
	}
	// Shown in the table's own order, the key first.
	sort.SliceStable(picks, func(a, b int) bool {
		if (picks[a].rank == 0) != (picks[b].rank == 0) {
			return picks[a].rank == 0
		}
		return picks[a].idx < picks[b].idx
	})
	out := make([]string, len(picks))
	for i, p := range picks {
		out[i] = t.Columns[p.idx].Name
	}
	return out
}

// tabLabel names a tab on a record without repeating the record's kind: on
// an announcement, "Announcement read receipts" is "Read receipts".
func tabLabel(child, parent string) string {
	for _, prefix := range []string{singular(parent), parent} {
		if rest, ok := strings.CutPrefix(strings.ToLower(child), strings.ToLower(prefix)+" "); ok && rest != "" {
			return strings.ToUpper(rest[:1]) + rest[1:]
		}
	}
	return child
}

func singular(label string) string {
	switch {
	case strings.HasSuffix(label, "ies"):
		return strings.TrimSuffix(label, "ies") + "y"
	case strings.HasSuffix(label, "ses"), strings.HasSuffix(label, "xes"):
		return strings.TrimSuffix(label, "es")
	case strings.HasSuffix(label, "s") && !strings.HasSuffix(label, "ss"):
		return strings.TrimSuffix(label, "s")
	}
	return label
}

// linkingTable says a table is mostly two links (and its key, timestamps
// and a position): a join table people reach through the tables it links.
// nameFrom picks the links that name a linking row (project_members:
// project_id, member_id), whose name would otherwise be only its key: its
// first two links. Other rows without a name keep "Order 12": an order
// isn't its customer and referrer.
func nameFrom(t *Table) []string {
	out := []string{}
	if t.Display != t.PrimaryKey || !t.Linking {
		return out
	}
	for _, c := range t.Columns {
		if c.Relation != nil && c.Name != t.PrimaryKey {
			out = append(out, c.Name)
		}
	}
	if len(out) < 2 {
		return []string{}
	}
	return out[:2]
}

func linkingTable(t *Table) bool {
	links := 0
	for _, c := range t.Columns {
		switch {
		case c.Relation != nil:
			links++
		case c.Name == t.PrimaryKey, c.Auto != "", c.Name == "position":
		default:
			return false
		}
	}
	return links >= 2
}
