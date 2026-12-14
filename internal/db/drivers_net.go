//go:build !(js && wasm)

package db

// What only the program needs: the MySQL and Postgres drivers, which the
// browser build (universaladmin.dev/try, SQLite only) leaves out; see
// drivers_js.go.

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"
)

// pgError is Postgres's error code and message, when err is one.
func pgError(err error) (code, msg string, ok bool) {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return pg.Code, pg.Message, true
	}
	return "", "", false
}

// mysqlError is MySQL's error number, when err is one.
func mysqlError(err error) (uint16, bool) {
	var my *mysql.MySQLError
	if errors.As(err, &my) {
		return my.Number, true
	}
	return 0, false
}

// openMultiStatement opens one MySQL connection that runs a whole script
// in one call, for Load.
func openMultiStatement(address string) (*sql.DB, error) {
	dsn, err := mysqlDSN(address)
	if err != nil {
		return nil, err
	}
	c, err := mysql.ParseDSN(dsn)
	if err != nil {
		return nil, err
	}
	c.MultiStatements = true
	conn, err := sql.Open("mysql", c.FormatDSN())
	if err != nil {
		return nil, err
	}
	conn.SetMaxOpenConns(1)
	return conn, nil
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
	// Strict mode on each connection, added to the server's own modes: a
	// value that doesn't fit (100000 into a SMALLINT, by a type change, a
	// form or the query page) is refused, as PostgreSQL and SQL Server do,
	// instead of clipped to 32767 without a word. An address that sets
	// sql_mode itself keeps its own.
	if _, ok := c.Params["sql_mode"]; !ok {
		c.Params["sql_mode"] = "TRIM(BOTH ',' FROM CONCAT(@@sql_mode, ',STRICT_ALL_TABLES'))"
	}
	return c.FormatDSN(), nil
}
