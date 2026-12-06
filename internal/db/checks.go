package db

import (
	"context"
	"database/sql"
	"regexp"
	"strings"

	"github.com/technoprodev/universal-admin/internal/dbschema"
)

// readChecks adds each table's CHECK constraints to s, and to a text
// column the list of values a check allows, when it names them: status IN
// ('placed', 'paid', 'refunded') makes Status a choice of those three.
func (d *DB) readChecks(ctx context.Context, s *dbschema.Schema) error {
	var err error
	switch d.Driver {
	case "sqlite":
		err = sqliteChecks(ctx, d.SQL, s)
	case "mysql":
		// MySQL lists checks from 8.0.16 and MariaDB from 10.2; an older
		// server has no such table, and no checks either.
		if checkRows(ctx, d.SQL, s, `
			SELECT tc.TABLE_NAME, cc.CONSTRAINT_NAME, cc.CHECK_CLAUSE
			FROM information_schema.CHECK_CONSTRAINTS cc
			JOIN information_schema.TABLE_CONSTRAINTS tc ON tc.CONSTRAINT_SCHEMA = cc.CONSTRAINT_SCHEMA
				AND tc.CONSTRAINT_NAME = cc.CONSTRAINT_NAME AND tc.CONSTRAINT_TYPE = 'CHECK'
			WHERE cc.CONSTRAINT_SCHEMA = DATABASE()
			ORDER BY tc.TABLE_NAME, cc.CONSTRAINT_NAME`) != nil {
			return nil
		}
		// MySQL hands the condition back with its quotes escaped:
		// (`status` in (_utf8mb4\'placed\',_utf8mb4\'paid\')).
		for _, t := range s.Tables {
			for i := range t.Checks {
				t.Checks[i].Expr = checkBody(strings.ReplaceAll(t.Checks[i].Expr, `\'`, `'`))
			}
		}
	case "sqlserver":
		err = checkRows(ctx, d.SQL, s, `
			SELECT t.name, cc.name, ISNULL(cc.definition, '')
			FROM sys.check_constraints cc
			JOIN sys.tables t ON t.object_id = cc.parent_object_id
			WHERE t.schema_id = SCHEMA_ID()
			ORDER BY t.name, cc.name`)
		// SQL Server keeps status IN ('a', 'b') as ([status]='b' OR
		// [status]='a'), the list backwards: written back as the IN it was.
		for _, t := range s.Tables {
			for i, ck := range t.Checks {
				if col, values := equalsChain(ck.Expr); col != "" {
					quoted := make([]string, len(values))
					for j, v := range values {
						quoted[len(values)-1-j] = "'" + strings.ReplaceAll(v, "'", "''") + "'"
					}
					t.Checks[i].Expr = "[" + col + "] IN (" + strings.Join(quoted, ", ") + ")"
				}
				t.Checks[i].Expr = tidySQLServer(t.Checks[i].Expr)
			}
		}
	default:
		err = checkRows(ctx, d.SQL, s, `
			SELECT cl.relname, con.conname, pg_get_constraintdef(con.oid)
			FROM pg_constraint con
			JOIN pg_class cl ON cl.oid = con.conrelid
			JOIN pg_namespace n ON n.oid = cl.relnamespace
			WHERE con.contype = 'c' AND n.nspname = current_schema()
			ORDER BY cl.relname, con.conname`)
	}
	if err != nil {
		return err
	}
	for _, t := range s.Tables {
		for _, ck := range t.Checks {
			for name, values := range checkValues(ck.Expr) {
				col := t.Column(name)
				if col != nil && col.CheckValues == nil && (col.Kind == dbschema.KindString || col.Kind == dbschema.KindText) {
					col.CheckValues = values
				}
			}
		}
	}
	return nil
}

func checkRows(ctx context.Context, conn *sql.DB, s *dbschema.Schema, q string) error {
	rows, err := conn.QueryContext(ctx, q)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var table, name, expr string
		if err := rows.Scan(&table, &name, &expr); err != nil {
			return err
		}
		if t := s.Table(table); t != nil && expr != "" { // "": a condition the account may not read (SQL Server)
			t.Checks = append(t.Checks, dbschema.Check{Name: name, Expr: checkBody(expr)})
		}
	}
	return rows.Err()
}

