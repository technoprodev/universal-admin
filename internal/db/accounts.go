package db

import (
	"context"
	"errors"
	"strings"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
)

// IsBadLogin tells a wrong username or password apart from a database that
// can't be reached, so the login page can say which.
func IsBadLogin(err error) bool {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return pg.Code == "28P01" || pg.Code == "28000" // invalid password, invalid authorization
	}
	var my *mysql.MySQLError
	if errors.As(err, &my) {
		return my.Number == 1045 // access denied: the password is wrong (1044, no right on the database, is IsNoDatabase)
	}
	return strings.Contains(err.Error(), "password authentication failed")
}

// IsDenied is the database refusing an account something it has no right to:
// reading a table, or changing one.
func IsDenied(err error) bool {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return pg.Code == "42501" // insufficient privilege
	}
	var my *mysql.MySQLError
	if errors.As(err, &my) {
		switch my.Number {
		case 1142, 1143, 1227, 1044: // table, column, operation, database denied
			return true
		}
	}
	return false
}

// IsReadOnlyRefusal is the database refusing a change inside a read-only
// transaction: the statement changes data, whatever it looks like.
func IsReadOnlyRefusal(err error) bool {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return pg.Code == "25006" // read_only_sql_transaction
	}
	var my *mysql.MySQLError
	if errors.As(err, &my) {
		return my.Number == 1792 // cannot execute statement in a READ ONLY transaction
	}
	return strings.Contains(strings.ToLower(err.Error()), "attempt to write a readonly database")
}

// Superuser tells whether the connected account can do anything at all:
// a Postgres superuser, or a MySQL account with every right on every
// database. SQLite has no accounts, so no.
func (d *DB) Superuser(ctx context.Context) (bool, error) {
	switch d.Driver {
	case "postgres":
		var super bool
		err := d.SQL.QueryRowContext(ctx, `SELECT rolsuper FROM pg_roles WHERE rolname = current_user`).Scan(&super)
		return super, err
	case "mysql":
		rows, err := d.SQL.QueryContext(ctx, `SHOW GRANTS`)
		if err != nil {
			return false, err
		}
		defer rows.Close()
		for rows.Next() {
			var grant string
			if err := rows.Scan(&grant); err != nil {
				return false, err
			}
			g := strings.ToUpper(grant)
			if strings.Contains(g, " ON *.*") && (strings.Contains(g, "ALL PRIVILEGES") || strings.Contains(g, "SUPER")) {
				return true, nil
			}
		}
		return false, rows.Err()
	}
	return false, nil
}

// systemDatabases are the server's own, never offered in the picker.
var systemDatabases = map[string]bool{"information_schema": true, "performance_schema": true, "mysql": true, "sys": true}

// Databases lists the databases the connected account may open, by name.
func (d *DB) Databases(ctx context.Context) ([]string, error) {
	var q string
	switch d.Driver {
	case "postgres":
		q = `SELECT datname FROM pg_database WHERE datallowconn AND NOT datistemplate AND has_database_privilege(datname, 'CONNECT') ORDER BY datname`
	case "mysql":
		q = `SHOW DATABASES` // only those the account has some right on
	default:
		return nil, nil
	}
	rows, err := d.SQL.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		if !systemDatabases[name] {
			out = append(out, name)
		}
	}
	return out, rows.Err()
}

// ServerDatabase is the database to connect to when only the server
// matters (checking a login, listing databases): Postgres always needs one.
func ServerDatabase(driver string) []string {
	if driver == "postgres" {
		return []string{"postgres", "template1"}
	}
	return []string{""}
}

// IsNoDatabase tells whether opening failed because the database doesn't
// exist or the account may not connect to it.
func IsNoDatabase(err error) bool {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return pg.Code == "3D000" || (pg.Code == "42501" && strings.Contains(pg.Message, "CONNECT"))
	}
	var my *mysql.MySQLError
	if errors.As(err, &my) {
		return my.Number == 1049 || my.Number == 1044
	}
	return false
}
