package store

import (
	"bufio"
	"context"
	"database/sql"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/technoprodev/universal-admin/internal/db"
	"github.com/technoprodev/universal-admin/internal/dbschema"
)

// dumpBatch is how many rows one INSERT carries.
const dumpBatch = 100

// Dump writes tables as a SQL file that makes them again, with every row,
// in the same kind of database: names, or every table (and the views) when
// names is empty. Every table's rows come from one moment where the
// database can (see db.Snapshot).
// It reads like the query page does (every column the account may read,
// hidden ones too, or the file couldn't be loaded back), so the API offers
// it only where the query page is on. Tables come in link order, and links
// are checked only once everything is in.
func (s *Store) Dump(ctx context.Context, names []string, w io.Writer) error {
	var tables []*dbschema.Table
	if len(names) == 0 {
		tables = s.schema.Tables
	} else {
		for _, n := range names {
			t := s.schema.Table(n)
			if t == nil {
				return ErrNotFound
			}
			tables = append(tables, t)
		}
	}
	tables = linkOrder(tables)

	type part struct {
		t   *dbschema.Table
		ddl *db.TableDDL
	}
	var parts []part
	var skipped []string
	for _, t := range tables {
		if m := s.Model.Table(t.Name); m != nil && !m.Permissions.Read {
			skipped = append(skipped, t.Name+": this account may not read it")
			continue
		}
		ddl, err := s.db.DDL(ctx, t)
		if err != nil {
			if len(names) > 0 {
				return s.dbError(err)
			}
			skipped = append(skipped, t.Name+": "+err.Error())
			continue
		}
		parts = append(parts, part{t, ddl})
	}

	var views []string
	if len(names) == 0 {
		v, err := s.db.ViewsSQL(ctx)
		if err != nil {
			skipped = append(skipped, "the views: "+err.Error())
		}
		views = v
	}
	var read querier = s.db.SQL
	tx, oneMoment := s.db.Snapshot(ctx)
	if oneMoment {
		defer tx.Rollback()
		read = tx
	}

	out := bufio.NewWriterSize(w, 64<<10)
	line := func(parts ...string) { out.WriteString(strings.Join(parts, "") + "\n") }
	engine := map[string]string{"sqlite": "SQLite", "mysql": "MySQL", "postgres": "PostgreSQL", "sqlserver": "SQL Server"}[s.db.Driver]
	line("-- Tables and rows from a ", engine, " database, by Universal Admin, ", time.Now().UTC().Format("2006-01-02 15:04 UTC"))
	line("-- Load it into an empty ", engine, " database.")
	if !oneMoment {
		line("-- Read table by table: rows changed meanwhile may not agree across tables.")
	}
	for _, sk := range skipped {
		line("-- Left out: ", sk)
	}
	line()
	for _, l := range s.db.DumpStart() {
		line(l)
	}
	seen := map[string]bool{}
	for _, p := range parts {
		for _, b := range p.ddl.Before {
			if !seen[b] {
				seen[b] = true
				line(b)
			}
		}
	}
	for _, p := range parts {
		line()
		for _, c := range p.ddl.Create {
			line(c)
		}
	}
	for _, p := range parts {
		if err := s.dumpRows(ctx, read, p.t, p.ddl, out); err != nil {
			out.Flush()
			return err
		}
	}
	var after []string
	for _, p := range parts {
		after = append(after, p.ddl.After...)
	}
	if len(after) > 0 {
		line()
		for _, a := range after {
			line(a)
		}
	}
	if len(views) > 0 {
		line()
		for _, v := range views {
			line(v)
		}
	}
	for _, l := range s.db.DumpEnd() {
		line(l)
	}
	return out.Flush()
}

// dumpRows writes a table's rows as INSERTs, in key order.
// querier reads rows, from the database or from a transaction.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func (s *Store) dumpRows(ctx context.Context, read querier, t *dbschema.Table, ddl *db.TableDDL, out *bufio.Writer) error {
	var cols []*dbschema.Column
	for _, c := range t.Columns {
		if !ddl.Generated[c.Name] {
			cols = append(cols, c)
		}
	}
	if len(cols) == 0 {
		return nil
	}
	q := s.db.NewQuery().Write("SELECT ")
	names := make([]string, len(cols))
	for i, c := range cols {
		if i > 0 {
			q.Write(", ")
		}
		q.Write(s.column(t.Name, "t", c.Name))
		names[i] = s.db.Quote(c.Name)
	}
	q.Write(" FROM ", s.db.Quote(t.Name), " t")
	order := ""
	if len(t.PrimaryKey) > 0 {
		keys := make([]string, len(t.PrimaryKey))
		for i, k := range t.PrimaryKey {
			keys[i] = "t." + s.db.Quote(k)
		}
		order = " ORDER BY " + strings.Join(keys, ", ")
	}
	q.Write(order)
	rows, err := read.QueryContext(ctx, q.SQL(), q.Args...)
	if err != nil {
		return s.dbError(err)
	}
	defer rows.Close()

	head := "INSERT INTO " + s.db.Quote(t.Name) + " (" + strings.Join(names, ", ") + ") VALUES\n"
	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	n := 0
	started := false
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return s.dbError(err)
		}
		if !started {
			started = true
			out.WriteString("\n")
			if ddl.Identity {
				out.WriteString("SET IDENTITY_INSERT " + s.db.Quote(t.Name) + " ON;\n")
			}
		}
		if n%dumpBatch == 0 {
			if n > 0 {
				out.WriteString(";\n")
			}
			out.WriteString(head)
		} else {
			out.WriteString(",\n")
		}
		out.WriteString("(")
		for i, c := range cols {
			if i > 0 {
				out.WriteString(", ")
			}
			out.WriteString(s.db.Literal(c.Kind, c.SQLType, vals[i]))
		}
		out.WriteString(")")
		n++
	}
	if err := rows.Err(); err != nil {
		return s.dbError(err)
	}
	if n > 0 {
		out.WriteString(";\n")
		if ddl.Identity {
			out.WriteString("SET IDENTITY_INSERT " + s.db.Quote(t.Name) + " OFF;\n")
		}
	}
	return nil
}

// linkOrder puts each table after the tables it links to, where it can (a
// loop of links keeps its tables in name order).
func linkOrder(tables []*dbschema.Table) []*dbschema.Table {
	in := map[string]*dbschema.Table{}
	for _, t := range tables {
		in[t.Name] = t
	}
	sorted := append([]*dbschema.Table(nil), tables...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Name < sorted[j].Name })
	done := map[string]bool{}
	visiting := map[string]bool{}
	var out []*dbschema.Table
	var visit func(t *dbschema.Table)
	visit = func(t *dbschema.Table) {
		if done[t.Name] || visiting[t.Name] {
			return
		}
		visiting[t.Name] = true
		for _, fk := range t.ForeignKeys {
			if ref := in[fk.RefTable]; ref != nil && ref != t {
				visit(ref)
			}
		}
		visiting[t.Name] = false
		done[t.Name] = true
		out = append(out, t)
	}
	for _, t := range sorted {
		visit(t)
	}
	return out
}
