//go:build js && wasm

package db

// In the browser (universaladmin.dev/try), SQLite is the official
// WebAssembly build. The page loads it and opens the visitor's file before
// this program starts, at globalThis.uaSQLite (the sqlite3 module) and
// globalThis.uaDB (an open oo1.DB). This driver runs statements on that
// database, so everything above it (the store, the API) is the same code as
// the program's.

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"syscall/js"
	"time"
)

func init() { sql.Register("sqlite", jsDriver{}) }

type jsDriver struct{}

func (jsDriver) Open(string) (driver.Conn, error) {
	db := js.Global().Get("uaDB")
	if db.IsUndefined() || db.IsNull() {
		return nil, errors.New("no database is open in this page")
	}
	sqlite := js.Global().Get("uaSQLite")
	c := &jsConn{db: db, capi: sqlite.Get("capi"), bigInt: js.Global().Get("BigInt")}
	if _, err := c.ExecContext(context.Background(), "PRAGMA foreign_keys = ON", nil); err != nil {
		return nil, err
	}
	return c, nil
}

type jsConn struct {
	db, capi, bigInt js.Value
}

// try runs JS that may throw, and turns the exception into an error with
// SQLite's own message ("FOREIGN KEY constraint failed").
func try(fn func() js.Value) (v js.Value, err error) {
	defer func() {
		if r := recover(); r != nil {
			if je, ok := r.(js.Error); ok {
				msg := je.Value.Get("message").String()
				// "SQLITE_CONSTRAINT_UNIQUE: sqlite3 result code 2067: UNIQUE constraint failed: products.name":
				// SQLite's message is what follows the result code, colons and all.
				if _, rest, ok := strings.Cut(msg, "result code "); ok {
					if _, m, ok := strings.Cut(rest, ": "); ok {
						msg = m
					}
				}
				err = errors.New(msg)
				return
			}
			err = fmt.Errorf("%v", r)
		}
	}()
	return fn(), nil
}

func (c *jsConn) Prepare(query string) (driver.Stmt, error) {
	st, err := try(func() js.Value { return c.db.Call("prepare", query) })
	if err != nil {
		return nil, err
	}
	return &jsStmt{c: c, st: st}, nil
}

func (c *jsConn) Close() error { return nil } // the page owns the database

func (c *jsConn) Begin() (driver.Tx, error) {
	return c.BeginTx(context.Background(), driver.TxOptions{})
}

func (c *jsConn) BeginTx(ctx context.Context, _ driver.TxOptions) (driver.Tx, error) {
	if _, err := c.ExecContext(ctx, "BEGIN", nil); err != nil {
		return nil, err
	}
	return jsTx{c}, nil
}

type jsTx struct{ c *jsConn }

func (t jsTx) Commit() error {
	_, err := t.c.ExecContext(context.Background(), "COMMIT", nil)
	return err
}

func (t jsTx) Rollback() error {
	_, err := t.c.ExecContext(context.Background(), "ROLLBACK", nil)
	return err
}

func (c *jsConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	s, err := c.Prepare(query)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	return s.(*jsStmt).ExecContext(ctx, args)
}

func (c *jsConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	s, err := c.Prepare(query)
	if err != nil {
		return nil, err
	}
	rows, err := s.(*jsStmt).QueryContext(ctx, args)
	if err != nil {
		s.Close()
		return nil, err
	}
	rows.(*jsRows).closeStmt = true
	return rows, nil
}

type jsStmt struct {
	c  *jsConn
	st js.Value
}

func (s *jsStmt) Close() error {
	_, err := try(func() js.Value { return s.st.Call("finalize") })
	return err
}

func (s *jsStmt) NumInput() int { return s.st.Get("parameterCount").Int() }

func (s *jsStmt) bind(args []driver.NamedValue) error {
	if _, err := try(func() js.Value { return s.st.Call("clearBindings") }); err != nil {
		return err
	}
	for _, a := range args {
		v, err := s.c.toJS(a.Value)
		if err != nil {
			return err
		}
		at := any(a.Ordinal)
		if a.Name != "" {
			at = ":" + a.Name
		}
		if _, err := try(func() js.Value { return s.st.Call("bind", at, v) }); err != nil {
			return err
		}
	}
	return nil
}

func (s *jsStmt) Exec(args []driver.Value) (driver.Result, error) {
	return s.ExecContext(context.Background(), named(args))
}

func (s *jsStmt) ExecContext(_ context.Context, args []driver.NamedValue) (driver.Result, error) {
	if err := s.bind(args); err != nil {
		return nil, err
	}
	if _, err := try(func() js.Value { return s.st.Call("stepReset") }); err != nil {
		return nil, err
	}
	ptr := s.c.db.Get("pointer")
	changes := s.c.capi.Call("sqlite3_changes", ptr).Int()
	last := jsInt(s.c.capi.Call("sqlite3_last_insert_rowid", ptr))
	return jsResult{last: last, changes: int64(changes)}, nil
}

