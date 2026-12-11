package db

import (
	"context"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/technoprodev/universal-admin/internal/dbschema"
)

// TableDDL is what a SQL download needs to make a table again: statements
// before it (a Postgres enum type), the table and its indexes, statements
// once every table's rows are in (foreign keys, a sequence's next value),
// and the columns that are computed, so never inserted.
type TableDDL struct {
	Before    []string
	Create    []string
	After     []string
	Generated map[string]bool
	// Identity is set when inserting the table's own keys needs leave
	// (SQL Server's IDENTITY_INSERT).
	Identity bool
}

// DDL asks the database how a table is made, in its own words where it
// keeps them (SQLite, MySQL), from its catalog otherwise. Foreign keys go
// in After where they can (Postgres, SQL Server), so rows load in any
// order.
func (d *DB) DDL(ctx context.Context, t *dbschema.Table) (*TableDDL, error) {
	out := &TableDDL{Generated: map[string]bool{}}
	var err error
	switch d.Driver {
	case "sqlite":
		err = d.sqliteDDL(ctx, t, out)
	case "mysql":
		err = d.mysqlDDL(ctx, t, out)
	case "postgres":
		err = d.postgresDDL(ctx, t, out)
	case "sqlserver":
		err = d.sqlserverDDL(ctx, t, out)
	default:
		err = fmt.Errorf("no SQL download for %s", d.Driver)
	}
	return out, err
}

func (d *DB) sqliteDDL(ctx context.Context, t *dbschema.Table, out *TableDDL) error {
	rows, err := d.SQL.QueryContext(ctx, `SELECT type, sql FROM sqlite_master WHERE tbl_name = ? AND sql IS NOT NULL AND type IN ('table', 'index', 'trigger') ORDER BY type = 'table' DESC, type = 'index' DESC, name`, t.Name)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var typ, stmt string
		if err := rows.Scan(&typ, &stmt); err != nil {
			return err
		}
		if typ == "trigger" {
			out.After = append(out.After, stmt+";")
		} else {
			out.Create = append(out.Create, stmt+";")
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	gen, err := d.SQL.QueryContext(ctx, `SELECT name FROM pragma_table_xinfo(?) WHERE hidden IN (2, 3)`, t.Name)
	if err != nil {
		return nil // an old SQLite without table_xinfo has no generated columns
	}
	defer gen.Close()
	for gen.Next() {
		var name string
		if gen.Scan(&name) == nil {
			out.Generated[name] = true
		}
	}
	return gen.Err()
}

func (d *DB) mysqlDDL(ctx context.Context, t *dbschema.Table, out *TableDDL) error {
	var name, create string
	if err := d.SQL.QueryRowContext(ctx, "SHOW CREATE TABLE "+d.Quote(t.Name)).Scan(&name, &create); err != nil {
		return err
	}
	out.Create = append(out.Create, create+";")
	rows, err := d.SQL.QueryContext(ctx, `SELECT column_name FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = ? AND extra LIKE '%GENERATED%'`, t.Name)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var c string
		if rows.Scan(&c) == nil {
			out.Generated[c] = true
		}
	}
	return rows.Err()
}

