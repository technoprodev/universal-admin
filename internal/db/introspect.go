package db

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"

	"github.com/technoprodev/universal-admin/internal/dbschema"
)

// collector assembles tables from rows that arrive in any order.
type collector struct {
	tables map[string]*dbschema.Table
	order  []string
	// fkCount counts columns per constraint, to drop composite foreign keys.
	fkCount map[string]int
	fks     map[string]fkRow
}

type fkRow struct {
	table string
	fk    dbschema.ForeignKey
}

func newCollector() *collector {
	return &collector{tables: map[string]*dbschema.Table{}, fkCount: map[string]int{}, fks: map[string]fkRow{}}
}

func (c *collector) table(name string) *dbschema.Table {
	t, ok := c.tables[name]
	if !ok {
		t = &dbschema.Table{Name: name}
		c.tables[name] = t
		c.order = append(c.order, name)
	}
	return t
}

func (c *collector) addFK(constraint, table string, fk dbschema.ForeignKey) {
	key := table + "\x00" + constraint
	c.fkCount[key]++
	c.fks[key] = fkRow{table, fk}
}

func (c *collector) done() *dbschema.Schema {
	keys := make([]string, 0, len(c.fks))
	for k := range c.fks {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if c.fkCount[k] != 1 {
			continue
		}
		row := c.fks[k]
		if t, ok := c.tables[row.table]; ok && t.Column(row.fk.Column) != nil {
			t.ForeignKeys = append(t.ForeignKeys, row.fk)
		}
	}
	sort.Strings(c.order)
	s := &dbschema.Schema{}
	for _, name := range c.order {
		s.Tables = append(s.Tables, c.tables[name])
	}
	return s
}

