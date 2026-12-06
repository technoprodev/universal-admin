package db

import (
	"context"
	"strings"
)

// IsBadLogin tells a wrong username or password apart from a database that
// can't be reached, so the login page can say which.
func IsBadLogin(err error) bool {
	if code, _, ok := pgError(err); ok {
		return code == "28P01" || code == "28000" // invalid password, invalid authorization
	}
	if num, ok := mysqlError(err); ok {
		return num == 1045 // access denied: the password is wrong (1044, no right on the database, is IsNoDatabase)
	}
	if num, _, ok := mssqlError(err); ok {
		return num == 18456 // login failed
	}
	return strings.Contains(err.Error(), "password authentication failed")
}

// IsDenied is the database refusing an account something it has no right to:
// reading a table, or changing one.
func IsDenied(err error) bool {
	if code, _, ok := pgError(err); ok {
		return code == "42501" // insufficient privilege
	}
	if num, ok := mysqlError(err); ok {
		switch num {
		case 1142, 1143, 1227, 1044: // table, column, operation, database denied
			return true
		}
	}
	if num, _, ok := mssqlError(err); ok {
		switch num {
		case 229, 230, 262, 300: // object, column, statement, server permission denied
			return true
		}
	}
	return false
}

// IsReadOnlyRefusal is the database refusing a change inside a read-only
// transaction: the statement changes data, whatever it looks like.
func IsReadOnlyRefusal(err error) bool {
	if code, _, ok := pgError(err); ok {
		return code == "25006" // read_only_sql_transaction
	}
	if num, ok := mysqlError(err); ok {
		return num == 1792 // cannot execute statement in a READ ONLY transaction
	}
	return strings.Contains(strings.ToLower(err.Error()), "attempt to write a readonly database")
}

// Superuser tells whether the connected account can do anything at all:
// a Postgres superuser, a MySQL account with every right on every
// database, a SQL Server sysadmin. SQLite has no accounts, so no.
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
	case "sqlserver":
		var super bool
		err := d.SQL.QueryRowContext(ctx, sqlserverSuperuser).Scan(&super)
		return super, err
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
	case "sqlserver":
		// Not master, tempdb, model or msdb; only those the login may enter.
		q = `SELECT name FROM sys.databases WHERE database_id > 4 AND state = 0 AND HAS_DBACCESS(name) = 1 ORDER BY name`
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
	if code, msg, ok := pgError(err); ok {
		return code == "3D000" || (code == "42501" && strings.Contains(msg, "CONNECT"))
	}
	if num, ok := mysqlError(err); ok {
		return num == 1049 || num == 1044
	}
	if num, _, ok := mssqlError(err); ok {
		return num == 4060 || num == 4063 || num == 916 // can't open the database; not a user of it
	}
	return false
}
