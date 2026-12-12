//go:build !(js && wasm)

package db

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// A full backup is the database's own dump tool where it's installed on
// this machine (pg_dump, mysqldump), or for SQLite a clean copy of the file.
// The admin never needs them: it only offers the backup when one is there.

var firstNumber = regexp.MustCompile(`(\d+)(?:\.(\d+))?`)

func major(s string) int {
	m := firstNumber.FindStringSubmatch(s)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// BackupTool says how this database can be backed up in full here: "pg_dump"
// (installed, and at least as new as the server, which it requires),
// "mysqldump", "file" for SQLite, or "" when nothing fits.
func (d *DB) BackupTool(ctx context.Context) string {
	switch d.Driver {
	case "sqlite":
		return "file"
	case "postgres":
		path, err := exec.LookPath("pg_dump")
		if err != nil {
			return ""
		}
		out, err := exec.CommandContext(ctx, path, "--version").Output()
		if err != nil || major(string(out)) < major(d.Version(ctx)) {
			return ""
		}
		return "pg_dump"
	case "mysql":
		for _, tool := range []string{"mysqldump", "mariadb-dump"} {
			if _, err := exec.LookPath(tool); err == nil {
				return tool
			}
		}
	}
	return ""
}

// Backup writes the full backup of the database at address to w. The
// password goes to the tool through its environment, never its arguments,
// where other people on the machine could read it.
func (d *DB) Backup(ctx context.Context, address string, w io.Writer) error {
	switch tool := d.BackupTool(ctx); tool {
	case "file":
		return d.sqliteCopy(ctx, w)
	case "pg_dump":
		u, err := url.Parse(address)
		if err != nil {
			return err
		}
		pass, _ := u.User.Password()
		if u.User != nil {
			u.User = url.User(u.User.Username())
		}
		return run(ctx, w, []string{"PGPASSWORD=" + pass}, "pg_dump", "--no-owner", "--no-privileges", "--dbname="+u.String())
	case "mysqldump", "mariadb-dump":
		u, err := url.Parse(address)
		if err != nil {
			return err
		}
		pass, _ := u.User.Password()
		port := u.Port()
		if port == "" {
			port = "3306"
		}
		return run(ctx, w, []string{"MYSQL_PWD=" + pass}, tool, "--single-transaction", "--routines", "--triggers", "--no-tablespaces",
			"--host="+u.Hostname(), "--port="+port, "--user="+u.User.Username(), strings.Trim(u.Path, "/"))
	}
	return fmt.Errorf("no full backup for this database here: download it as SQL instead")
}

// run starts a dump tool and streams what it writes. When it fails before
// writing anything, its own message comes back as the error.
func run(ctx context.Context, w io.Writer, env []string, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), env...)
	var stderr bytes.Buffer
	cmd.Stdout = w
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("%s: %s", name, msg)
	}
	return nil
}

// sqliteCopy writes a clean, consistent copy of a SQLite database (VACUUM
// INTO), so a file being written to meanwhile still copies whole.
func (d *DB) sqliteCopy(ctx context.Context, w io.Writer) error {
	dir, err := os.MkdirTemp("", "ua-backup-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "copy.db")
	if _, err := d.SQL.ExecContext(ctx, "VACUUM INTO ?", path); err != nil {
		return err
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(w, f)
	return err
}
