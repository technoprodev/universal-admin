//go:build js && wasm

package db

import "errors"

// In the browser there is only SQLite; see drivers_net.go.

func pgError(error) (code, msg string, ok bool) { return "", "", false }

func mysqlError(error) (uint16, bool) { return 0, false }

func mysqlDSN(string) (string, error) {
	return "", errors.New("only SQLite opens in the browser")
}