// checkBody drops Postgres's "CHECK (...)" wrapping and the outer brackets
// every database adds, leaving the condition as written.
func checkBody(expr string) string {
	expr = strings.TrimSpace(expr)
	if len(expr) > 5 && strings.EqualFold(expr[:5], "CHECK") {
		expr = strings.TrimSpace(expr[5:])
		expr = strings.TrimSpace(strings.TrimSuffix(expr, "NOT VALID"))
	}
	for len(expr) > 1 && expr[0] == '(' && closing(expr, 0) == len(expr)-1 {
		expr = strings.TrimSpace(expr[1 : len(expr)-1])
	}
	return expr
}

// sqliteChecks reads the checks out of each table's CREATE TABLE text,
// the only place SQLite keeps them.
func sqliteChecks(ctx context.Context, conn *sql.DB, s *dbschema.Schema) error {
	rows, err := conn.QueryContext(ctx, `SELECT name, COALESCE(sql, '') FROM sqlite_master WHERE type = 'table'`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var table, create string
		if err := rows.Scan(&table, &create); err != nil {
			return err
		}
		if t := s.Table(table); t != nil {
			t.Checks = append(t.Checks, createChecks(create)...)
		}
	}
	return rows.Err()
}

var constraintName = regexp.MustCompile("(?i)CONSTRAINT\\s+[\"`\\[]?(\\w+)[\"`\\]]?\\s*$")

// createChecks finds each CHECK (...) in a CREATE TABLE statement, with
// the CONSTRAINT name before it when there is one.
func createChecks(create string) []dbschema.Check {
	var out []dbschema.Check
	upper := strings.ToUpper(create)
	for i := 0; i < len(create); i++ {
		switch create[i] {
		case '\'', '"', '`':
			i = skipQuoted(create, i)
			continue
		}
		if !strings.HasPrefix(upper[i:], "CHECK") || (i > 0 && isWord(create[i-1])) {
			continue
		}
		j := i + 5
		for j < len(create) && (create[j] == ' ' || create[j] == '\t' || create[j] == '\n' || create[j] == '\r') {
			j++
		}
		if j >= len(create) || create[j] != '(' {
			continue
		}
		end := closing(create, j)
		if end < 0 {
			break
		}
		ck := dbschema.Check{Expr: checkBody(create[j : end+1])}
		if m := constraintName.FindStringSubmatch(create[:i]); m != nil {
			ck.Name = m[1]
		}
		out = append(out, ck)
		i = end
	}
	return out
}

