//go:build !(js && wasm)

package db

// SQL Server: its driver, its address and how its structure is read. Like
// MySQL and Postgres, it stays out of the browser build (drivers_js.go).

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strings"

	mssql "github.com/microsoft/go-mssqldb"

	"github.com/technoprodev/universal-admin/internal/dbschema"
)

// mssqlError is SQL Server's error number and message, when err is one.
func mssqlError(err error) (int32, string, bool) {
	var e mssql.Error
	if errors.As(err, &e) {
		return e.Number, e.Message, true
	}
	return 0, "", false
}

// sqlserverDSN turns sqlserver://user:pass@host:port/shop into the driver's
// own form, where the path names an instance and the database is a
// parameter: sqlserver://user:pass@host:port?database=shop. A path of two
// parts names both: /SQLEXPRESS/shop.
func sqlserverDSN(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("connect: %w", err)
	}
	q := u.Query()
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	switch len(parts) {
	case 1:
		if parts[0] != "" {
			q.Set("database", parts[0])
		}
		u.Path = ""
	case 2:
		u.Path = "/" + parts[0]
		q.Set("database", parts[1])
	default:
		return "", fmt.Errorf("connect: a SQL Server address ends with the database, e.g. sqlserver://ana:secret@localhost/shop")
	}
	u.Scheme = "sqlserver"
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// sqlserverSchema reads the tables of the account's default schema (dbo,
// usually): columns with their types, defaults, identity and comments
// (MS_Description, as SQL Server Management Studio writes them), the
// primary key and single-column foreign keys.
func sqlserverSchema(ctx context.Context, conn *sql.DB) (*dbschema.Schema, error) {
	c := newCollector()
	rows, err := conn.QueryContext(ctx, `
		SELECT t.name, c.name, TYPE_NAME(c.system_type_id), c.max_length, c.precision, c.scale,
			c.is_nullable, c.is_identity, c.is_computed, CASE WHEN c.default_object_id <> 0 THEN 1 ELSE 0 END,
			CAST(ISNULL(ep.value, '') AS NVARCHAR(4000)), CAST(ISNULL(tp.value, '') AS NVARCHAR(4000))
		FROM sys.tables t
		JOIN sys.columns c ON c.object_id = t.object_id
		LEFT JOIN sys.extended_properties ep ON ep.class = 1 AND ep.major_id = t.object_id AND ep.minor_id = c.column_id AND ep.name = 'MS_Description'
		LEFT JOIN sys.extended_properties tp ON tp.class = 1 AND tp.major_id = t.object_id AND tp.minor_id = 0 AND tp.name = 'MS_Description'
		WHERE t.schema_id = SCHEMA_ID() AND t.is_ms_shipped = 0
		ORDER BY t.name, c.column_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var table, name, typ, comment, tableComment string
		var maxLen, precision, scale int
		var nullable, identity, computed, hasDefault bool
		if err := rows.Scan(&table, &name, &typ, &maxLen, &precision, &scale, &nullable, &identity, &computed, &hasDefault, &comment, &tableComment); err != nil {
			return nil, err
		}
		col := &dbschema.Column{
			Name:       name,
			SQLType:    sqlserverType(typ, maxLen, precision, scale),
			Kind:       sqlserverKind(typ, maxLen),
			Nullable:   nullable,
			HasDefault: hasDefault,
			// An identity, a computed column and a rowversion are filled in by
			// the server and can't be written: read-only, like an auto increment.
			AutoIncrement: identity || computed || typ == "timestamp",
			Comment:       comment,
		}
		t := c.table(table)
		t.Comment = tableComment
		t.Columns = append(t.Columns, col)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	pkRows, err := conn.QueryContext(ctx, `
		SELECT t.name, c.name
		FROM sys.indexes i
		JOIN sys.tables t ON t.object_id = i.object_id
		JOIN sys.index_columns ic ON ic.object_id = i.object_id AND ic.index_id = i.index_id
		JOIN sys.columns c ON c.object_id = ic.object_id AND c.column_id = ic.column_id
		WHERE i.is_primary_key = 1 AND t.schema_id = SCHEMA_ID()
		ORDER BY t.name, ic.key_ordinal`)
	if err != nil {
		return nil, err
	}
	defer pkRows.Close()
	for pkRows.Next() {
		var table, col string
		if err := pkRows.Scan(&table, &col); err != nil {
			return nil, err
		}
		if t, ok := c.tables[table]; ok {
			t.PrimaryKey = append(t.PrimaryKey, col)
		}
	}
	if err := pkRows.Err(); err != nil {
		return nil, err
	}

	fkRows, err := conn.QueryContext(ctx, `
		SELECT t.name, c.name, rt.name, rc.name, fk.name
		FROM sys.foreign_key_columns fkc
		JOIN sys.foreign_keys fk ON fk.object_id = fkc.constraint_object_id
		JOIN sys.tables t ON t.object_id = fkc.parent_object_id
		JOIN sys.columns c ON c.object_id = fkc.parent_object_id AND c.column_id = fkc.parent_column_id
		JOIN sys.tables rt ON rt.object_id = fkc.referenced_object_id
		JOIN sys.columns rc ON rc.object_id = fkc.referenced_object_id AND rc.column_id = fkc.referenced_column_id
		WHERE t.schema_id = SCHEMA_ID() AND rt.schema_id = SCHEMA_ID()`)
	if err != nil {
		return nil, err
	}
	defer fkRows.Close()
	for fkRows.Next() {
		var table, col, refTable, refCol, constraint string
		if err := fkRows.Scan(&table, &col, &refTable, &refCol, &constraint); err != nil {
			return nil, err
		}
		c.addFK(constraint, table, dbschema.ForeignKey{Column: col, RefTable: refTable, RefColumn: refCol})
	}
	if err := fkRows.Err(); err != nil {
		return nil, err
	}
	return c.done(), nil
}

// sqlserverIndexes is the query for readIndexes: one row per indexed column.
const sqlserverIndexes = `
	SELECT t.name, i.name, i.is_unique, i.is_primary_key, i.has_filter, c.name
	FROM sys.indexes i
	JOIN sys.tables t ON t.object_id = i.object_id
	JOIN sys.index_columns ic ON ic.object_id = i.object_id AND ic.index_id = i.index_id AND ic.is_included_column = 0
	JOIN sys.columns c ON c.object_id = ic.object_id AND c.column_id = ic.column_id
	WHERE t.schema_id = SCHEMA_ID() AND i.name IS NOT NULL
	ORDER BY t.name, i.name, ic.key_ordinal`
