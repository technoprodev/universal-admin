package db

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Changing accounts: create one, set its password, give or take away
// rights on tables and columns, remove it. Only plain table and column
// rights are touched; a group's rights and row rules stay as they are.

// AccountName is what a new account may be called: plain enough to need no
// quoting anywhere.
var AccountName = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,62}$`)

// ErrAccountName is a name AccountName refuses.
var ErrAccountName = errors.New("an account name is lowercase letters, digits and _, starting with a letter or _")

// account is the account as SQL names it: "ana" in Postgres, 'ana'@'%' in
// MySQL.
func (d *DB) account(name string) (string, error) {
	if !AccountName.MatchString(name) {
		return "", ErrAccountName
	}
	switch d.Driver {
	case "mysql":
		return "'" + name + "'@'%'", nil
	case "sqlserver":
		return "[" + name + "]", nil
	}
	return `"` + name + `"`, nil
}

// withPassword runs a statement that carries a password, letting the
// database itself quote it: Postgres format(%L), MySQL QUOTE().
func (d *DB) withPassword(ctx context.Context, template, name, password string) error {
	var stmt string
	var err error
	switch d.Driver {
	case "postgres":
		err = d.SQL.QueryRowContext(ctx, `SELECT format($1::text, $2::text, $3::text)`, template, name, password).Scan(&stmt)
	case "mysql":
		err = d.SQL.QueryRowContext(ctx, `SELECT REPLACE(REPLACE(?, '%I', ?), '%L', QUOTE(?))`, template, "'"+name+"'@'%'", password).Scan(&stmt)
	case "sqlserver":
		stmt = strings.NewReplacer("%I", "["+name+"]", "%L", sqlserverString(password)).Replace(template)
	default:
		return errors.New("SQLite has no accounts")
	}
	if err != nil {
		return err
	}
	_, err = d.SQL.ExecContext(ctx, stmt)
	return err
}

// CreateAccount makes an account that can log in, with no rights yet.
func (d *DB) CreateAccount(ctx context.Context, name, password string) error {
	if _, err := d.account(name); err != nil {
		return err
	}
	switch d.Driver {
	case "mysql":
		return d.withPassword(ctx, "CREATE USER %I IDENTIFIED BY %L", name, password)
	case "sqlserver":
		// A login to enter the server, and a user of the same name here.
		if err := d.withPassword(ctx, "CREATE LOGIN %I WITH PASSWORD = %L", name, password); err != nil {
			return err
		}
		_, err := d.SQL.ExecContext(ctx, "CREATE USER ["+name+"] FOR LOGIN ["+name+"]")
		return err
	}
	return d.withPassword(ctx, "CREATE ROLE %I LOGIN PASSWORD %L", name, password)
}

// SetPassword gives an account a new password.
func (d *DB) SetPassword(ctx context.Context, name, password string) error {
	if _, err := d.account(name); err != nil {
		return err
	}
	switch d.Driver {
	case "mysql":
		return d.withPassword(ctx, "ALTER USER %I IDENTIFIED BY %L", name, password)
	case "sqlserver":
		return d.withPassword(ctx, "ALTER LOGIN %I WITH PASSWORD = %L", name, password)
	}
	return d.withPassword(ctx, "ALTER ROLE %I PASSWORD %L", name, password)
}

// DropAccount removes an account, after taking away its rights here.
func (d *DB) DropAccount(ctx context.Context, name string) error {
	who, err := d.account(name)
	if err != nil {
		return err
	}
	switch d.Driver {
	case "mysql":
		_, err := d.SQL.ExecContext(ctx, "DROP USER "+who)
		return err
	case "sqlserver":
		// The user here (its rights go with it), then its login, if any.
		// SQL Server won't drop a login that is still connected (this
		// admin's own session for that person, say): the login is turned
		// off and its sessions ended first, where this account may.
		if _, err := d.SQL.ExecContext(ctx, "IF USER_ID('"+name+"') IS NOT NULL DROP USER "+who); err != nil {
			return err
		}
		var exists bool
		if err := d.SQL.QueryRowContext(ctx, "SELECT CAST(CASE WHEN SUSER_ID('"+name+"') IS NULL THEN 0 ELSE 1 END AS BIT)").Scan(&exists); err != nil || !exists {
			return err
		}
		d.SQL.ExecContext(ctx, "ALTER LOGIN "+who+" DISABLE")
		if rows, err := d.SQL.QueryContext(ctx, "SELECT session_id FROM sys.dm_exec_sessions WHERE login_name = '"+name+"' AND session_id <> @@SPID"); err == nil {
			var sessions []int64
			for rows.Next() {
				var id int64
				if rows.Scan(&id) == nil {
					sessions = append(sessions, id)
				}
			}
			rows.Close()
			for _, id := range sessions {
				d.SQL.ExecContext(ctx, "KILL "+strconv.FormatInt(id, 10))
			}
		}
		_, err := d.SQL.ExecContext(ctx, "DROP LOGIN "+who)
		return err
	}
	schema, err := d.currentSchema(ctx)
	if err != nil {
		return err
	}
	if _, err := d.SetRights(ctx, name, &Account{Every: Rights{true, true, true, true}}, RightsChange{Every: &Rights{}}); err != nil {
		return err
	}
	for _, stmt := range []string{
		"REVOKE ALL ON ALL TABLES IN SCHEMA " + schema + " FROM " + who,
		"REVOKE ALL ON ALL SEQUENCES IN SCHEMA " + schema + " FROM " + who,
		"REVOKE ALL ON SCHEMA " + schema + " FROM " + who,
		"DROP ROLE " + who,
	} {
		if _, err := d.SQL.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

// currentSchema is the Postgres schema the tables are in, quoted.
func (d *DB) currentSchema(ctx context.Context) (string, error) {
	var s string
	err := d.SQL.QueryRowContext(ctx, `SELECT quote_ident(current_schema())`).Scan(&s)
	return s, err
}

// RightsChange sets an account's rights on some tables and columns to
// exactly these; tables and columns it doesn't name stay as they are.
type RightsChange struct {
	// Every is rights on every table, those made later too.
	Every   *Rights                      `json:"every"`
	Tables  map[string]Rights            `json:"tables"`
	Columns map[string]map[string]Rights `json:"columns"`
}

var privileges = []struct {
	name string
	has  func(Rights) bool
}{
	{"SELECT", func(r Rights) bool { return r.View }},
	{"INSERT", func(r Rights) bool { return r.Add }},
	{"UPDATE", func(r Rights) bool { return r.Edit }},
	{"DELETE", func(r Rights) bool { return r.Delete }},
}

// SetRights grants and revokes until the account's table and column rights
// match the change. current is what the account has now (from Access).
func (d *DB) SetRights(ctx context.Context, name string, current *Account, change RightsChange) ([]string, error) {
	who, err := d.account(name)
	if err != nil {
		return nil, err
	}
	var stmts []string
	if change.Every != nil {
		every, err := d.everyTable(ctx, who, current.Every, *change.Every)
		if err != nil {
			return nil, err
		}
		stmts = append(stmts, every...)
	}
	tables := sortedKeys(change.Tables)
	for _, t := range tables {
		want, have := change.Tables[t], current.Tables[t]
		var grant, revoke []string
		for _, p := range privileges {
			switch {
			case p.has(want) && !p.has(have):
				grant = append(grant, p.name)
			case !p.has(want) && p.has(have):
				revoke = append(revoke, p.name)
			}
		}
		if len(grant) > 0 {
			stmts = append(stmts, "GRANT "+strings.Join(grant, ", ")+" ON "+d.Quote(t)+" TO "+who)
			if want.Add && d.Driver == "postgres" {
				// Adding a row takes the next number from the table's own counters.
				seqs, err := d.sequences(ctx, t)
				if err != nil {
					return nil, err
				}
				for _, s := range seqs {
					stmts = append(stmts, "GRANT USAGE, SELECT ON SEQUENCE "+s+" TO "+who)
				}
			}
		}
		if len(revoke) > 0 {
			stmts = append(stmts, "REVOKE "+strings.Join(revoke, ", ")+" ON "+d.Quote(t)+" FROM "+who)
		}
	}
	for _, t := range sortedKeys(change.Columns) {
		for _, c := range sortedKeys(change.Columns[t]) {
			want, have := change.Columns[t][c], current.Columns[t][c]
			for _, p := range privileges[:3] { // a column can be viewed, added to or edited
				on := " (" + d.Quote(c) + ") ON " + d.Quote(t)
				if d.Driver == "sqlserver" {
					if p.name == "INSERT" {
						continue // SQL Server gives adding rows per table only
					}
					on = " ON " + d.Quote(t) + " (" + d.Quote(c) + ")"
				}
				switch {
				case p.has(want) && !p.has(have):
					stmts = append(stmts, "GRANT "+p.name+on+" TO "+who)
				case !p.has(want) && p.has(have):
					stmts = append(stmts, "REVOKE "+p.name+on+" FROM "+who)
				}
			}
		}
	}
	if len(stmts) == 0 {
		return nil, nil
	}
	if d.Driver == "postgres" {
		// The account needs to reach the schema to use any table in it.
		schema, err := d.currentSchema(ctx)
		if err != nil {
			return nil, err
		}
		stmts = append([]string{"GRANT USAGE ON SCHEMA " + schema + " TO " + who}, stmts...)
	}
	tx, err := d.SQL.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	for _, stmt := range stmts {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return nil, fmt.Errorf("%s: %w", stmt, err)
		}
	}
	return stmts, tx.Commit()
}

// sequences are the counters a Postgres table's serial columns draw from.
func (d *DB) sequences(ctx context.Context, table string) ([]string, error) {
	rows, err := d.SQL.QueryContext(ctx, `SELECT pg_get_serial_sequence(quote_ident($1), attname) FROM pg_attribute
		WHERE attrelid = to_regclass(quote_ident($1)) AND attnum > 0 AND NOT attisdropped AND pg_get_serial_sequence(quote_ident($1), attname) IS NOT NULL`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s) // already quoted by Postgres
	}
	return out, rows.Err()
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// CurrentUser is the account this connection runs as, without a host.
func (d *DB) CurrentUser(ctx context.Context) (string, error) {
	q := `SELECT current_user`
	switch d.Driver {
	case "mysql":
		q = `SELECT SUBSTRING_INDEX(CURRENT_USER(), '@', 1)`
	case "sqlserver":
		q = `SELECT USER_NAME()` // the user in this database
	}
	var u string
	err := d.SQL.QueryRowContext(ctx, q).Scan(&u)
	return u, err
}

// everyTable grants or revokes rights on every table, now and later: in
// MySQL on the database itself; in Postgres on all its tables plus the
// default rights for tables their owners make later.
func (d *DB) everyTable(ctx context.Context, who string, have, want Rights) ([]string, error) {
	var grant, revoke []string
	for _, p := range privileges {
		switch {
		case p.has(want) && !p.has(have):
			grant = append(grant, p.name)
		case !p.has(want) && p.has(have):
			revoke = append(revoke, p.name)
		}
	}
	if len(grant) == 0 && len(revoke) == 0 {
		return nil, nil
	}
	var stmts []string
	if d.Driver == "mysql" {
		var db string
		if err := d.SQL.QueryRowContext(ctx, `SELECT DATABASE()`).Scan(&db); err != nil {
			return nil, err
		}
		on := d.Quote(db) + ".*"
		if len(grant) > 0 {
			stmts = append(stmts, "GRANT "+strings.Join(grant, ", ")+" ON "+on+" TO "+who)
		}
		if len(revoke) > 0 {
			stmts = append(stmts, "REVOKE "+strings.Join(revoke, ", ")+" ON "+on+" FROM "+who)
		}
		return stmts, nil
	}
	if d.Driver == "sqlserver" {
		// Rights on the schema cover its tables, those made later too.
		var schema string
		if err := d.SQL.QueryRowContext(ctx, `SELECT SCHEMA_NAME()`).Scan(&schema); err != nil {
			return nil, err
		}
		on := " ON SCHEMA::" + d.Quote(schema)
		if len(grant) > 0 {
			stmts = append(stmts, "GRANT "+strings.Join(grant, ", ")+on+" TO "+who)
		}
		if len(revoke) > 0 {
			stmts = append(stmts, "REVOKE "+strings.Join(revoke, ", ")+on+" FROM "+who)
		}
		return stmts, nil
	}
	schema, err := d.currentSchema(ctx)
	if err != nil {
		return nil, err
	}
	// Tables made later get the rights their maker's defaults say: set them
	// for whoever owns the tables now (migrations usually run as that role).
	rows, err := d.SQL.QueryContext(ctx, `SELECT DISTINCT quote_ident(pg_get_userbyid(c.relowner)) FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = current_schema() AND c.relkind IN ('r', 'p')
		UNION SELECT quote_ident(current_user)`)
	if err != nil {
		return nil, err
	}
	var owners []string
	for rows.Next() {
		var o string
		if err := rows.Scan(&o); err != nil {
			rows.Close()
			return nil, err
		}
		owners = append(owners, o)
	}
	rows.Close()
	sort.Strings(owners)
	if len(grant) > 0 {
		g := strings.Join(grant, ", ")
		stmts = append(stmts, "GRANT "+g+" ON ALL TABLES IN SCHEMA "+schema+" TO "+who)
		if want.Add {
			stmts = append(stmts, "GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA "+schema+" TO "+who)
		}
		for _, o := range owners {
			stmts = append(stmts, "ALTER DEFAULT PRIVILEGES FOR ROLE "+o+" IN SCHEMA "+schema+" GRANT "+g+" ON TABLES TO "+who)
			if want.Add {
				stmts = append(stmts, "ALTER DEFAULT PRIVILEGES FOR ROLE "+o+" IN SCHEMA "+schema+" GRANT USAGE, SELECT ON SEQUENCES TO "+who)
			}
		}
	}
	if len(revoke) > 0 {
		r := strings.Join(revoke, ", ")
		stmts = append(stmts, "REVOKE "+r+" ON ALL TABLES IN SCHEMA "+schema+" FROM "+who)
		for _, o := range owners {
			stmts = append(stmts, "ALTER DEFAULT PRIVILEGES FOR ROLE "+o+" IN SCHEMA "+schema+" REVOKE "+r+" ON TABLES FROM "+who)
		}
	}
	return stmts, nil
}
