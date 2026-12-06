package store

import (
	"context"
	"errors"
	"strings"
)

// MaxImport is the most rows one import takes.
const MaxImport = 5000

// ImportError is what is wrong with one row of an import: Row counts from 1
// (the first row after the header); Fields as in ValidationError, or
// Message for a refusal of the whole row.
type ImportError struct {
	Row     int               `json:"row"`
	Fields  map[string]string `json:"fields,omitempty"`
	Message string            `json:"message,omitempty"`
}

// ImportResult says how an import went: the rows added (or, when only
// checking, that would be), or what stopped it.
type ImportResult struct {
	Rows   int           `json:"rows"`
	Errors []ImportError `json:"errors"`
}

// Import adds many rows to a table, all or none. Every row is checked as
// the form would check it, then all are inserted in one transaction, so
// the database's own rules (unique values, links) are tried too. With
// check, the transaction is rolled back at the end: a full rehearsal.
func (s *Store) Import(ctx context.Context, name string, rows []map[string]any, check bool) (*ImportResult, error) {
	t, _, err := s.table(name)
	if err != nil {
		return nil, err
	}
	if !t.Import || !t.Permissions.Create {
		return nil, ErrForbidden
	}
	if len(rows) == 0 {
		return nil, invalid("the file has no rows")
	}
	if len(rows) > MaxImport {
		return nil, invalid("at most %d rows at once; split the file", MaxImport)
	}
	res := &ImportResult{Errors: []ImportError{}}
	type ready struct {
		cols []string
		vals []any
	}
	all := make([]ready, len(rows))
	for i, data := range rows {
		cols, vals, err := s.prepare(ctx, t, data, true)
		var ve *ValidationError
		switch {
		case errors.As(err, &ve):
			res.Errors = append(res.Errors, ImportError{Row: i + 1, Fields: ve.Fields, Message: ve.Message})
			if len(res.Errors) >= 50 {
				return res, nil // enough to fix before trying again
			}
			continue
		case err != nil:
			return nil, err
		}
		all[i] = ready{cols, vals}
	}
	if len(res.Errors) > 0 {
		return res, nil
	}

	tx, err := s.db.SQL.BeginTx(ctx, nil)
	if err != nil {
		return nil, s.dbError(err)
	}
	defer tx.Rollback()
	for i, r := range all {
		q := s.insert(t, r.cols, r.vals, "")
		if _, err := tx.ExecContext(ctx, q.SQL(), q.Args...); err != nil {
			err = s.dbError(err)
			var ce *ConflictError
			if errors.As(err, &ce) {
				res.Errors = append(res.Errors, ImportError{Row: i + 1, Message: ce.Message})
				return res, nil
			}
			if errors.Is(err, ErrDenied) {
				return nil, err
			}
			res.Errors = append(res.Errors, ImportError{Row: i + 1, Message: "The database refused it: " + strings.TrimSpace(err.Error())})
			return res, nil
		}
	}
	res.Rows = len(all)
	if check {
		return res, nil // rolled back by the defer
	}
	if err := tx.Commit(); err != nil {
		return nil, s.dbError(err)
	}
	return res, nil
}

// EmptyTable deletes every row of a table, in one statement: the
// database's links still apply, so rows other tables point to stop it, and
// then nothing is deleted. Confirm must be the table's name, as typed.
func (s *Store) EmptyTable(ctx context.Context, name, confirm string) (int64, error) {
	t, _, err := s.table(name)
	if err != nil {
		return 0, err
	}
	if !t.Empty {
		return 0, ErrForbidden
	}
	if confirm != t.Name {
		return 0, &ValidationError{Fields: map[string]string{"confirm": "type " + t.Name + " to confirm"}}
	}
	res, err := s.db.SQL.ExecContext(ctx, "DELETE FROM "+s.db.Quote(t.Name))
	if err != nil {
		return 0, s.deleteError(err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}
