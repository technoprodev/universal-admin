package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/technoprodev/universal-admin/internal/db"
)

// QueryRows is how many rows a query shows; the CSV download has them all.
const QueryRows = 1000

var (
	// ErrQueryReadOnly: the statement changes data, and the config's query
	// setting is read.
	ErrQueryReadOnly = errors.New("queries here can only read, and this one changes data")
	// ErrQueryNeedsConfirm: the statement changes data, changes are allowed,
	// and the person hasn't confirmed yet.
	ErrQueryNeedsConfirm = errors.New("this query changes data")
)

// QueryTimeoutError is a query stopped for running too long.
type QueryTimeoutError struct{ After time.Duration }

func (e *QueryTimeoutError) Error() string {
	return fmt.Sprintf("the query was stopped after %s (query_timeout in the config)", e.After)
}

type QueryResult struct {
	Columns   []string `json:"columns"`
	Rows      [][]any  `json:"rows"`
	Truncated bool     `json:"truncated"`
	Changed   *int64   `json:"changed"`
	TookMS    int64    `json:"took_ms"`
}

// QueryOptions are the config's query settings and the person's answer.
type QueryOptions struct {
	Write        bool          // the config allows changes
	AllowChanges bool          // the person confirmed this one
	Timeout      time.Duration //
	Rows         int           // the most rows to return; QueryRows when 0
	Explain      bool          // show how the database would run it, without running it
}

// Query runs one statement. It always runs read-only first, so the database,
// not a guess at the SQL, decides whether it changes data. One that does runs
// again for real only when the config allows changes and the person said yes.
// Either way the account's own rights in the database still apply.
func (s *Store) Query(ctx context.Context, query string, o QueryOptions) (*QueryResult, error) {
	if o.Rows <= 0 {
		o.Rows = QueryRows
	}
	ctx, cancel := context.WithTimeout(ctx, o.Timeout)
	defer cancel()
	begin := time.Now()
	if o.Explain {
		return s.explain(ctx, query, o, begin)
	}
	if s.db.Driver == "sqlserver" {
		return s.sqlserverQuery(ctx, query, o, begin)
	}

	res, err := s.inTx(ctx, true, o.Timeout, func(tx *sql.Tx) (*QueryResult, error) {
		rows, err := tx.QueryContext(ctx, query)
		if err != nil {
			return nil, err
		}
		return readRows(rows, o.Rows)
	})
	if err != nil && db.IsReadOnlyRefusal(err) {
		switch {
		case !o.Write:
			return nil, ErrQueryReadOnly
		case !o.AllowChanges:
			return nil, ErrQueryNeedsConfirm
		}
		res, err = s.inTx(ctx, false, o.Timeout, func(tx *sql.Tx) (*QueryResult, error) {
			r, err := tx.ExecContext(ctx, query)
			if err != nil {
				return nil, err
			}
			n, _ := r.RowsAffected()
			return &QueryResult{Columns: []string{}, Rows: [][]any{}, Changed: &n}, nil
		})
	}
	// A query stopped by the time limit is reported as stopped, even when
	// the server answered anyway: MySQL's max_execution_time ends SLEEP()
	// with a result of 1 instead of an error.
	if err != nil || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, &QueryTimeoutError{o.Timeout}
		}
		return nil, s.queryError(err)
	}
	res.TookMS = time.Since(begin).Milliseconds()
	return res, nil
}

// sqlserverQuery is Query on SQL Server, which has no read-only
// transactions. The server itself says, before anything runs, whether the
// statement returns rows (sys.dm_exec_describe_first_result_set). One that
// does runs in a transaction that is always rolled back, so a change made
// along the way is undone. One that returns nothing is a change: it runs
// only when the config allows changes and the person said yes. When the
// server can't say, the statement runs rolled back, and is taken for a
// change if it returned no rows.
func (s *Store) sqlserverQuery(ctx context.Context, query string, o QueryOptions, begin time.Time) (*QueryResult, error) {
	returnsRows, known := s.sqlserverReturnsRows(ctx, query)
	if returnsRows || !known {
		res, err := s.tx(ctx, false, false, o.Timeout, func(tx *sql.Tx) (*QueryResult, error) {
			rows, err := tx.QueryContext(ctx, query)
			if err != nil {
				return nil, err
			}
			return readRows(rows, o.Rows)
		})
		if err != nil {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return nil, &QueryTimeoutError{o.Timeout}
			}
			return nil, s.queryError(err)
		}
		if returnsRows || len(res.Columns) > 0 {
			res.TookMS = time.Since(begin).Milliseconds()
			return res, nil
		}
	}
	switch {
	case !o.Write:
		return nil, ErrQueryReadOnly
	case !o.AllowChanges:
		return nil, ErrQueryNeedsConfirm
	}
	res, err := s.inTx(ctx, false, o.Timeout, func(tx *sql.Tx) (*QueryResult, error) {
		r, err := tx.ExecContext(ctx, query)
		if err != nil {
			return nil, err
		}
		n, _ := r.RowsAffected()
		return &QueryResult{Columns: []string{}, Rows: [][]any{}, Changed: &n}, nil
	})
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, &QueryTimeoutError{o.Timeout}
		}
		return nil, s.queryError(err)
	}
	res.TookMS = time.Since(begin).Milliseconds()
	return res, nil
}

