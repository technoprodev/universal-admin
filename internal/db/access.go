package db

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Rights are what an account may do with a table or a column.
type Rights struct {
	View   bool `json:"view"`
	Add    bool `json:"add"`
	Edit   bool `json:"edit"`
	Delete bool `json:"delete"`
}

func (r Rights) any() bool { return r.View || r.Add || r.Edit || r.Delete }

// grant adds one privilege by its SQL name.
func (r *Rights) grant(privilege string) {
	switch strings.ToUpper(strings.TrimSpace(privilege)) {
	case "SELECT":
		r.View = true
	case "INSERT":
		r.Add = true
	case "UPDATE":
		r.Edit = true
	case "DELETE":
		r.Delete = true
	case "ALL", "ALL PRIVILEGES":
		*r = Rights{true, true, true, true}
	}
}

// Account is one database account (a Postgres role, a MySQL user) and its
// rights in this database.
type Account struct {
	Name      string `json:"name"`
	CanLogin  bool   `json:"can_login"` // false for a Postgres group role
	Superuser bool   `json:"superuser"`
	// Manages says the account may create accounts and hand out rights.
	Manages bool `json:"manages"`
	// Every holds rights on every table of the database at once.
	Every   Rights                       `json:"every"`
	Tables  map[string]Rights            `json:"tables"`
	Columns map[string]map[string]Rights `json:"columns"`
	// Elsewhere names rights this page doesn't show as view or edit, in
	// words: they are set, and changed, outside it.
	Elsewhere []string `json:"elsewhere"`
}

// Access is who can do what in the connected database.
type Access struct {
	Accounts []*Account `json:"accounts"`
}

// ErrAccessHidden means the account may not read who has which rights.
var ErrAccessHidden = errors.New("your database account can't read the server's list of accounts")

// ManagesAccounts tells whether the connected account may create accounts
// and give rights: a Postgres role with CREATEROLE, a MySQL account with
// CREATE USER, a SQL Server account that may make logins and users. SQLite
// has no accounts.
func (d *DB) ManagesAccounts(ctx context.Context) (bool, error) {
	switch d.Driver {
	case "postgres":
		var ok bool
		err := d.SQL.QueryRowContext(ctx, `SELECT rolcreaterole OR rolsuper FROM pg_roles WHERE rolname = current_user`).Scan(&ok)
		return ok, err
	case "mysql":
		rows, err := d.SQL.QueryContext(ctx, `SHOW GRANTS`)
		if err != nil {
			return false, err
		}
		defer rows.Close()
		for rows.Next() {
			var g string
			if err := rows.Scan(&g); err != nil {
				return false, err
			}
			g = strings.ToUpper(g)
			if strings.Contains(g, " ON *.*") && (strings.Contains(g, "CREATE USER") || strings.Contains(g, "ALL PRIVILEGES")) {
				return true, nil
			}
		}
		return false, rows.Err()
	case "sqlserver":
		var ok bool
		err := d.SQL.QueryRowContext(ctx, sqlserverManages).Scan(&ok)
		return ok, err
	}
	return false, nil
}

// Access reads every account's rights on this database's tables.
func (d *DB) Access(ctx context.Context) (*Access, error) {
	var accounts map[string]*Account
	var err error
	switch d.Driver {
	case "postgres":
		accounts, err = d.pgAccess(ctx)
	case "mysql":
		accounts, err = d.mysqlAccess(ctx)
	case "sqlserver":
		accounts, err = d.sqlserverAccess(ctx)
	default:
		return &Access{Accounts: []*Account{}}, nil
	}
	if err != nil {
		return nil, err
	}
	out := &Access{Accounts: []*Account{}}
	for _, a := range accounts {
		sort.Strings(a.Elsewhere)
		out.Accounts = append(out.Accounts, a)
	}
	// People who log in first, then group roles; by name within each.
	sort.Slice(out.Accounts, func(i, j int) bool {
		a, b := out.Accounts[i], out.Accounts[j]
		if a.CanLogin != b.CanLogin {
			return a.CanLogin
		}
		return a.Name < b.Name
	})
	return out, nil
}

func newAccount(name string) *Account {
	return &Account{Name: name, Tables: map[string]Rights{}, Columns: map[string]map[string]Rights{}, Elsewhere: []string{}}
}

