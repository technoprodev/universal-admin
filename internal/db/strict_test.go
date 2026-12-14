package db_test

import (
	"context"
	"strings"
	"testing"

	"github.com/technoprodev/universal-admin/internal/testdb"
)

// MySQL connections run in strict mode, whatever the server's own modes: a
// value that doesn't fit is refused, as on PostgreSQL and SQL Server, not
// clipped. Changing a column holding 100000 to SMALLINT fails and changes
// nothing.
func TestMySQLRefusesWhatDoesntFit(t *testing.T) {
	for _, e := range testdb.Engines(t) {
		if e.Name != "mysql" {
			continue
		}
		d := testdb.Open(t, e)
		ctx := context.Background()
		var mode string
		if err := d.SQL.QueryRowContext(ctx, "SELECT @@SESSION.sql_mode").Scan(&mode); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(mode, "STRICT_ALL_TABLES") {
			t.Errorf("sql_mode = %q, want STRICT_ALL_TABLES in it", mode)
		}
		for _, s := range []string{"DROP TABLE IF EXISTS ua_fit", "CREATE TABLE ua_fit (n BIGINT)", "INSERT INTO ua_fit VALUES (100000)"} {
			if _, err := d.SQL.ExecContext(ctx, s); err != nil {
				t.Fatal(err)
			}
		}
		defer d.SQL.ExecContext(ctx, "DROP TABLE ua_fit")
		if _, err := d.SQL.ExecContext(ctx, "ALTER TABLE ua_fit MODIFY n SMALLINT"); err == nil {
			t.Error("the change to SMALLINT went through; it should be refused")
		}
		var n int64
		if err := d.SQL.QueryRowContext(ctx, "SELECT n FROM ua_fit").Scan(&n); err != nil || n != 100000 {
			t.Errorf("n = %d (%v), want 100000 untouched", n, err)
		}
	}
}
