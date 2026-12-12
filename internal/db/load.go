package db

import (
	"context"
	"strings"
)

// Load runs a SQL script (a Download as SQL file, or any plain script) on
// one connection, in order, so what the script sets for its session (a
// transaction, SQL Server's IDENTITY_INSERT) holds for all of it. address
// is the database with the account's password, which MySQL needs to open a
// connection that takes several statements at once.
//
// Files from pg_dump and mysqldump use their tools' own loading (COPY ...
// FROM stdin, DELIMITER), so they go through psql or mysql instead.
func (d *DB) Load(ctx context.Context, address, script string) error {
	if strings.TrimSpace(script) == "" {
		return nil
	}
	if d.Driver == "mysql" {
		multi, err := openMultiStatement(address)
		if err != nil {
			return err
		}
		defer multi.Close()
		_, err = multi.ExecContext(ctx, script)
		return err
	}
	conn, err := d.SQL.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	_, err = conn.ExecContext(ctx, script)
	return err
}