func (d *DB) postgresDDL(ctx context.Context, t *dbschema.Table, out *TableDDL) error {
	q := d.Quote(t.Name)
	// Enum types the table uses, made first if they aren't there yet.
	enums, err := d.SQL.QueryContext(ctx, `
		SELECT DISTINCT ty.typname, ARRAY_TO_STRING(ARRAY(SELECT quote_literal(e.enumlabel) FROM pg_enum e WHERE e.enumtypid = ty.oid ORDER BY e.enumsortorder), ', ')
		FROM pg_attribute a
		JOIN pg_class c ON c.oid = a.attrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		JOIN pg_type ty ON ty.oid = a.atttypid
		WHERE n.nspname = current_schema() AND c.relname = $1 AND ty.typtype = 'e'`, t.Name)
	if err != nil {
		return err
	}
	for enums.Next() {
		var name, labels string
		if err := enums.Scan(&name, &labels); err != nil {
			enums.Close()
			return err
		}
		out.Before = append(out.Before, fmt.Sprintf("DO $$ BEGIN CREATE TYPE %s AS ENUM (%s); EXCEPTION WHEN duplicate_object THEN NULL; END $$;", d.Quote(name), labels))
	}
	enums.Close()

	cols, err := d.SQL.QueryContext(ctx, `
		SELECT a.attname, format_type(a.atttypid, a.atttypmod), a.attnotnull, COALESCE(pg_get_expr(ad.adbin, ad.adrelid), ''), a.attidentity::text, a.attgenerated::text
		FROM pg_attribute a
		JOIN pg_class c ON c.oid = a.attrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		LEFT JOIN pg_attrdef ad ON ad.adrelid = a.attrelid AND ad.adnum = a.attnum
		WHERE n.nspname = current_schema() AND c.relname = $1 AND a.attnum > 0 AND NOT a.attisdropped
		ORDER BY a.attnum`, t.Name)
	if err != nil {
		return err
	}
	var lines []string
	var sequences []string
	for cols.Next() {
		var name, typ, dflt, identity, generated string
		var notNull bool
		if err := cols.Scan(&name, &typ, &notNull, &dflt, &identity, &generated); err != nil {
			cols.Close()
			return err
		}
		line := d.Quote(name) + " " + typ
		switch {
		case generated == "s":
			line += " GENERATED ALWAYS AS (" + dflt + ") STORED"
			out.Generated[name] = true
		case identity == "a":
			line += " GENERATED ALWAYS AS IDENTITY"
			sequences = append(sequences, name)
		case identity == "d":
			line += " GENERATED BY DEFAULT AS IDENTITY"
			sequences = append(sequences, name)
		case strings.HasPrefix(dflt, "nextval("):
			// A serial column: its own sequence comes with the type, which
			// is never null.
			serial := map[string]string{"smallint": "smallserial", "bigint": "bigserial"}[typ]
			if serial == "" {
				serial = "serial"
			}
			line = d.Quote(name) + " " + serial
			notNull = false
			sequences = append(sequences, name)
		case dflt != "":
			line += " DEFAULT " + dflt
		}
		if notNull {
			line += " NOT NULL"
		}
		lines = append(lines, "  "+line)
	}
	cols.Close()

	cons, err := d.SQL.QueryContext(ctx, `
		SELECT con.conname, con.contype::text, pg_get_constraintdef(con.oid)
		FROM pg_constraint con
		JOIN pg_class c ON c.oid = con.conrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = current_schema() AND c.relname = $1
		ORDER BY con.contype = 'p' DESC, con.conname`, t.Name)
	if err != nil {
		return err
	}
	for cons.Next() {
		var name, typ, def string
		if err := cons.Scan(&name, &typ, &def); err != nil {
			cons.Close()
			return err
		}
		constraint := "CONSTRAINT " + d.Quote(name) + " " + def
		if typ == "f" {
			out.After = append(out.After, "ALTER TABLE "+q+" ADD "+constraint+";")
		} else {
			lines = append(lines, "  "+constraint)
		}
	}
	cons.Close()
	out.Create = append(out.Create, "CREATE TABLE "+q+" (\n"+strings.Join(lines, ",\n")+"\n);")

	idx, err := d.SQL.QueryContext(ctx, `
		SELECT pg_get_indexdef(i.indexrelid)
		FROM pg_index i
		JOIN pg_class c ON c.oid = i.indrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = current_schema() AND c.relname = $1
		  AND NOT EXISTS (SELECT 1 FROM pg_constraint con WHERE con.conindid = i.indexrelid)
		ORDER BY i.indexrelid`, t.Name)
	if err != nil {
		return err
	}
	for idx.Next() {
		var def string
		if err := idx.Scan(&def); err != nil {
			idx.Close()
			return err
		}
		out.Create = append(out.Create, def+";")
	}
	idx.Close()
	for _, c := range sequences {
		out.After = append(out.After, fmt.Sprintf("SELECT setval(pg_get_serial_sequence(%s, %s), COALESCE(MAX(%s), 1), MAX(%s) IS NOT NULL) FROM %s;",
			quoteString(q), quoteString(c), d.Quote(c), d.Quote(c), q))
	}
	return nil
}

