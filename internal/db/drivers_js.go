//go:build js && wasm

package db

import (
	"context"
	"database/sql"
	"errors"

	"github.com/technoprodev/universal-admin/internal/dbschema"
)

// In the browser there is only SQLite; see drivers_net.go and sqlserver.go.

var errBrowserOnlySQLite = errors.New("only SQLite opens in the browser")

func pgError(error) (code, msg string, ok bool) { return "", "", false }

func mysqlError(error) (uint16, bool) { return 0, false }

func mssqlError(error) (int32, string, bool) { return 0, "", false }

func mysqlDSN(string) (string, error) { return "", errBrowserOnlySQLite }

func sqlserverDSN(string) (string, error) { return "", errBrowserOnlySQLite }

func sqlserverSchema(context.Context, *sql.DB) (*dbschema.Schema, error) {
	return nil, errBrowserOnlySQLite
}

const sqlserverIndexes = ""
