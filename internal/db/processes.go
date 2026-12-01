package db

import (
	"context"
	"errors"
	"strconv"
)

// Process is one query running in the database, as the server lists it.
type Process struct {
	ID       int64  `json:"id"`
	Account  string `json:"account"`
	State    string `json:"state"`
	Query    string `json:"query"`
	Seconds  int64  `json:"seconds"` // how long the current query has run
	Database string `json:"database"`
}

// ErrNoProcesses is an engine without a list of running queries (SQLite).
var ErrNoProcesses = errors.New("this database has no list of running queries")

// Processes lists the queries running in this database, other than the
// admin's own. The server shows each account what its rights allow: its own
// sessions, or everyone's to an account allowed to see them.
func (d *DB) Processes(ctx context.Context) ([]Process, error) {
	var q string
	switch d.Driver {
	case "postgres":
		q = `SELECT pid, COALESCE(usename, ''), COALESCE(state, ''), COALESCE(query, ''),
			COALESCE(EXTRACT(EPOCH FROM now() - query_start)::bigint, 0), COALESCE(datname, '')
			FROM pg_stat_activity
			WHERE datname = current_database() AND pid <> pg_backend_pid() AND backend_type = 'client backend'
			ORDER BY query_start NULLS LAST`
	case "mysql":
		q = `SELECT ID, COALESCE(USER, ''), COALESCE(STATE, COMMAND), COALESCE(INFO, ''), COALESCE(TIME, 0), COALESCE(DB, '')
			FROM information_schema.PROCESSLIST
			WHERE DB = DATABASE() AND ID <> CONNECTION_ID() AND COMMAND <> 'Daemon'
			ORDER BY TIME DESC`
	default:
		return nil, ErrNoProcesses
	}
	rows, err := d.SQL.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Process{}
	for rows.Next() {
		var p Process
		if err := rows.Scan(&p.ID, &p.Account, &p.State, &p.Query, &p.Seconds, &p.Database); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ErrNotStopped is a stop the server refused or had nothing to stop.
var ErrNotStopped = errors.New("the database didn't stop it: it may have finished, or your account may not stop other accounts' queries")

// StopQuery asks the server to stop the query a session is running; the
// session itself stays. The server decides whether this account may.
func (d *DB) StopQuery(ctx context.Context, id int64) error {
	switch d.Driver {
	case "postgres":
		var ok bool
		if err := d.SQL.QueryRowContext(ctx, "SELECT pg_cancel_backend($1)", id).Scan(&ok); err != nil {
			if IsDenied(err) {
				return ErrNotStopped
			}
			return err
		}
		if !ok {
			return ErrNotStopped
		}
		return nil
	case "mysql":
		// KILL takes no placeholder; the id is a number, written as one.
		if _, err := d.SQL.ExecContext(ctx, "KILL QUERY "+strconv.FormatInt(id, 10)); err != nil {
			return ErrNotStopped
		}
		return nil
	}
	return ErrNoProcesses
}
