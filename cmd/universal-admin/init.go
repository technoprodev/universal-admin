package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"

	"github.com/technoprodev/universal-admin/internal/config"
	"github.com/technoprodev/universal-admin/internal/db"
	"github.com/technoprodev/universal-admin/internal/model"
)

const schemaURL = "https://raw.githubusercontent.com/technoprodev/universal-admin/main/internal/config/schema.json"

// runInit reads a database and writes the config in effect for it, so a
// config is edited rather than written from nothing.
func runInit(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dbURL := fs.String("db", "", "database URL, e.g. sqlite:./app.db (required)")
	out := fs.String("out", "config.yaml", "file to write; - writes to the screen")
	force := fs.Bool("force", false, "replace the file if it exists")
	only := fs.String("only", "", "with no database in --db: the databases to write, e.g. shop,crm (default: every one the account can open)")
	fs.Usage = func() {
		fmt.Fprint(stderr, "Write a config file for a database, with everything Universal Admin finds in it.\n\nUsage:\n  universal-admin init --db sqlite:./app.db [--out config.yaml]\n  universal-admin init --db postgres://ana:pw@host [--only shop,crm]   every database, or some\n\nFlags:\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *dbURL == "" {
		fs.Usage()
		return errors.New("init needs --db")
	}
	cfg := &config.Config{Connect: *dbURL}
	if err := cfg.Validate(); err != nil {
		return err
	}
	if *out != "-" && !*force {
		if _, err := os.Stat(*out); err == nil {
			return fmt.Errorf("%s already exists; pass --force to replace it, or --out to write elsewhere", *out)
		}
	}

	ctx := context.Background()
	names, err := initDatabases(ctx, cfg, *only)
	if err != nil {
		return err
	}
	var parts []model.Part
	tables, links := 0, 0
	for _, name := range names {
		part, err := readDatabase(ctx, cfg, name)
		if err != nil {
			return err
		}
		parts = append(parts, part)
		tables += len(part.Model.Tables)
		for _, t := range part.Model.Tables {
			for _, c := range t.Columns {
				if c.Relation != nil {
					links++
				}
			}
		}
	}

	var buf bytes.Buffer
	fmt.Fprintf(&buf, "# yaml-language-server: $schema=%s\n", schemaURL)
	fmt.Fprint(&buf, "#\n# Written by `universal-admin init`: one line per column, with what the\n# database says about it as a comment. Change what you want and delete what\n# you don't need: anything left out is found again in the database at start.\n# Every setting: https://github.com/technoprodev/universal-admin#configuration\n\n")
	raw, err := model.ConfigYAML(cfg, *dbURL, parts)
	if err != nil {
		return err
	}
	buf.Write(raw)

	if *out == "-" {
		_, err := stdout.Write(buf.Bytes())
		return err
	}
	// A URL with a password makes the file a secret: readable by its owner only.
	mode := os.FileMode(0o644)
	if u, err := url.Parse(*dbURL); err == nil && u.User != nil {
		if _, has := u.User.Password(); has {
			mode = 0o600
		}
	}
	if err := os.WriteFile(*out, buf.Bytes(), mode); err != nil {
		return err
	}
	if len(parts) == 1 {
		fmt.Fprintf(stderr, "Wrote %s: %d tables, %d links between them.\n", *out, tables, links)
	} else {
		fmt.Fprintf(stderr, "Wrote %s: %d databases, %d tables, %d links between them.\n", *out, len(parts), tables, links)
	}
	if mode == 0o600 {
		fmt.Fprintln(stderr, "It holds the database password, so only you can read it. To keep the password out, write connect: ${DATABASE_URL} and set that variable.")
	}
	fmt.Fprintf(stderr, "Start it with: universal-admin --config %s\n", *out)
	return nil
}

// initDatabases is the databases init writes: the one --db names, or every
// one the account can open (or those --only names).
func initDatabases(ctx context.Context, cfg *config.Config, only string) ([]string, error) {
	var picked []string
	for _, n := range strings.Split(only, ",") {
		if n = strings.TrimSpace(n); n != "" {
			picked = append(picked, n)
		}
	}
	if !cfg.PicksDatabase() {
		if len(picked) > 0 {
			return nil, errors.New("--only is for a --db with no database name (postgres://ana:pw@host); this one names " + cfg.DatabaseName())
		}
		return []string{cfg.DatabaseName()}, nil
	}
	var conn *db.DB
	var err error
	for _, name := range db.ServerDatabase(cfg.Driver()) {
		if conn, err = db.Open(ctx, cfg.URLFor(config.Login{}, name)); err == nil {
			break
		}
	}
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	all, err := conn.Databases(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing databases: %w", err)
	}
	if len(picked) == 0 {
		if len(all) == 0 {
			return nil, errors.New("this account can't open any database on the server")
		}
		return all, nil
	}
	has := map[string]bool{}
	for _, n := range all {
		has[n] = true
	}
	for _, n := range picked {
		if !has[n] {
			return nil, fmt.Errorf("--only: no database %q, or the account can't open it (it can open: %s)", n, strings.Join(all, ", "))
		}
	}
	return picked, nil
}

// readDatabase reads one database and resolves it with no settings.
func readDatabase(ctx context.Context, cfg *config.Config, name string) (model.Part, error) {
	conn, err := db.Open(ctx, cfg.URLFor(config.Login{}, name))
	if err != nil {
		return model.Part{}, err
	}
	defer conn.Close()
	schema, err := conn.Schema(ctx)
	if err != nil {
		return model.Part{}, fmt.Errorf("reading %s's tables: %w", name, err)
	}
	m, err := model.Resolve(nil, schema)
	if err != nil {
		return model.Part{}, err
	}
	return model.Part{Name: name, Schema: schema, Model: m}, nil
}
