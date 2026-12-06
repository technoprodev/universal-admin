package db

import (
	"context"
	"strings"
)

// SQL Server's accounts: a login lets someone in to the server, and a user
// of the same name gives that login a place in this database. Rights are
// given to users, directly or through roles: the fixed ones (db_datareader
// views every table, db_datawriter changes every table, db_owner does
// anything) and roles of the database's own.

// sqlserverSuperuser is a member of the server's sysadmin role.
const sqlserverSuperuser = `SELECT CAST(ISNULL(IS_SRVROLEMEMBER('sysadmin'), 0) AS BIT)`

// sqlserverManages: making an account takes making a login on the server
// and a user in the database.
const sqlserverManages = `SELECT CAST(CASE WHEN HAS_PERMS_BY_NAME(NULL, NULL, 'ALTER ANY LOGIN') = 1
	AND HAS_PERMS_BY_NAME(DB_NAME(), 'DATABASE', 'ALTER ANY USER') = 1 THEN 1 ELSE 0 END AS BIT)`

// sqlserverAccess reads the database's users and roles and their rights on
// this schema's tables. An account that may not see the database's
// definitions would see only itself, so it gets ErrAccessHidden instead.
func (d *DB) sqlserverAccess(ctx context.Context) (map[string]*Account, error) {
	var canSee bool
	if err := d.SQL.QueryRowContext(ctx, `SELECT CAST(ISNULL(HAS_PERMS_BY_NAME(DB_NAME(), 'DATABASE', 'VIEW DEFINITION'), 0) AS BIT)`).Scan(&canSee); err != nil {
		return nil, err
	}
	if !canSee {
		return nil, ErrAccessHidden
	}
	accounts := map[string]*Account{}
	byID := map[int]*Account{}
	rows, err := d.SQL.QueryContext(ctx, `
		SELECT dp.principal_id, dp.name, dp.type,
			CAST(CASE WHEN dp.type <> 'R' AND (sp.is_disabled = 0 OR dp.authentication_type = 2) THEN 1 ELSE 0 END AS BIT),
			CAST(ISNULL(IS_SRVROLEMEMBER('sysadmin', sp.name), 0) AS BIT)
		FROM sys.database_principals dp
		LEFT JOIN sys.server_principals sp ON sp.sid = dp.sid
		WHERE dp.type IN ('S', 'U', 'G', 'E', 'X', 'R') AND dp.is_fixed_role = 0
			AND dp.name NOT IN ('guest', 'INFORMATION_SCHEMA', 'sys', 'public')`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int
		var name, typ string
		var login, super bool
		if err := rows.Scan(&id, &name, &typ, &login, &super); err != nil {
			rows.Close()
			return nil, err
		}
		a := newAccount(name)
		a.CanLogin = login
		a.Superuser = super
		if a.Superuser || name == "dbo" { // the database's owner does anything here
			a.Every, a.Manages = Rights{true, true, true, true}, true
		}
		accounts[name] = a
		byID[id] = a
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Roles: the fixed ones mean rights on every table; others are named.
	rows, err = d.SQL.QueryContext(ctx, `
		SELECT m.member_principal_id, r.name, r.is_fixed_role
		FROM sys.database_role_members m
		JOIN sys.database_principals r ON r.principal_id = m.role_principal_id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var member int
		var role string
		var fixed bool
		if err := rows.Scan(&member, &role, &fixed); err != nil {
			rows.Close()
			return nil, err
		}
		a := byID[member]
		if a == nil {
			continue
		}
		switch {
		case role == "db_owner":
			a.Every, a.Manages = Rights{true, true, true, true}, true
		case role == "db_datareader":
			a.Every.View = true
		case role == "db_datawriter":
			a.Every.Add, a.Every.Edit, a.Every.Delete = true, true, true
		case role == "db_securityadmin" || role == "db_accessadmin":
			a.Manages = true
			a.Elsewhere = appendOnce(a.Elsewhere, "Member of "+role)
		case fixed:
			a.Elsewhere = appendOnce(a.Elsewhere, "Member of "+role)
		default:
			a.Elsewhere = appendOnce(a.Elsewhere, "Also gets the rights of "+role)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Rights given one by one: on the database or this schema (every table),
	// on a table, or on one of its columns. A denied right is said in words.
	rows, err = d.SQL.QueryContext(ctx, `
		SELECT p.grantee_principal_id, p.class, ISNULL(t.name, ''), ISNULL(c.name, ''), p.permission_name, p.state
		FROM sys.database_permissions p
		LEFT JOIN sys.tables t ON p.class = 1 AND t.object_id = p.major_id
		LEFT JOIN sys.columns c ON p.class = 1 AND p.minor_id <> 0 AND c.object_id = p.major_id AND c.column_id = p.minor_id
		WHERE (p.class = 0) OR (p.class = 3 AND p.major_id = SCHEMA_ID()) OR (p.class = 1 AND t.schema_id = SCHEMA_ID())`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var grantee, class int
		var table, col, perm, state string
		if err := rows.Scan(&grantee, &class, &table, &col, &perm, &state); err != nil {
			rows.Close()
			return nil, err
		}
		a := byID[grantee]
		if a == nil {
			continue
		}
		perm = strings.TrimSpace(perm)
		if strings.TrimSpace(state) == "D" {
			where := "every table"
			if table != "" {
				where = table
				if col != "" {
					where += "." + col
				}
			}
			a.Elsewhere = appendOnce(a.Elsewhere, "Denied "+perm+" on "+where)
			continue
		}
		if perm == "CONTROL" {
			perm = "ALL"
		}
		switch {
		case class == 0 && perm == "ALTER ANY USER":
			a.Manages = true
		case class == 0 || class == 3:
			a.Every.grant(perm)
		case col != "":
			if a.Columns[table] == nil {
				a.Columns[table] = map[string]Rights{}
			}
			r := a.Columns[table][col]
			r.grant(perm)
			a.Columns[table][col] = r
		case table != "":
			r := a.Tables[table]
			r.grant(perm)
			a.Tables[table] = r
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Keep the accounts that can do something here, or log in at all.
	for name, a := range accounts {
		if !a.CanLogin && !a.Every.any() && len(a.Tables) == 0 && len(a.Columns) == 0 && len(a.Elsewhere) == 0 {
			delete(accounts, name)
		}
	}
	return accounts, nil
}

// sqlserverString is a T-SQL string literal: N'...' with its quotes doubled,
// the only escaping T-SQL strings have.
func sqlserverString(s string) string {
	return "N'" + strings.ReplaceAll(s, "'", "''") + "'"
}