func (d *DB) pgAccess(ctx context.Context) (map[string]*Account, error) {
	accounts := map[string]*Account{}
	rows, err := d.SQL.QueryContext(ctx, `SELECT rolname, rolcanlogin, rolsuper, rolcreaterole FROM pg_roles WHERE rolname NOT LIKE 'pg\_%'`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		a := newAccount("")
		if err := rows.Scan(&a.Name, &a.CanLogin, &a.Superuser, &a.Manages); err != nil {
			rows.Close()
			return nil, err
		}
		a.Manages = a.Manages || a.Superuser
		accounts[a.Name] = a
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Table rights, from each table's own list (its owner holds them all).
	// PUBLIC, every role at once, shows as rights on each of them.
	each := func(q string, fn func(grantee string, cols []any) error, n int) error {
		rows, err := d.SQL.QueryContext(ctx, q)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var grantee string
			vals := make([]any, n)
			ptrs := []any{&grantee}
			for i := range vals {
				ptrs = append(ptrs, &vals[i])
			}
			if err := rows.Scan(ptrs...); err != nil {
				return err
			}
			if err := fn(grantee, vals); err != nil {
				return err
			}
		}
		return rows.Err()
	}
	to := func(grantee string) []*Account {
		if grantee == "PUBLIC" {
			out := []*Account{}
			for _, a := range accounts {
				out = append(out, a)
			}
			return out
		}
		if a, ok := accounts[grantee]; ok {
			return []*Account{a}
		}
		return nil
	}
	err = each(`SELECT COALESCE(r.rolname, 'PUBLIC'), c.relname, x.privilege_type
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		CROSS JOIN LATERAL aclexplode(COALESCE(c.relacl, acldefault('r', c.relowner))) x
		LEFT JOIN pg_roles r ON r.oid = x.grantee
		WHERE n.nspname = current_schema() AND c.relkind IN ('r', 'p', 'v', 'm', 'f')`, func(grantee string, v []any) error {
		table, priv := str(v[0]), str(v[1])
		for _, a := range to(grantee) {
			r := a.Tables[table]
			r.grant(priv)
			a.Tables[table] = r
		}
		return nil
	}, 2)
	if err != nil {
		return nil, fmt.Errorf("reading table rights: %w", err)
	}
	err = each(`SELECT COALESCE(r.rolname, 'PUBLIC'), c.relname, a.attname, x.privilege_type
		FROM pg_attribute a
		JOIN pg_class c ON c.oid = a.attrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		CROSS JOIN LATERAL aclexplode(a.attacl) x
		LEFT JOIN pg_roles r ON r.oid = x.grantee
		WHERE n.nspname = current_schema() AND a.attacl IS NOT NULL AND NOT a.attisdropped`, func(grantee string, v []any) error {
		table, col, priv := str(v[0]), str(v[1]), str(v[2])
		for _, a := range to(grantee) {
			if a.Columns[table] == nil {
				a.Columns[table] = map[string]Rights{}
			}
			r := a.Columns[table][col]
			r.grant(priv)
			a.Columns[table][col] = r
		}
		return nil
	}, 3)
	if err != nil {
		return nil, fmt.Errorf("reading column rights: %w", err)
	}
	// Rights on tables made later (default privileges): every table.
	err = each(`SELECT COALESCE(r.rolname, 'PUBLIC'), x.privilege_type
		FROM pg_default_acl d
		JOIN pg_namespace n ON n.oid = d.defaclnamespace
		CROSS JOIN LATERAL aclexplode(d.defaclacl) x
		LEFT JOIN pg_roles r ON r.oid = x.grantee
		WHERE n.nspname = current_schema() AND d.defaclobjtype = 'r'`, func(grantee string, v []any) error {
		for _, a := range to(grantee) {
			a.Every.grant(str(v[0]))
		}
		return nil
	}, 1)
	if err != nil {
		return nil, fmt.Errorf("reading rights on new tables: %w", err)
	}
	// Rights that come from a group, and row rules: set elsewhere.
	err = each(`SELECT m.rolname, g.rolname FROM pg_auth_members am
		JOIN pg_roles m ON m.oid = am.member JOIN pg_roles g ON g.oid = am.roleid
		WHERE g.rolname NOT LIKE 'pg\_%'`, func(member string, v []any) error {
		if a, ok := accounts[member]; ok {
			a.Elsewhere = append(a.Elsewhere, "Also gets the rights of "+str(v[0]))
		}
		return nil
	}, 1)
	if err != nil {
		return nil, fmt.Errorf("reading group memberships: %w", err)
	}
	err = each(`SELECT unnest(roles)::text, tablename FROM pg_policies WHERE schemaname = current_schema()`, func(role string, v []any) error {
		note := "Row rules on " + str(v[0])
		for _, a := range to(strings.ToUpper(role)) {
			a.Elsewhere = appendOnce(a.Elsewhere, note)
		}
		if a, ok := accounts[role]; ok {
			a.Elsewhere = appendOnce(a.Elsewhere, note)
		}
		return nil
	}, 1)
	if err != nil {
		return nil, fmt.Errorf("reading row rules: %w", err)
	}
	return accounts, nil
}

