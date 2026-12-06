package db

import "context"

// TableStats is how big a table is: its rows, and its size on disk in bytes
// (0 when the database doesn't say).
type TableStats struct {
	Rows      int64 `json:"rows"`
	Estimated bool  `json:"estimated"` // Rows is the database's own estimate, not a count
	Bytes     int64 `json:"bytes"`
}

// exactBelow is the estimate under which a table is counted exactly: a
// count is quick there, and an estimate of a small table is often wrong.
const exactBelow = 50000

// Stats reads every table's size: the database's own estimate of its rows
// (instant on big tables), counted exactly where the table is small or the
// database has no estimate. Tables the account can't read are left out.
func (d *DB) Stats(ctx context.Context, tables []string) (map[string]TableStats, error) {
	out := map[string]TableStats{}
	want := map[string]bool{}
	for _, t := range tables {
		want[t] = true
	}
	var q string
	switch d.Driver {
	case "mysql":
		q = `SELECT TABLE_NAME, COALESCE(TABLE_ROWS, -1), COALESCE(DATA_LENGTH + INDEX_LENGTH, 0) FROM information_schema.TABLES WHERE TABLE_SCHEMA = DATABASE() AND TABLE_TYPE = 'BASE TABLE'`
	case "postgres":
		q = `SELECT c.relname, c.reltuples::bigint, pg_total_relation_size(c.oid) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE c.relkind IN ('r', 'p') AND n.nspname = current_schema()`
	case "sqlserver":
		// The rows SQL Server keeps per table (exact for a heap or a
		// clustered index), and its pages of 8 KB.
		q = `SELECT t.name,
			CAST(ISNULL((SELECT SUM(p.rows) FROM sys.partitions p WHERE p.object_id = t.object_id AND p.index_id IN (0, 1)), -1) AS BIGINT),
			CAST(ISNULL((SELECT SUM(a.total_pages) FROM sys.partitions p JOIN sys.allocation_units a ON a.container_id = p.partition_id WHERE p.object_id = t.object_id), 0) * 8192 AS BIGINT)
			FROM sys.tables t WHERE t.schema_id = SCHEMA_ID()`
	default:
		// SQLite keeps no estimate, and its size per table needs dbstat,
		// which not every build has.
		q = `SELECT name, -1, COALESCE((SELECT SUM(pgsize) FROM dbstat WHERE dbstat.name = m.name), 0) FROM sqlite_master m WHERE type = 'table'`
	}
	rows, err := d.SQL.QueryContext(ctx, q)
	if err != nil {
		// No size to read here (SQLite without dbstat, an account SQL Server
		// won't show sizes to): the names alone, counted below.
		switch d.Driver {
		case "sqlite":
			rows, err = d.SQL.QueryContext(ctx, `SELECT name, -1, 0 FROM sqlite_master WHERE type = 'table'`)
		case "sqlserver":
			rows, err = d.SQL.QueryContext(ctx, `SELECT name, CAST(-1 AS BIGINT), CAST(0 AS BIGINT) FROM sys.tables WHERE schema_id = SCHEMA_ID()`)
		}
	}
	if err != nil {
		return nil, err
	}
	type est struct {
		name        string
		rows, bytes int64
	}
	var found []est
	for rows.Next() {
		var e est
		if err := rows.Scan(&e.name, &e.rows, &e.bytes); err != nil {
			rows.Close()
			return nil, err
		}
		if want[e.name] {
			found = append(found, e)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, e := range found {
		s := TableStats{Rows: e.rows, Estimated: true, Bytes: e.bytes}
		if e.rows < exactBelow {
			var n int64
			err := d.SQL.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+d.Quote(e.name)).Scan(&n)
			if err == nil {
				s.Rows, s.Estimated = n, false
			} else if e.rows < 0 {
				continue // no estimate and no count: leave it out
			}
		}
		out[e.name] = s
	}
	return out, nil
}