// closing is the index of the bracket that closes the one at open,
// skipping quoted text; -1 when it never closes.
func closing(s string, open int) int {
	depth := 0
	for i := open; i < len(s); i++ {
		switch s[i] {
		case '\'', '"', '`':
			i = skipQuoted(s, i)
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// skipQuoted is the index of the quote that ends the quoted text starting
// at i (a doubled quote stays inside).
func skipQuoted(s string, i int) int {
	q := s[i]
	for j := i + 1; j < len(s); j++ {
		if s[j] == '\\' && q == '\'' {
			j++
			continue
		}
		if s[j] == q {
			if j+1 < len(s) && s[j+1] == q {
				j++
				continue
			}
			return j
		}
	}
	return len(s)
}

func isWord(b byte) bool {
	return b == '_' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

var (
	// status IN ('a', 'b'), as SQLite and MySQL write it (MySQL with a
	// charset before each value: _utf8mb4'a').
	inList = regexp.MustCompile("(?i)(\\bNOT\\s+)?[\"`\\[]?(\\w+)[\"`\\]]?\\s+IN\\s*\\(([^()]*)\\)")
	// Postgres: ((status)::text = ANY ((ARRAY['a'::character varying, ...])::text[]))
	anyList    = regexp.MustCompile("(?i)\\(*\"?(\\w+)\"?\\)*(?:::[\\w ]+?)?\\s*=\\s*ANY\\s*\\(+ARRAY\\[([^\\]]*)\\]")
	quotedItem = regexp.MustCompile(`^(?:_\w+|N)?'((?:[^'\\]|''|\\.)*)'(?:::[\w ]+)?$`)
	// SQL Server writes status IN ('a', 'b') back as ([status]='a' OR [status]='b').
	equalsItem = regexp.MustCompile("^[\\s(]*[\"`\\[]?(\\w+)[\"`\\]]?[\\s)]*=\\s*(N?'(?:[^']|'')*')[\\s)]*$")
	orWord     = regexp.MustCompile(`(?i)\bOR\b`)
	isNull     = regexp.MustCompile("(?i)^[\\s(]*[\"`\\[]?\\w+[\"`\\]]?[\\s)]*IS\\s+NULL[\\s)]*$")
)

// checkValues reads the value lists a check condition allows, by column:
// status IN ('placed', 'paid') gives {status: [placed paid]}. A list
// of anything but plain text, NOT IN, or an OR other than "or empty"
// gives nothing: the check then means more than "one of these".
func checkValues(expr string) map[string][]string {
	if col, values := equalsChain(expr); col != "" {
		return map[string][]string{col: values}
	}
	others := 0
	for _, part := range orWord.Split(stripQuoted(expr), -1) {
		if !isNull.MatchString(part) {
			others++
		}
	}
	if others > 1 {
		return nil
	}
	out := map[string][]string{}
	for _, m := range inList.FindAllStringSubmatch(expr, -1) {
		if m[1] != "" || strings.EqualFold(m[2], "NOT") {
			continue
		}
		if values := listValues(m[3]); values != nil {
			out[m[2]] = values
		}
	}
	for _, m := range anyList.FindAllStringSubmatch(expr, -1) {
		if values := listValues(m[2]); values != nil {
			out[m[1]] = values
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

var (
	bracketName  = regexp.MustCompile(`\[(\w+)\]`)
	bracketValue = regexp.MustCompile(`\((-?\d+(?:\.\d+)?|N?'(?:[^']|'')*')\)`)
	comparison   = regexp.MustCompile(`\s*(>=|<=|<>|!=|=|>|<)\s*`)
)

// tidySQLServer writes a condition the way people do, from the way SQL
// Server keeps it: ([total]>(0)) becomes total > 0. Quoted text stays as
// it is.
func tidySQLServer(expr string) string {
	var b strings.Builder
	start := 0
	tidy := func(part string) string {
		part = bracketName.ReplaceAllString(part, "$1")
		return comparison.ReplaceAllString(part, " $1 ")
	}
	expr = bracketValue.ReplaceAllString(expr, "$1")
	for i := 0; i < len(expr); i++ {
		if expr[i] != '\'' {
			continue
		}
		end := skipQuoted(expr, i)
		if end >= len(expr) {
			end = len(expr) - 1
		}
		b.WriteString(tidy(expr[start:i]))
		b.WriteString(expr[i : end+1])
		start, i = end+1, end
	}
	b.WriteString(tidy(expr[start:]))
	return checkBody(b.String())
}

// equalsChain reads a check made only of one column equal to one of
// several texts, joined by OR (and "or empty"): SQL Server's way of keeping
// status IN ('a', 'b'). "" when the check is anything else.
func equalsChain(expr string) (string, []string) {
	col := ""
	var values []string
	for _, part := range splitOr(expr) {
		if isNull.MatchString(part) {
			continue
		}
		m := equalsItem.FindStringSubmatch(part)
		if m == nil || (col != "" && !strings.EqualFold(m[1], col)) {
			return "", nil
		}
		col = m[1]
		v := listValues(m[2])
		if v == nil {
			return "", nil
		}
		values = append(values, v...)
	}
	if len(values) < 2 {
		return "", nil
	}
	return col, values
}

// splitOr splits a condition at its ORs, not at ORs inside quotes.
func splitOr(expr string) []string {
	// Quoted text blanked out at the same length, so positions line up.
	b := []byte(expr)
	for i := 0; i < len(b); i++ {
		if b[i] == '\'' {
			end := skipQuoted(expr, i)
			for j := i + 1; j < end && j < len(b); j++ {
				b[j] = ' '
			}
			i = end
		}
	}
	blank := string(b)
	var out []string
	start := 0
	for _, loc := range orWord.FindAllStringIndex(blank, -1) {
		out = append(out, expr[start:loc[0]])
		start = loc[1]
	}
	return append(out, expr[start:])
}

// listValues reads 'a', 'b”s' into [a b's]; nil when an item isn't text.
func listValues(list string) []string {
	var out []string
	for _, item := range splitItems(list) {
		m := quotedItem.FindStringSubmatch(strings.TrimSpace(item))
		if m == nil {
			return nil
		}
		v := strings.ReplaceAll(m[1], "''", "'")
		v = strings.ReplaceAll(v, `\'`, "'")
		out = append(out, v)
	}
	return out
}

// splitItems splits a list at its commas, not at commas inside quotes.
func splitItems(list string) []string {
	var out []string
	start := 0
	for i := 0; i < len(list); i++ {
		switch list[i] {
		case '\'':
			i = skipQuoted(list, i)
		case ',':
			out = append(out, list[start:i])
			start = i + 1
		}
	}
	return append(out, list[start:])
}

// stripQuoted blanks out quoted text, so words inside values don't count.
func stripQuoted(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\'' {
			i = skipQuoted(s, i)
			b.WriteString("''")
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