// sqlserverReturnsRows asks SQL Server whether a statement's first result
// returns rows, without running it. known is false when the server can't
// tell (a temporary table, SQL built at run time) or reports an error.
func (s *Store) sqlserverReturnsRows(ctx context.Context, query string) (returnsRows, known bool) {
	rows, err := s.db.SQL.QueryContext(ctx, `SELECT error_number FROM sys.dm_exec_describe_first_result_set(@p1, NULL, 0)`, query)
	if err != nil {
		return false, false
	}
	defer rows.Close()
	for rows.Next() {
		var errNum sql.NullInt64
		if rows.Scan(&errNum) != nil || errNum.Valid {
			return false, false
		}
		returnsRows = true
	}
	return returnsRows, rows.Err() == nil
}

// QueryExport writes every row of a reading statement to a CSV or Excel
// sheet. It never changes data: one that would is refused.
func (s *Store) QueryExport(ctx context.Context, query string, timeout time.Duration, out Sheet) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if s.db.Driver == "sqlserver" {
		// Refused before it runs when the server says it returns no rows
		// (it would be rolled back all the same).
		if returnsRows, known := s.sqlserverReturnsRows(ctx, query); known && !returnsRows {
			return ErrQueryReadOnly
		}
	}
	_, err := s.inTx(ctx, true, timeout, func(tx *sql.Tx) (*QueryResult, error) {
		rows, err := tx.QueryContext(ctx, query)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		cols, err := rows.Columns()
		if err != nil {
			return nil, err
		}
		header := make([]any, len(cols))
		for i, c := range cols {
			header[i] = c
		}
		if err := out.Row(header); err != nil {
			return nil, err
		}
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		line := make([]any, len(cols))
		for rows.Next() {
			if err := rows.Scan(ptrs...); err != nil {
				return nil, err
			}
			for i, v := range vals {
				line[i] = plainValue(v)
			}
			if err := out.Row(line); err != nil {
				return nil, err
			}
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return nil, out.Close()
	})
	if err != nil {
		if db.IsReadOnlyRefusal(err) {
			return ErrQueryReadOnly
		}
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return &QueryTimeoutError{timeout}
		}
		return s.queryError(err)
	}
	return nil
}

// explain shows how the database would run a statement, without running
// it: EXPLAIN without ANALYZE only plans. Postgres and SQLite plan inside a
// read-only transaction. MySQL won't plan a change there, so it plans in one
// that is always rolled back, and with FORMAT=TRADITIONAL, which leaves no
// room for an ANALYZE (that would run it). SQL Server has no EXPLAIN: with
// SHOWPLAN_ALL on, a statement returns its plan instead of running.
func (s *Store) explain(ctx context.Context, query string, o QueryOptions, begin time.Time) (*QueryResult, error) {
	prefix := map[string]string{"sqlite": "EXPLAIN QUERY PLAN ", "mysql": "EXPLAIN FORMAT=TRADITIONAL "}[s.db.Driver]
	if prefix == "" {
		prefix = "EXPLAIN "
	}
	readOnly := s.db.Driver != "mysql"
	if s.db.Driver == "sqlserver" {
		prefix = ""
	}
	res, err := s.tx(ctx, readOnly, false, o.Timeout, func(tx *sql.Tx) (*QueryResult, error) {
		if s.db.Driver == "sqlserver" {
			if _, err := tx.ExecContext(ctx, "SET SHOWPLAN_ALL ON"); err != nil {
				return nil, err
			}
			defer tx.ExecContext(context.Background(), "SET SHOWPLAN_ALL OFF")
		}
		rows, err := tx.QueryContext(ctx, prefix+query)
		if err != nil {
			return nil, err
		}
		return readRows(rows, o.Rows)
	})
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, &QueryTimeoutError{o.Timeout}
		}
		return nil, s.queryError(err)
	}
	res.TookMS = time.Since(begin).Milliseconds()
	return res, nil
}