func (d *DB) sqlserverDDL(ctx context.Context, t *dbschema.Table, out *TableDDL) error {
	q := d.Quote(t.Name)
	rows, err := d.SQL.QueryContext(ctx, `
		SELECT c.name, c.is_nullable, c.is_identity, COALESCE(cc.definition, ''), COALESCE(dc.definition, '')
		FROM sys.columns c
		LEFT JOIN sys.computed_columns cc ON cc.object_id = c.object_id AND cc.column_id = c.column_id
		LEFT JOIN sys.default_constraints dc ON dc.object_id = c.default_object_id
		WHERE c.object_id = OBJECT_ID(QUOTENAME(SCHEMA_NAME()) + '.' + QUOTENAME(@p1))
		ORDER BY c.column_id`, t.Name)
	if err != nil {
		return err
	}
	var lines []string
	for rows.Next() {
		var name, computed, dflt string
		var nullable, identity bool
		if err := rows.Scan(&name, &nullable, &identity, &computed, &dflt); err != nil {
			rows.Close()
			return err
		}
		if computed != "" {
			lines = append(lines, "  "+d.Quote(name)+" AS "+computed)
			out.Generated[name] = true
			continue
		}
		typ := "sql_variant"
		if c := t.Column(name); c != nil {
			typ = c.SQLType
		}
		line := d.Quote(name) + " " + typ
		if identity {
			line += " IDENTITY(1,1)"
			out.Identity = true
		}
		if !nullable {
			line += " NOT NULL"
		}
		if dflt != "" {
			line += " DEFAULT " + dflt
		}
		lines = append(lines, "  "+line)
	}
	rows.Close()
	if len(t.PrimaryKey) > 0 {
		lines = append(lines, "  PRIMARY KEY ("+d.quoteAll(t.PrimaryKey)+")")
	}
	for _, c := range t.Checks {
		if c.Expr != "" {
			lines = append(lines, "  CONSTRAINT "+d.Quote(c.Name)+" CHECK ("+c.Expr+")")
		}
	}
	out.Create = append(out.Create, "CREATE TABLE "+q+" (\n"+strings.Join(lines, ",\n")+"\n);")
	for _, ix := range t.Indexes {
		if ix.Primary {
			continue
		}
		if ix.Partial {
			out.Create = append(out.Create, "-- The filtered index "+ix.Name+" isn't included: its filter isn't read.")
			continue
		}
		kind := "INDEX"
		if ix.Unique {
			kind = "UNIQUE INDEX"
		}
		out.Create = append(out.Create, "CREATE "+kind+" "+d.Quote(ix.Name)+" ON "+q+" ("+d.quoteAll(ix.Columns)+");")
	}
	for _, fk := range t.ForeignKeys {
		out.After = append(out.After, "ALTER TABLE "+q+" ADD FOREIGN KEY ("+d.Quote(fk.Column)+") REFERENCES "+d.Quote(fk.RefTable)+" ("+d.Quote(fk.RefColumn)+");")
	}
	return nil
}

func (d *DB) quoteAll(names []string) string {
	q := make([]string, len(names))
	for i, n := range names {
		q[i] = d.Quote(n)
	}
	return strings.Join(q, ", ")
}

func quoteString(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// DumpStart and DumpEnd go around a SQL download, so it loads in one go
// without the database checking links before every table is in.
func (d *DB) DumpStart() []string {
	switch d.Driver {
	case "sqlite":
		return []string{"PRAGMA foreign_keys = OFF;", "BEGIN;"}
	case "mysql":
		return []string{"SET FOREIGN_KEY_CHECKS = 0;", "SET NAMES utf8mb4;"}
	case "postgres":
		return []string{"BEGIN;"}
	}
	return nil
}

func (d *DB) DumpEnd() []string {
	switch d.Driver {
	case "sqlite", "postgres":
		return []string{"COMMIT;"}
	case "mysql":
		return []string{"SET FOREIGN_KEY_CHECKS = 1;"}
	}
	return nil
}

// Literal writes a value as SQL this database reads back as the same value.
func (d *DB) Literal(kind dbschema.Kind, sqlType string, v any) string {
	switch x := v.(type) {
	case nil:
		return "NULL"
	case bool:
		if d.Driver == "postgres" {
			return strings.ToUpper(strconv.FormatBool(x))
		}
		if x {
			return "1"
		}
		return "0"
	case int64:
		return strconv.FormatInt(x, 10)
	case int32:
		return strconv.FormatInt(int64(x), 10)
	case int:
		return strconv.Itoa(x)
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(x), 'g', -1, 32)
	case time.Time:
		return d.str(d.timeText(kind, sqlType, x))
	case []byte:
		if kind == dbschema.KindBinary {
			h := hex.EncodeToString(x)
			switch d.Driver {
			case "postgres":
				return `'\x` + h + `'`
			case "sqlserver":
				return "0x" + h
			}
			return "X'" + h + "'"
		}
		return d.text(kind, string(x))
	case string:
		return d.text(kind, x)
	}
	return d.str(fmt.Sprint(v))
}

// text is a value that came as text: a number stays a number, anything
// else is a string.
func (d *DB) text(kind dbschema.Kind, s string) string {
	if kind == dbschema.KindInt || kind == dbschema.KindDecimal {
		if _, err := strconv.ParseFloat(s, 64); err == nil {
			return s
		}
	}
	return d.str(s)
}

func (d *DB) str(s string) string {
	s = strings.ReplaceAll(s, "'", "''")
	switch d.Driver {
	case "mysql":
		return "'" + strings.ReplaceAll(s, `\`, `\\`) + "'"
	case "sqlserver":
		return "N'" + s + "'"
	}
	return "'" + s + "'"
}

func (d *DB) timeText(kind dbschema.Kind, sqlType string, t time.Time) string {
	switch kind {
	case dbschema.KindDate:
		return t.Format("2006-01-02")
	case dbschema.KindTime:
		return t.Format("15:04:05.999999999")
	}
	switch d.Driver {
	case "postgres":
		return t.Format("2006-01-02 15:04:05.999999Z07:00")
	case "sqlserver":
		if strings.Contains(sqlType, "offset") {
			return t.Format("2006-01-02T15:04:05.9999999Z07:00")
		}
		return t.Format("2006-01-02T15:04:05.9999999")
	}
	return t.Format("2006-01-02 15:04:05.999999")
}