func sqliteSchema(ctx context.Context, conn *sql.DB) (*dbschema.Schema, error) {
	names, err := queryStrings(ctx, conn, `SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		return nil, err
	}
	c := newCollector()
	for _, name := range names {
		t := c.table(name)
		quoted := `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
		rows, err := conn.QueryContext(ctx, "PRAGMA table_info("+quoted+")")
		if err != nil {
			return nil, err
		}
		type pkCol struct {
			pos  int
			name string
		}
		var pks []pkCol
		for rows.Next() {
			var cid, notNull, pk int
			var colName, typ string
			var dflt sql.NullString
			if err := rows.Scan(&cid, &colName, &typ, &notNull, &dflt, &pk); err != nil {
				rows.Close()
				return nil, err
			}
			t.Columns = append(t.Columns, &dbschema.Column{
				Name:       colName,
				SQLType:    typ,
				Kind:       sqliteKind(typ),
				Nullable:   notNull == 0 && pk == 0,
				HasDefault: dflt.Valid,
			})
			if pk > 0 {
				pks = append(pks, pkCol{pk, colName})
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		sort.Slice(pks, func(i, j int) bool { return pks[i].pos < pks[j].pos })
		for _, p := range pks {
			t.PrimaryKey = append(t.PrimaryKey, p.name)
		}
		// INTEGER PRIMARY KEY is SQLite's rowid: filled in automatically.
		if len(pks) == 1 {
			col := t.Column(pks[0].name)
			if strings.EqualFold(strings.TrimSpace(col.SQLType), "INTEGER") {
				col.AutoIncrement = true
			}
		}

		fkRows, err := conn.QueryContext(ctx, "PRAGMA foreign_key_list("+quoted+")")
		if err != nil {
			return nil, err
		}
		cols, _ := fkRows.Columns()
		for fkRows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := fkRows.Scan(ptrs...); err != nil {
				fkRows.Close()
				return nil, err
			}
			get := func(name string) string {
				for i, c := range cols {
					if c == name && vals[i] != nil {
						return fmt.Sprint(asString(vals[i]))
					}
				}
				return ""
			}
			c.addFK(get("id"), name, dbschema.ForeignKey{Column: get("from"), RefTable: get("table"), RefColumn: get("to")})
		}
		fkRows.Close()
		if err := fkRows.Err(); err != nil {
			return nil, err
		}
	}
	s := c.done()
	// A foreign key without a column ("REFERENCES outlets") means the primary key.
	for _, t := range s.Tables {
		for i := range t.ForeignKeys {
			fk := &t.ForeignKeys[i]
			if fk.RefColumn == "" {
				if ref := s.Table(fk.RefTable); ref != nil {
					fk.RefColumn = ref.SinglePrimaryKey()
				}
			}
		}
	}
	return s, nil
}

// sqliteKind follows SQLite's type affinity rules, with the common names
// people declare (BOOLEAN, DATETIME, JSON) picked out first.
func sqliteKind(declared string) dbschema.Kind {
	t := strings.ToUpper(declared)
	switch {
	case t == "":
		return dbschema.KindString
	case strings.HasPrefix(t, "BOOL"), strings.HasPrefix(strings.ReplaceAll(t, " ", ""), "TINYINT(1)"):
		// TINYINT(1): how Laravel (and MySQL habits) declare a yes/no.
		return dbschema.KindBool
	case strings.Contains(t, "DATETIME") || strings.Contains(t, "TIMESTAMP"):
		return dbschema.KindDateTime
	case strings.Contains(t, "DATE"):
		return dbschema.KindDate
	case t == "TIME":
		return dbschema.KindTime
	case strings.Contains(t, "JSON"):
		return dbschema.KindJSON
	case strings.Contains(t, "INT"):
		return dbschema.KindInt
	case strings.Contains(t, "CLOB"):
		return dbschema.KindText
	case strings.Contains(t, "CHAR") || strings.Contains(t, "TEXT"):
		// SQLite apps declare TEXT for short values like names, so it stays a one-line input.
		return dbschema.KindString
	case strings.Contains(t, "BLOB"):
		return dbschema.KindBinary
	case strings.Contains(t, "REAL") || strings.Contains(t, "FLOA") || strings.Contains(t, "DOUB") || strings.Contains(t, "NUM") || strings.Contains(t, "DEC"):
		return dbschema.KindDecimal
	}
	return dbschema.KindString
}

func mysqlSchema(ctx context.Context, conn *sql.DB) (*dbschema.Schema, error) {
	c := newCollector()
	rows, err := conn.QueryContext(ctx, `
		SELECT c.TABLE_NAME, c.COLUMN_NAME, c.COLUMN_TYPE, c.DATA_TYPE, c.IS_NULLABLE, c.COLUMN_DEFAULT, c.EXTRA, c.COLUMN_KEY, c.COLUMN_COMMENT, t.TABLE_COMMENT
		FROM information_schema.COLUMNS c
		JOIN information_schema.TABLES t ON t.TABLE_SCHEMA = c.TABLE_SCHEMA AND t.TABLE_NAME = c.TABLE_NAME
		WHERE c.TABLE_SCHEMA = DATABASE() AND t.TABLE_TYPE = 'BASE TABLE'
		ORDER BY c.TABLE_NAME, c.ORDINAL_POSITION`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var table, name, colType, dataType, nullable, extra, key, comment, tableComment string
		var dflt sql.NullString
		if err := rows.Scan(&table, &name, &colType, &dataType, &nullable, &dflt, &extra, &key, &comment, &tableComment); err != nil {
			return nil, err
		}
		col := &dbschema.Column{
			Name:          name,
			SQLType:       colType,
			Kind:          mysqlKind(dataType, colType),
			Nullable:      nullable == "YES",
			HasDefault:    dflt.Valid && !(strings.EqualFold(dflt.String, "NULL")), // MariaDB writes the default NULL as text
			AutoIncrement: strings.Contains(strings.ToLower(extra), "auto_increment"),
			Comment:       comment,
		}
		if col.Kind == dbschema.KindEnum {
			col.EnumValues = parseMySQLEnum(colType)
		}
		if strings.Contains(strings.ToUpper(extra), "DEFAULT_GENERATED") || strings.Contains(strings.ToUpper(extra), "GENERATED") {
			col.HasDefault = true
		}
		t := c.table(table)
		t.Comment = tableComment
		t.Columns = append(t.Columns, col)
		if key == "PRI" {
			t.PrimaryKey = append(t.PrimaryKey, name)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	fkRows, err := conn.QueryContext(ctx, `
		SELECT TABLE_NAME, COLUMN_NAME, REFERENCED_TABLE_NAME, REFERENCED_COLUMN_NAME, CONSTRAINT_NAME
		FROM information_schema.KEY_COLUMN_USAGE
		WHERE TABLE_SCHEMA = DATABASE() AND REFERENCED_TABLE_NAME IS NOT NULL AND REFERENCED_TABLE_SCHEMA = DATABASE()`)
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

func mysqlKind(dataType, colType string) dbschema.Kind {
	ct := strings.ToLower(colType)
	switch strings.ToLower(dataType) {
	case "tinyint":
		if strings.HasPrefix(ct, "tinyint(1)") {
			return dbschema.KindBool
		}
		return dbschema.KindInt
	case "bit":
		if ct == "bit(1)" {
			return dbschema.KindBool
		}
		return dbschema.KindInt
	case "smallint", "mediumint", "int", "integer", "bigint", "year":
		return dbschema.KindInt
	case "decimal", "numeric", "float", "double", "real":
		return dbschema.KindDecimal
	case "char", "varchar", "set":
		return dbschema.KindString
	case "tinytext", "text", "mediumtext", "longtext":
		return dbschema.KindText
	case "date":
		return dbschema.KindDate
	case "datetime", "timestamp":
		return dbschema.KindDateTime
	case "time":
		return dbschema.KindTime
	case "enum":
		return dbschema.KindEnum
	case "json":
		return dbschema.KindJSON
	case "binary", "varbinary", "tinyblob", "blob", "mediumblob", "longblob", "geometry", "point", "linestring", "polygon":
		return dbschema.KindBinary
	}
	return dbschema.KindString
}

// parseMySQLEnum reads enum('a','b”s') into [a b's].
func parseMySQLEnum(colType string) []string {
	start := strings.Index(colType, "(")
	end := strings.LastIndex(colType, ")")
	if start < 0 || end <= start {
		return nil
	}
	body := colType[start+1 : end]
	var out []string
	var cur strings.Builder
	inQuote := false
	for i := 0; i < len(body); i++ {
		ch := body[i]
		switch {
		case ch == '\'' && inQuote && i+1 < len(body) && body[i+1] == '\'':
			cur.WriteByte('\'')
			i++
		case ch == '\'':
			if inQuote {
				out = append(out, cur.String())
				cur.Reset()
			}
			inQuote = !inQuote
		case inQuote:
			cur.WriteByte(ch)
		}
	}
	return out
}

func postgresSchema(ctx context.Context, conn *sql.DB) (*dbschema.Schema, error) {
	enums := map[string][]string{}
	enumRows, err := conn.QueryContext(ctx, `
		SELECT t.typname, e.enumlabel
		FROM pg_type t JOIN pg_enum e ON e.enumtypid = t.oid
		JOIN pg_namespace n ON n.oid = t.typnamespace
		ORDER BY t.typname, e.enumsortorder`)
	if err != nil {
		return nil, err
	}
	for enumRows.Next() {
		var typ, label string
		if err := enumRows.Scan(&typ, &label); err != nil {
			enumRows.Close()
			return nil, err
		}
		enums[typ] = append(enums[typ], label)
	}
	enumRows.Close()

	c := newCollector()
	rows, err := conn.QueryContext(ctx, `
		SELECT c.table_name, c.column_name, c.data_type, c.udt_name, c.is_nullable, c.column_default, c.is_identity, c.is_generated,
			COALESCE(col_description(a.attrelid, a.attnum), ''), COALESCE(obj_description(a.attrelid, 'pg_class'), '')
		FROM information_schema.columns c
		JOIN pg_namespace pn ON pn.nspname = c.table_schema
		JOIN pg_class pc ON pc.relnamespace = pn.oid AND pc.relname = c.table_name
		JOIN pg_attribute a ON a.attrelid = pc.oid AND a.attname = c.column_name
		JOIN information_schema.tables t ON t.table_schema = c.table_schema AND t.table_name = c.table_name
		WHERE c.table_schema = current_schema() AND t.table_type = 'BASE TABLE'
		ORDER BY c.table_name, c.ordinal_position`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var table, name, dataType, udt, nullable, identity, generated, comment, tableComment string
		var dflt sql.NullString
		if err := rows.Scan(&table, &name, &dataType, &udt, &nullable, &dflt, &identity, &generated, &comment, &tableComment); err != nil {
			return nil, err
		}
		col := &dbschema.Column{
			Name:          name,
			SQLType:       dataType,
			Kind:          postgresKind(dataType, udt, enums),
			Nullable:      nullable == "YES",
			HasDefault:    dflt.Valid || identity == "YES" || generated == "ALWAYS",
			AutoIncrement: identity == "YES" || (dflt.Valid && strings.HasPrefix(dflt.String, "nextval(")),
			Comment:       comment,
		}
		if dataType == "USER-DEFINED" {
			col.SQLType = udt
			col.EnumValues = enums[udt]
		}
		t := c.table(table)
		t.Comment = tableComment
		t.Columns = append(t.Columns, col)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	pkRows, err := conn.QueryContext(ctx, `
		SELECT cl.relname, a.attname
		FROM pg_constraint con
		JOIN pg_class cl ON cl.oid = con.conrelid
		JOIN pg_namespace n ON n.oid = cl.relnamespace
		CROSS JOIN LATERAL unnest(con.conkey) WITH ORDINALITY AS k(attnum, pos)
		JOIN pg_attribute a ON a.attrelid = con.conrelid AND a.attnum = k.attnum
		WHERE con.contype = 'p' AND n.nspname = current_schema()
		ORDER BY cl.relname, k.pos`)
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
		SELECT con.conname, cl.relname, a.attname, fcl.relname, fa.attname, array_length(con.conkey, 1)
		FROM pg_constraint con
		JOIN pg_class cl ON cl.oid = con.conrelid
		JOIN pg_namespace n ON n.oid = cl.relnamespace
		JOIN pg_class fcl ON fcl.oid = con.confrelid
		JOIN pg_namespace fn ON fn.oid = fcl.relnamespace
		JOIN pg_attribute a ON a.attrelid = con.conrelid AND a.attnum = con.conkey[1]
		JOIN pg_attribute fa ON fa.attrelid = con.confrelid AND fa.attnum = con.confkey[1]
		WHERE con.contype = 'f' AND n.nspname = current_schema() AND fn.nspname = current_schema()`)
	if err != nil {
		return nil, err
	}
	defer fkRows.Close()
	for fkRows.Next() {
		var constraint, table, col, refTable, refCol string
		var n int
		if err := fkRows.Scan(&constraint, &table, &col, &refTable, &refCol, &n); err != nil {
			return nil, err
		}
		if n == 1 {
			c.addFK(constraint, table, dbschema.ForeignKey{Column: col, RefTable: refTable, RefColumn: refCol})
		}
	}
	if err := fkRows.Err(); err != nil {
		return nil, err
	}
	return c.done(), nil
}

func postgresKind(dataType, udt string, enums map[string][]string) dbschema.Kind {
	switch dataType {
	case "smallint", "integer", "bigint":
		return dbschema.KindInt
	case "numeric", "real", "double precision":
		return dbschema.KindDecimal
	case "money":
		// Spelled by the server's locale ("$1,234.50"): text, not a number.
		return dbschema.KindString
	case "boolean":
		return dbschema.KindBool
	case "character varying", "character", "text", "uuid", "citext", "inet", "cidr", "macaddr":
		// Postgres apps use text for short values too, so it stays a one-line input.
		return dbschema.KindString
	case "date":
		return dbschema.KindDate
	case "timestamp without time zone", "timestamp with time zone":
		return dbschema.KindDateTime
	case "time without time zone", "time with time zone":
		return dbschema.KindTime
	case "json", "jsonb":
		return dbschema.KindJSON
	case "bytea":
		return dbschema.KindBinary
	case "USER-DEFINED":
		if _, ok := enums[udt]; ok {
			return dbschema.KindEnum
		}
		if udt == "citext" {
			return dbschema.KindString
		}
	}
	return dbschema.KindString
}

func queryStrings(ctx context.Context, conn *sql.DB, q string) ([]string, error) {
	rows, err := conn.QueryContext(ctx, q)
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
		out = append(out, s)
	}
	return out, rows.Err()
}

func asString(v any) any {
	if b, ok := v.([]byte); ok {
		return string(b)
	}
	return v
}