// inTx runs fn on one connection in a transaction that is read-only when
// asked, and rolled back unless it changed data on purpose.
func (s *Store) inTx(ctx context.Context, readOnly bool, timeout time.Duration, fn func(*sql.Tx) (*QueryResult, error)) (*QueryResult, error) {
	return s.tx(ctx, readOnly, !readOnly, timeout, fn)
}

// tx is inTx with the commit chosen apart: a transaction that may write but
// is rolled back all the same.
func (s *Store) tx(ctx context.Context, readOnly, commit bool, timeout time.Duration, fn func(*sql.Tx) (*QueryResult, error)) (*QueryResult, error) {
	conn, err := s.db.SQL.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if s.db.Driver == "mysql" {
		// When the request ends early (Stop on the query page, or the page
		// closed), MySQL's driver only drops the connection and the server
		// runs the query on. KILL QUERY ends it there too; the other
		// drivers cancel on the server by themselves.
		var id int64
		if err := conn.QueryRowContext(ctx, "SELECT CONNECTION_ID()").Scan(&id); err == nil {
			stop := context.AfterFunc(ctx, func() {
				_, _ = s.db.SQL.ExecContext(context.Background(), "KILL QUERY "+strconv.FormatInt(id, 10))
			})
			defer stop()
		}
	}

	opts := &sql.TxOptions{ReadOnly: readOnly}
	if s.db.Driver == "sqlserver" {
		// No read-only transactions: one asked for read-only is always
		// rolled back instead, so whatever it changed is undone.
		opts = nil
		if readOnly {
			commit = false
		}
	}
	if s.db.Driver == "sqlite" {
		// SQLite has no read-only transactions; query_only does the same
		// for the connection, and is switched back before it's reused.
		opts = nil
		if readOnly {
			if _, err := conn.ExecContext(ctx, "PRAGMA query_only = ON"); err != nil {
				return nil, err
			}
			defer conn.ExecContext(context.Background(), "PRAGMA query_only = OFF")
		}
	}
	tx, err := conn.BeginTx(ctx, opts)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	switch s.db.Driver {
	case "postgres":
		// The server stops it too, not only this side giving up waiting.
		if _, err := tx.ExecContext(ctx, "SET LOCAL statement_timeout = "+strconv.FormatInt(timeout.Milliseconds(), 10)); err != nil {
			return nil, err
		}
	case "mysql":
		if _, err := tx.ExecContext(ctx, "SET SESSION max_execution_time = "+strconv.FormatInt(timeout.Milliseconds(), 10)); err != nil {
			return nil, err
		}
	}
	res, err := fn(tx)
	if err != nil {
		return nil, err
	}
	if commit {
		if err := tx.Commit(); err != nil {
			return nil, err
		}
	}
	return res, nil
}

func readRows(rows *sql.Rows, limit int) (*QueryResult, error) {
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	res := &QueryResult{Columns: cols, Rows: [][]any{}}
	if cols == nil {
		res.Columns = []string{}
	}
	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	for rows.Next() {
		if len(res.Rows) == limit {
			res.Truncated = true
			break
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := make([]any, len(cols))
		for i, v := range vals {
			row[i] = plainValue(v)
		}
		res.Rows = append(res.Rows, row)
	}
	return res, rows.Err()
}

// plainValue turns a driver's value into one JSON can carry and people can
// read: text as text, times as "2006-01-02 15:04:05", bytes as a size.
func plainValue(v any) any {
	switch x := v.(type) {
	case nil, bool, int64, float64, string:
		return x
	case []byte:
		if utf8.Valid(x) {
			return string(x)
		}
		return fmt.Sprintf("(%d bytes)", len(x))
	case time.Time:
		if x.Hour() == 0 && x.Minute() == 0 && x.Second() == 0 && x.Nanosecond() == 0 {
			return x.Format("2006-01-02")
		}
		return x.Format("2006-01-02 15:04:05")
	case int32:
		return int64(x)
	case int16:
		return int64(x)
	case float32:
		return float64(x)
	}
	return fmt.Sprint(v)
}

// queryError keeps the database's own message for a mistake in the SQL (a
// typo is the person's to fix) but words a refusal of rights plainly.
func (s *Store) queryError(err error) error {
	if db.IsDenied(err) {
		return ErrDenied
	}
	return &ValidationError{Message: err.Error()}
}
