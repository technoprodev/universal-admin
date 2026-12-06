package db_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/technoprodev/universal-admin/internal/db"
	"github.com/technoprodev/universal-admin/internal/testdb"
)

func TestASlowQueryShowsAndStops(t *testing.T) {
	for _, e := range testdb.Engines(t) {
		t.Run(e.Name, func(t *testing.T) {
			d := testdb.Open(t, e)
			ctx := context.Background()
			if e.Name == "sqlite" {
				if _, err := d.Processes(ctx); !errors.Is(err, db.ErrNoProcesses) {
					t.Errorf("sqlite: %v", err)
				}
				return
			}
			sleep := map[string]string{"postgres": "SELECT pg_sleep(20)", "mysql": "SELECT SLEEP(20)", "sqlserver": "WAITFOR DELAY '00:00:20'"}[e.Name]
			done := make(chan error, 1)
			go func() {
				_, err := d.SQL.ExecContext(ctx, sleep)
				done <- err
			}()
			var found *db.Process
			for i := 0; i < 50 && found == nil; i++ {
				time.Sleep(100 * time.Millisecond)
				list, err := d.Processes(ctx)
				if err != nil {
					t.Fatal(err)
				}
				for _, p := range list {
					if p.Query == sleep {
						found = &p
					}
				}
			}
			if found == nil {
				t.Fatal("the sleeping query isn't listed")
			}
			if err := d.StopQuery(ctx, found.ID); err != nil {
				t.Fatal(err)
			}
			select {
			case <-done:
			case <-time.After(10 * time.Second):
				t.Fatal("it didn't stop")
			}
			if err := d.StopQuery(ctx, 999999); !errors.Is(err, db.ErrNotStopped) {
				t.Errorf("no such process: %v", err)
			}
		})
	}
}
