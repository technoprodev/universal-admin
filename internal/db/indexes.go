package db

import (
	"context"
	"database/sql"
	"strings"

	"github.com/technoprodev/universal-admin/internal/dbschema"
)

// readIndexes adds each table's indexes to s, in name order.
func (d *DB) readIndexes(ctx context.Context, s *dbschema.Schema) error {
	switch d.Driver {
	case "sqlite":
		return sqliteIndexes(ctx, d.SQL, s)
	case "sqlserver":
		return indexRows(ctx, d.SQL, s, sqlserverIndexes)
	case "mysql":
		return indexRows(ctx, d.SQL, s, `
			SELECT TABLE_NAME, INDEX_NAME, NON_UNIQUE = 0, INDEX_NAME = 'PRIMARY', FALSE, COALESCE(COLUMN_NAME, '(expression)')
			FROM information_schema.STATISTICS
			WHERE TABLE_SCHEMA = DATABASE()
			ORDER BY TABLE_NAME, INDEX_NAME, SEQ_IN_INDEX`)
	default:
		return indexRows(ctx, d.SQL, s, `
			SELECT t.relname, i.relname, ix.indisunique, ix.indisprimary, ix.indpred IS NOT NULL, COALESCE(a.attname, '(expression)')
			FROM pg_index ix
			JOIN pg_class t ON t.oid = ix.indrelid
			JOIN pg_class i ON i.oid = ix.indexrelid
			JOIN pg_namespace n ON n.oid = t.relnamespace
			CROSS JOIN LATERAL unnest(ix.indkey) WITH ORDINALITY AS k(attnum, pos)
			LEFT JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum = k.attnum AND k.attnum > 0
			WHERE n.nspname = current_schema()
			ORDER BY t.relname, i.relname, k.pos`)
	}
}

// indexRows reads one row per indexed column: table, index, unique,
// primary, partial, column.
func indexRows(ctx context.Context, conn *sql.DB, s *dbschema.Schema, q string) error {
	rows, err := conn.QueryContext(ctx, q)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var table, name, col string
		var unique, primary, partial bool
		if err := rows.Scan(&table, &name, &unique, &primary, &partial, &col); err != nil {
			return err
		}
		t := s.Table(table)
		if t == nil {
			continue
		}
		if n := len(t.Indexes); n > 0 && t.Indexes[n-1].Name == name {
			t.Indexes[n-1].Columns = append(t.Indexes[n-1].Columns, col)
			continue
		}
		t.Indexes = append(t.Indexes, dbschema.Index{Name: name, Columns: []string{col}, Unique: unique, Primary: primary, Partial: partial})
	}
	return rows.Err()
}

func sqliteIndexes(ctx context.Context, conn *sql.DB, s *dbschema.Schema) error {
	for _, t := range s.Tables {
		quoted := `"` + strings.ReplaceAll(t.Name, `"`, `""`) + `"`
		list, err := conn.QueryContext(ctx, "PRAGMA index_list("+quoted+")")
		if err != nil {
			return err
		}
		var found []dbschema.Index
		for list.Next() {
			var seq, unique, partial int
			var name, origin string
			if err := list.Scan(&seq, &name, &unique, &origin, &partial); err != nil {
				list.Close()
				return err
			}
			found = append(found, dbschema.Index{Name: name, Unique: unique == 1, Primary: origin == "pk", Partial: partial == 1})
		}
		list.Close()
		if err := list.Err(); err != nil {
			return err
		}
		for i := range found {
			cols, err := conn.QueryContext(ctx, `PRAGMA index_info("`+strings.ReplaceAll(found[i].Name, `"`, `""`)+`")`)
			if err != nil {
				return err
			}
			for cols.Next() {
				var seqno, cid int
				var name sql.NullString
				if err := cols.Scan(&seqno, &cid, &name); err != nil {
					cols.Close()
					return err
				}
				col := name.String
				if !name.Valid {
					col = "(expression)"
				}
				found[i].Columns = append(found[i].Columns, col)
			}
			cols.Close()
		}
		// SQLite's own key on INTEGER PRIMARY KEY is the rowid, with no index.
		if pk := t.SinglePrimaryKey(); pk != "" && t.Column(pk).AutoIncrement {
			found = append([]dbschema.Index{{Name: "(rowid)", Columns: []string{pk}, Unique: true, Primary: true}}, found...)
		}
		sortIndexes(found)
		t.Indexes = found
	}
	return nil
}

// sortIndexes puts the primary key first, then the rest by name.
func sortIndexes(ix []dbschema.Index) {
	for i := 1; i < len(ix); i++ {
		for j := i; j > 0 && less(ix[j], ix[j-1]); j-- {
			ix[j], ix[j-1] = ix[j-1], ix[j]
		}
	}
}

func less(a, b dbschema.Index) bool {
	if a.Primary != b.Primary {
		return a.Primary
	}
	return a.Name < b.Name
}
