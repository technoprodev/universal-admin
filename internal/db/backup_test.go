package db_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/technoprodev/universal-admin/internal/testdb"
)

// A full backup comes from the database's own tool where it's installed,
// or for SQLite is a copy of the file; SQL Server has none.
func TestBackup(t *testing.T) {
	ctx := context.Background()
	for _, e := range testdb.Engines(t) {
		t.Run(e.Name, func(t *testing.T) {
			d := testdb.Open(t, e)
			tool := d.BackupTool(ctx)
			switch {
			case e.Name == "sqlserver":
				if tool != "" {
					t.Errorf("SQL Server: %q", tool)
				}
				return
			case e.Name == "sqlite" && tool != "file":
				t.Fatalf("SQLite: %q", tool)
			case tool == "":
				t.Skipf("no dump tool for %s installed here", e.Name)
			}
			var out bytes.Buffer
			if err := d.Backup(ctx, e.URL, &out); err != nil {
				t.Fatal(err)
			}
			got := out.String()
			if e.Name == "sqlite" {
				if !strings.HasPrefix(got, "SQLite format 3") {
					t.Errorf("not a SQLite file: %q", got[:20])
				}
				return
			}
			if !strings.Contains(got, "outlets") || !strings.Contains(got, "Downtown") {
				t.Errorf("%s backup lacks the tables or rows:\n%.400s", tool, got)
			}
		})
	}
}
