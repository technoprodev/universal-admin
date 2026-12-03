//go:build !(js && wasm)

package db

// The SQLite driver for the program itself. In the browser (universaladmin.dev/try),
// sqlite_js.go registers one under the same name instead.
import _ "modernc.org/sqlite"
