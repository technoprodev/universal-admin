package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/technoprodev/universal-admin/internal/store"
	"github.com/technoprodev/universal-admin/internal/testdb"
)

// A query stopped from the page (its request ends) ends in the database
// too, not only on this side: a 20-second sleep stopped after half a second
// is gone from the server's running queries at once.
func TestStoppedQueryEndsInTheDatabase(t *testing.T) {
	sleeps := map[string]struct{ run, running string }{
		"mysql":    {"SELECT SLEEP(20)", "SELECT COUNT(*) FROM information_schema.PROCESSLIST WHERE INFO = 'SELECT SLEEP(20)'"},
		"postgres": {"SELECT pg_sleep(20)", "SELECT COUNT(*) FROM pg_stat_activity WHERE query = 'SELECT pg_sleep(20)' AND state = 'active'"},
	}
	for _, e := range testdb.Engines(t) {
		q, ok := sleeps[e.Name]
		if !ok {
			continue
		}
		t.Run(e.Name, func(t *testing.T) {
			d := testdb.Open(t, e)
			s := openStore(t, d)
			ctx, cancel := context.WithCancel(context.Background())
			time.AfterFunc(500*time.Millisecond, cancel)
			start := time.Now()
			_, err := s.Query(ctx, q.run, store.QueryOptions{Timeout: 30 * time.Second})
			if err == nil {
				t.Fatal("the stopped query returned no error")
			}
			if took := time.Since(start); took > 5*time.Second {
				t.Errorf("stopping took %s", took)
			}
			// The server lets go within a moment.
			var n int
			for i := 0; i < 20; i++ {
				if err := d.SQL.QueryRowContext(context.Background(), q.running).Scan(&n); err != nil {
					t.Fatal(err)
				}
				if n == 0 {
					return
				}
				time.Sleep(100 * time.Millisecond)
			}
			t.Errorf("%d copies of %q still running in the database", n, q.run)
		})
	}
}
