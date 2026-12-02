// Package db opens SQLite, MySQL and Postgres from one URL, reads their
// structure into dbschema, and hides the SQL differences between them.
package db

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"

	"github.com/technoprodev/universal-admin/internal/config"
	"github.com/technoprodev/universal-admin/internal/dbschema"
)

type DB struct {
	SQL    *sql.DB
	Driver string // sqlite, mysql or postgres
}

// Open connects using a database URL as written in the config.
func Open(ctx context.Context, databaseURL string) (*DB, error) {
	driver, rest, err := config.SplitDatabaseURL(databaseURL)
	if err != nil {
		return nil, err
	}
	var sqlDriver, dsn string
	switch driver {
	case "sqlite":
		sqlDriver = "sqlite"
		path := strings.TrimPrefix(rest, "//")
		if path == "" {
			return nil, fmt.Errorf("database: sqlite needs a file path, e.g. sqlite:./app.db")
		}
		dsn = "file:" + path + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
	case "mysql":
		sqlDriver = "mysql"
		dsn, err = mysqlDSN(databaseURL)
		if err != nil {
			return nil, err
		}
	case "postgres":
		sqlDriver = "pgx"
		dsn = postgresDSN(databaseURL)
	}
	conn, err := sql.Open(sqlDriver, dsn)
	if err != nil {
		return nil, err
	}
	if driver == "sqlite" {
		// One writer at a time; more connections only cause "database is locked".
		conn.SetMaxOpenConns(1)
	} else {
		conn.SetMaxOpenConns(10)
		conn.SetConnMaxIdleTime(5 * time.Minute)
	}
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := conn.PingContext(pingCtx); err != nil {
		conn.Close()
		return nil, fmt.Errorf("can't reach the %s database: %w", driver, err)
	}
	return &DB{SQL: conn, Driver: driver}, nil
}

func (d *DB) Close() error { return d.SQL.Close() }

// Version is the database's own version ("16.4", "8.0.36", "3.45.1"),
// or "" when it won't say.
func (d *DB) Version(ctx context.Context) string {
	q := map[string]string{"sqlite": "SELECT sqlite_version()", "mysql": "SELECT VERSION()", "postgres": "SHOW server_version"}[d.Driver]
	var v string
	if q == "" || d.SQL.QueryRowContext(ctx, q).Scan(&v) != nil {
		return ""
	}
	// Postgres adds the build ("16.4 (Debian 16.4-1.pgdg120+1)"): the number is enough.
	if i := strings.IndexByte(v, ' '); i > 0 {
		v = v[:i]
	}
	return v
}

// mysqlDSN turns mysql://user:pass@host:port/db?param=x into the driver's
// own format.
func mysqlDSN(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("connect: %w", err)
	}
	c := mysql.NewConfig()
	c.User = u.User.Username()
	c.Passwd, _ = u.User.Password()
	c.Net = "tcp"
	c.Addr = u.Host
	if u.Port() == "" {
		c.Addr = u.Hostname() + ":3306"
	}
	// No database name connects to the server only, to list its databases.
	c.DBName = strings.TrimPrefix(u.Path, "/")
	c.ParseTime = true
	c.Params = map[string]string{}
	for k, v := range u.Query() {
		c.Params[k] = v[0]
	}
	return c.FormatDSN(), nil
}

// Schema reads the database's tables, columns, keys and indexes.
func (d *DB) Schema(ctx context.Context) (*dbschema.Schema, error) {
	var s *dbschema.Schema
	var err error
	switch d.Driver {
	case "sqlite":
		s, err = sqliteSchema(ctx, d.SQL)
	case "mysql":
		s, err = mysqlSchema(ctx, d.SQL)
	default:
		s, err = postgresSchema(ctx, d.SQL)
	}
	if err != nil {
		return nil, err
	}
	if err := d.readIndexes(ctx, s); err != nil {
		return nil, fmt.Errorf("reading indexes: %w", err)
	}
	for _, t := range s.Tables {
		sortIndexes(t.Indexes)
	}
	return s, nil
}

// Quote quotes an identifier. Names come from the database's own structure,
// never straight from a request, but quoting keeps odd names working.
func (d *DB) Quote(name string) string {
	if d.Driver == "mysql" {
		return "`" + strings.ReplaceAll(name, "`", "``") + "`"
	}
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// Like is the case-insensitive LIKE operator. MySQL's and SQLite's LIKE
// already ignore case for the usual collations.
func (d *DB) Like() string {
	if d.Driver == "postgres" {
		return "ILIKE"
	}
	return "LIKE"
}

// Query builds SQL with placeholders in the driver's style.
type Query struct {
	db   *DB
	sb   strings.Builder
	Args []any
}

func (d *DB) NewQuery() *Query { return &Query{db: d} }

func (q *Query) SQL() string { return q.sb.String() }

func (q *Query) Write(parts ...string) *Query {
	for _, p := range parts {
		q.sb.WriteString(p)
	}
	return q
}

// Arg adds a value and writes its placeholder.
func (q *Query) Arg(v any) *Query {
	q.Args = append(q.Args, v)
	if q.db.Driver == "postgres" {
		q.sb.WriteString("$" + strconv.Itoa(len(q.Args)))
	} else {
		q.sb.WriteString("?")
	}
	return q
}

// Args writes a comma-separated list of placeholders.
func (q *Query) ArgList(vs []any) *Query {
	for i, v := range vs {
		if i > 0 {
			q.sb.WriteString(", ")
		}
		q.Arg(v)
	}
	return q
}

// EscapeLike escapes % and _ so a search for "50%" finds that text, not
// everything starting with 50. Pair it with ESCAPE '\'.
func EscapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

// LikeEscapeClause is the ESCAPE part that goes with EscapeLike.
func (d *DB) LikeEscapeClause() string {
	if d.Driver == "mysql" {
		return ` ESCAPE '\\'`
	}
	return ` ESCAPE '\'`
}

// postgresDSN keeps Postgres from reusing a query's plan after a table
// changes under a running admin (a migration adds a column): a kept plan
// then fails every query on that table with "cached plan must not change
// result type". Each query is described afresh instead, unless the URL
// asks for another mode.
func postgresDSN(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	q := u.Query()
	if q.Get("default_query_exec_mode") == "" {
		q.Set("default_query_exec_mode", "describe_exec")
	}
	u.RawQuery = q.Encode()
	return u.String()
}
