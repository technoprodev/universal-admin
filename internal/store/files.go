package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/technoprodev/universal-admin/internal/dbschema"
	"github.com/technoprodev/universal-admin/internal/model"
)

// MaxFile is the largest file a binary column takes from an upload.
const MaxFile = 16 << 20

// fileColumn finds a binary column of a row the account may read.
func (s *Store) fileColumn(name, column string) (*model.Table, *model.Column, error) {
	t, _, err := s.table(name)
	if err != nil {
		return nil, nil, err
	}
	if !t.Permissions.Read {
		return nil, nil, ErrForbidden
	}
	c := t.Column(column)
	if c == nil {
		return nil, nil, ErrNotFound
	}
	if c.Type != "binary" {
		return nil, nil, invalid("%s isn't a file column", column)
	}
	return t, c, nil
}

// File returns the bytes of a binary column of one row; nil when empty.
func (s *Store) File(ctx context.Context, name string, id any, column string) ([]byte, error) {
	t, c, err := s.fileColumn(name, column)
	if err != nil {
		return nil, err
	}
	k, err := s.key(t, id)
	if err != nil {
		return nil, err
	}
	q := s.db.NewQuery().Write("SELECT ", s.db.Quote(c.Name), " FROM ", s.db.Quote(t.Name), " WHERE ", s.db.Quote(t.PrimaryKey), " = ").Arg(k)
	var b []byte
	err = s.db.SQL.QueryRowContext(ctx, q.SQL(), q.Args...).Scan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, s.dbError(err)
	}
	return b, nil
}

// SetFile puts a file in a binary column of one row, or empties it (nil),
// and returns the row as stored.
func (s *Store) SetFile(ctx context.Context, name string, id any, column string, data []byte) (*Row, error) {
	t, c, err := s.fileColumn(name, column)
	if err != nil {
		return nil, err
	}
	if !t.Permissions.Update || c.Readonly {
		return nil, ErrForbidden
	}
	if data == nil && !c.Nullable {
		return nil, &ValidationError{Fields: map[string]string{column: "can't be empty"}}
	}
	if len(data) > MaxFile {
		return nil, &ValidationError{Fields: map[string]string{column: "is over 16 MB"}}
	}
	k, err := s.key(t, id)
	if err != nil {
		return nil, err
	}
	var v any
	if data != nil || s.db.Driver == "sqlserver" {
		v = data // SQL Server takes a NULL only as bytes: a plain one is text, which it won't turn into bytes
	}
	q := s.db.NewQuery().Write("UPDATE ", s.db.Quote(t.Name), " SET ", s.db.Quote(c.Name), " = ").Arg(v)
	now := time.Now().UTC()
	for _, other := range t.Columns {
		if other.Auto == "updated" {
			stamp := now.Format("2006-01-02 15:04:05")
			if s.kind(t.Name, other.Name) == dbschema.KindDate {
				stamp = now.Format("2006-01-02")
			}
			q.Write(", ", s.db.Quote(other.Name), " = ").Arg(stamp)
		}
	}
	q.Write(" WHERE ", s.db.Quote(t.PrimaryKey), " = ").Arg(k)
	res, err := s.db.SQL.ExecContext(ctx, q.SQL(), q.Args...)
	if err != nil {
		return nil, s.dbError(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	return s.Get(ctx, name, id)
}