func (d *DB) mysqlAccess(ctx context.Context) (map[string]*Account, error) {
	var dbName string
	if err := d.SQL.QueryRowContext(ctx, `SELECT DATABASE()`).Scan(&dbName); err != nil {
		return nil, err
	}
	accounts := map[string]*Account{}
	key := func(user, host string) string {
		if host == "%" {
			return user
		}
		return user + "@" + host
	}
	hidden := func(err error) error {
		if num, ok := mysqlError(err); ok && (num == 1142 || num == 1044) {
			return ErrAccessHidden
		}
		return err
	}
	privCols := []string{"Select_priv", "Insert_priv", "Update_priv", "Delete_priv"}
	rights := func(flags []string) Rights {
		return Rights{View: flags[0] == "Y", Add: flags[1] == "Y", Edit: flags[2] == "Y", Delete: flags[3] == "Y"}
	}

	rows, err := d.SQL.QueryContext(ctx, `SELECT User, Host, account_locked, Super_priv, Create_user_priv, `+strings.Join(privCols, ", ")+` FROM mysql.user WHERE User <> '' AND User NOT LIKE 'mysql.%'`)
	if err != nil {
		return nil, hidden(err)
	}
	for rows.Next() {
		var user, host, locked, super, create string
		flags := make([]string, 4)
		if err := rows.Scan(&user, &host, &locked, &super, &create, &flags[0], &flags[1], &flags[2], &flags[3]); err != nil {
			rows.Close()
			return nil, err
		}
		a := newAccount(key(user, host))
		a.CanLogin = locked != "Y"
		a.Superuser = super == "Y"
		a.Manages = create == "Y"
		a.Every = rights(flags) // on every database of the server
		accounts[a.Name] = a
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = d.SQL.QueryContext(ctx, `SELECT User, Host, `+strings.Join(privCols, ", ")+` FROM mysql.db WHERE Db = ?`, dbName)
	if err != nil {
		return nil, hidden(err)
	}
	for rows.Next() {
		var user, host string
		flags := make([]string, 4)
		if err := rows.Scan(&user, &host, &flags[0], &flags[1], &flags[2], &flags[3]); err != nil {
			rows.Close()
			return nil, err
		}
		if a, ok := accounts[key(user, host)]; ok {
			r := rights(flags)
			a.Every = Rights{a.Every.View || r.View, a.Every.Add || r.Add, a.Every.Edit || r.Edit, a.Every.Delete || r.Delete}
		}
	}
	rows.Close()

	rows, err = d.SQL.QueryContext(ctx, `SELECT User, Host, Table_name, Table_priv FROM mysql.tables_priv WHERE Db = ?`, dbName)
	if err != nil {
		return nil, hidden(err)
	}
	for rows.Next() {
		var user, host, table, privs string
		if err := rows.Scan(&user, &host, &table, &privs); err != nil {
			rows.Close()
			return nil, err
		}
		if a, ok := accounts[key(user, host)]; ok {
			r := a.Tables[table]
			for _, p := range strings.Split(privs, ",") {
				r.grant(p)
			}
			a.Tables[table] = r
		}
	}
	rows.Close()

	rows, err = d.SQL.QueryContext(ctx, `SELECT User, Host, Table_name, Column_name, Column_priv FROM mysql.columns_priv WHERE Db = ?`, dbName)
	if err != nil {
		return nil, hidden(err)
	}
	for rows.Next() {
		var user, host, table, col, privs string
		if err := rows.Scan(&user, &host, &table, &col, &privs); err != nil {
			rows.Close()
			return nil, err
		}
		if a, ok := accounts[key(user, host)]; ok {
			if a.Columns[table] == nil {
				a.Columns[table] = map[string]Rights{}
			}
			r := a.Columns[table][col]
			for _, p := range strings.Split(privs, ",") {
				r.grant(p)
			}
			a.Columns[table][col] = r
		}
	}
	rows.Close()

	// MySQL 8 roles: rights that come from a role are set elsewhere.
	if rows, err := d.SQL.QueryContext(ctx, `SELECT TO_USER, TO_HOST, FROM_USER, FROM_HOST FROM mysql.role_edges`); err == nil {
		for rows.Next() {
			var tu, th, fu, fh string
			if rows.Scan(&tu, &th, &fu, &fh) == nil {
				if a, ok := accounts[key(tu, th)]; ok {
					a.Elsewhere = append(a.Elsewhere, "Also gets the rights of "+key(fu, fh))
				}
				if r, ok := accounts[key(fu, fh)]; ok {
					r.CanLogin = false // a role, not a person
				}
			}
		}
		rows.Close()
	}

	// Keep the accounts that can do something here, or log in at all.
	for name, a := range accounts {
		if !a.CanLogin && !a.Every.any() && len(a.Tables) == 0 && len(a.Columns) == 0 {
			delete(accounts, name)
		}
	}
	return accounts, nil
}

func str(v any) string {
	if b, ok := v.([]byte); ok {
		return string(b)
	}
	return fmt.Sprint(v)
}

func appendOnce(list []string, s string) []string {
	for _, x := range list {
		if x == s {
			return list
		}
	}
	return append(list, s)
}
