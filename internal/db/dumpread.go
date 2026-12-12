package db

import (
	"context"
	"database/sql"
	"regexp"
	"strings"
)

// Snapshot starts a read-only transaction that sees the whole database as
// it was at one moment, so a SQL download's tables agree with each other
// even while people keep working. SQL Server does this only where the
// database allows snapshot reads; there, and if anything else refuses,
// ok is false and reads go table by table.
func (d *DB) Snapshot(ctx context.Context) (tx *sql.Tx, ok bool) {
	opts := &sql.TxOptions{ReadOnly: true}
	switch d.Driver {
	case "postgres", "mysql":
		opts.Isolation = sql.LevelRepeatableRead
	case "sqlserver":
		// Only where the database allows snapshot reads; SQL Server says no
		// only at the first table read, too late to fall back.
		var allowed int
		if d.SQL.QueryRowContext(ctx, `SELECT snapshot_isolation_state FROM sys.databases WHERE name = DB_NAME()`).Scan(&allowed) != nil || allowed != 1 {
			return nil, false
		}
		opts = &sql.TxOptions{Isolation: sql.LevelSnapshot}
	case "sqlite":
		opts = nil // an open read sees one moment
	}
	tx, err := d.SQL.BeginTx(ctx, opts)
	if err != nil {
		return nil, false
	}
	return tx, true
}

// definer is MySQL's "DEFINER=`ana`@`%`" in a view, which would tie a
// loaded view to an account the other server may not have.
var definer = regexp.MustCompile("(?i)\\s*DEFINER\\s*=\\s*(`[^`]*`|'[^']*'|[^ @]+)@(`[^`]*`|'[^']*'|\\S+)")

// ViewsSQL is what makes the database's views again, in the order they
// were made, for the end of a SQL download.
func (d *DB) ViewsSQL(ctx context.Context) ([]string, error) {
	var q string
	switch d.Driver {
	case "sqlite":
		q = `SELECT sql || ';' FROM sqlite_master WHERE type = 'view' AND sql IS NOT NULL ORDER BY rowid`
	case "postgres":
		q = `SELECT 'CREATE ' || CASE WHEN c.relkind = 'm' THEN 'MATERIALIZED ' ELSE '' END || 'VIEW ' || quote_ident(c.relname) || ' AS' || chr(10) || rtrim(pg_get_viewdef(c.oid, true), ';') || ';'
			FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname = current_schema() AND c.relkind IN ('v', 'm') ORDER BY c.oid`
	case "mysql":
		names, err := d.strings(ctx, `SELECT table_name FROM information_schema.views WHERE table_schema = DATABASE() ORDER BY table_name`)
		if err != nil {
			return nil, err
		}
		var out []string
		for _, n := range names {
			var name, create, charset, collation string
			if err := d.SQL.QueryRowContext(ctx, "SHOW CREATE VIEW "+d.Quote(n)).Scan(&name, &create, &charset, &collation); err != nil {
				return nil, err
			}
			out = append(out, definer.ReplaceAllString(create, "")+";")
		}
		return out, nil
	case "sqlserver":
		// CREATE VIEW must stand alone in a batch: wrapped in EXEC it loads
		// with the rest of the file.
		q = `SELECT 'EXEC(N''' + REPLACE(m.definition, '''', '''''') + ''');'
			FROM sys.views v JOIN sys.sql_modules m ON m.object_id = v.object_id
			WHERE v.schema_id = SCHEMA_ID() ORDER BY v.create_date`
	}
	return d.strings(ctx, q)
}

func (d *DB) strings(ctx context.Context, q string) ([]string, error) {
	rows, err := d.SQL.QueryContext(ctx, q)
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
		out = append(out, strings.TrimSpace(s))
	}
	return out, rows.Err()
}
