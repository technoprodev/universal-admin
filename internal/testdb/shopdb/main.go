// Command shopdb writes the test shop to a database, replacing its tables:
//
//	go run ./internal/testdb/shopdb sqlite:./shop.db
//
// The browser tests (web/e2e) run against it; it's also a handy demo.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/technoprodev/universal-admin/internal/db"
	"github.com/technoprodev/universal-admin/internal/testdb"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: shopdb <database URL>, e.g. shopdb sqlite:./shop.db")
		os.Exit(2)
	}
	ctx := context.Background()
	d, err := db.Open(ctx, os.Args[1])
	if err == nil {
		defer d.Close()
		err = testdb.Load(ctx, d)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "shopdb:", err)
		os.Exit(1)
	}
}
