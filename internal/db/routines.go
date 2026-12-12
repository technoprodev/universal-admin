package db

import (
	"context"
	"strings"
)

// Routine is code kept in the database: a trigger on a table, a procedure,
// or a function, with its definition in the database's own words.
type Routine struct {
	Kind       string `json:"kind"`  // trigger, procedure or function
	Name       string `json:"name"`  //
	Table      string `json:"table"` // a trigger's table; "" otherwise
	Definition string `json:"definition"`
}

// Routines lists the triggers, procedures and functions of the database
// (its current schema), for reading: the ones an extension brought along
// are left out. SQLite has triggers only.
func (d *DB) Routines(ctx context.Context) ([]Routine, error) {
	var q string
	switch d.Driver {
	case "sqlite":
		q = `SELECT 'trigger', name, tbl_name, sql FROM sqlite_master WHERE type = 'trigger' AND sql IS NOT NULL ORDER BY tbl_name, name`
	case "postgres":
		q = `SELECT 'trigger', t.tgname, c.relname, pg_get_triggerdef(t.oid, true)
			FROM pg_trigger t JOIN pg_class c ON c.oid = t.tgrelid JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE NOT t.tgisinternal AND n.nspname = current_schema()
			UNION ALL
			SELECT CASE p.prokind WHEN 'p' THEN 'procedure' ELSE 'function' END, p.proname, '', pg_get_functiondef(p.oid)
			FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
			WHERE n.nspname = current_schema() AND p.prokind IN ('f', 'p')
			  AND NOT EXISTS (SELECT 1 FROM pg_depend dep WHERE dep.objid = p.oid AND dep.deptype = 'e')
			ORDER BY 1 DESC, 3, 2`
	case "mysql":
		q = `SELECT 'trigger', TRIGGER_NAME, EVENT_OBJECT_TABLE,
				CONCAT('CREATE TRIGGER ', TRIGGER_NAME, ' ', ACTION_TIMING, ' ', EVENT_MANIPULATION, ' ON ', EVENT_OBJECT_TABLE, ' FOR EACH ROW ', ACTION_STATEMENT)
			FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA = DATABASE()
			UNION ALL
			SELECT LOWER(ROUTINE_TYPE), ROUTINE_NAME, '', COALESCE(ROUTINE_DEFINITION, '')
			FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA = DATABASE()
			ORDER BY 1 DESC, 3, 2`
	case "sqlserver":
		q = `SELECT CASE o.type WHEN 'TR' THEN 'trigger' WHEN 'P' THEN 'procedure' ELSE 'function' END,
				o.name, COALESCE(OBJECT_NAME(o.parent_object_id), ''), COALESCE(m.definition, '')
			FROM sys.objects o JOIN sys.sql_modules m ON m.object_id = o.object_id
			WHERE o.schema_id = SCHEMA_ID() AND o.type IN ('TR', 'P', 'FN', 'IF', 'TF') AND o.is_ms_shipped = 0
			ORDER BY 1 DESC, 3, 2`
	default:
		return []Routine{}, nil
	}
	rows, err := d.SQL.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Routine{}
	for rows.Next() {
		var r Routine
		if err := rows.Scan(&r.Kind, &r.Name, &r.Table, &r.Definition); err != nil {
			return nil, err
		}
		r.Definition = strings.TrimSpace(r.Definition)
		out = append(out, r)
	}
	return out, rows.Err()
}