func (s *jsStmt) Query(args []driver.Value) (driver.Rows, error) {
	return s.QueryContext(context.Background(), named(args))
}

func (s *jsStmt) QueryContext(_ context.Context, args []driver.NamedValue) (driver.Rows, error) {
	if err := s.bind(args); err != nil {
		return nil, err
	}
	n := s.st.Get("columnCount").Int()
	cols := make([]string, n)
	decl := make([]string, n)
	ptr := s.st.Get("pointer")
	for i := range cols {
		cols[i] = s.st.Call("getColumnName", i).String()
		if d := s.c.capi.Call("sqlite3_column_decltype", ptr, i); d.Type() == js.TypeString {
			decl[i] = strings.ToUpper(d.String())
		}
	}
	return &jsRows{s: s, cols: cols, decl: decl}, nil
}

type jsRows struct {
	s         *jsStmt
	cols      []string
	decl      []string
	closeStmt bool
}

func (r *jsRows) Columns() []string { return r.cols }

func (r *jsRows) Close() error {
	if r.closeStmt {
		return r.s.Close()
	}
	_, err := try(func() js.Value { return r.s.st.Call("reset") })
	return err
}

func (r *jsRows) Next(dest []driver.Value) error {
	more, err := try(func() js.Value { return r.s.st.Call("step") })
	if err != nil {
		return err
	}
	if !more.Bool() {
		return io.EOF
	}
	capi, ptr := r.s.c.capi, r.s.st.Get("pointer")
	for i := range dest {
		switch capi.Call("sqlite3_column_type", ptr, i).Int() {
		case 1: // integer
			dest[i] = jsInt(r.s.st.Call("get", i, 1))
		case 2: // float
			dest[i] = r.s.st.Call("getFloat", i).Float()
		case 3: // text
			s := r.s.st.Call("getString", i).String()
			dest[i] = timeOrString(r.decl[i], s)
		case 4: // blob
			b := r.s.st.Call("getBlob", i)
			out := make([]byte, b.Get("length").Int())
			js.CopyBytesToGo(out, b)
			dest[i] = out
		default:
			dest[i] = nil
		}
	}
	return nil
}

// timeOrString reads a date column's text as a time, as the program's
// driver (modernc) does, so both show dates the same way.
func timeOrString(decl, s string) any {
	switch {
	case strings.Contains(decl, "DATE"), strings.Contains(decl, "TIMESTAMP"):
	default:
		return s
	}
	for _, f := range []string{"2006-01-02 15:04:05.999999999-07:00", "2006-01-02T15:04:05.999999999-07:00", "2006-01-02 15:04:05.999999999", "2006-01-02T15:04:05.999999999", "2006-01-02 15:04", "2006-01-02T15:04", "2006-01-02"} {
		if t, err := time.Parse(f, s); err == nil {
			return t
		}
	}
	return s
}

type jsResult struct{ last, changes int64 }

func (r jsResult) LastInsertId() (int64, error) { return r.last, nil }
func (r jsResult) RowsAffected() (int64, error) { return r.changes, nil }

// jsInt reads a JS number or BigInt (SQLite's 64-bit integers) as an int64.
// Go's js package can't look at a BigInt's type, so both go through text.
func jsInt(v js.Value) int64 {
	n, _ := strconv.ParseInt(js.Global().Call("String", v).String(), 10, 64)
	return n
}

// toJS turns a statement argument into what SQLite's bind accepts.
func (c *jsConn) toJS(v any) (any, error) {
	switch x := v.(type) {
	case nil:
		return nil, nil
	case int64:
		if x > 1<<53 || x < -(1<<53) {
			return c.bigInt.Invoke(strconv.FormatInt(x, 10)), nil
		}
		return float64(x), nil
	case float64, string:
		return x, nil
	case bool:
		if x {
			return 1, nil
		}
		return 0, nil
	case []byte:
		a := js.Global().Get("Uint8Array").New(len(x))
		js.CopyBytesToJS(a, x)
		return a, nil
	case time.Time:
		return x.Format("2006-01-02 15:04:05.999999999-07:00"), nil
	}
	return nil, fmt.Errorf("can't store a %T in SQLite", v)
}

func named(args []driver.Value) []driver.NamedValue {
	out := make([]driver.NamedValue, len(args))
	for i, v := range args {
		out[i] = driver.NamedValue{Ordinal: i + 1, Value: v}
	}
	return out
}
