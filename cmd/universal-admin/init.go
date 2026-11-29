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
	fs.Usage = func() {
		fmt.Fprint(stderr, "Write a config file for a database, with everything Universal Admin finds in it.\n\nUsage:\n  universal-admin init --db sqlite:./app.db [--out config.yaml]\n\nFlags:\n")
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
	cfg := &config.Config{Database: *dbURL}
	if err := cfg.Validate(); err != nil {
		return err
	}
	if *out != "-" && !*force {
		if _, err := os.Stat(*out); err == nil {
			return fmt.Errorf("%s already exists; pass --force to replace it, or --out to write elsewhere", *out)
		}
	}

	ctx := context.Background()
	conn, err := db.Open(ctx, *dbURL)
	if err != nil {
		return err
	}
	defer conn.Close()
	schema, err := conn.Schema(ctx)
	if err != nil {
		return fmt.Errorf("reading the database's tables: %w", err)
	}
	m, err := model.Resolve(cfg, schema)
	if err != nil {
		return err
	}

	var buf bytes.Buffer
	fmt.Fprintf(&buf, "# yaml-language-server: $schema=%s\n", schemaURL)
	fmt.Fprint(&buf, "#\n# Written by `universal-admin init`: one line per column, with what the\n# database says about it as a comment. Change what you want and delete what\n# you don't need: anything left out is found again in the database at start.\n# Every setting: https://github.com/technoprodev/universal-admin#configuration\n\n")
	raw, err := model.ConfigYAML(cfg, schema, m, *dbURL, false)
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
	links := 0
	for _, t := range m.Tables {
		for _, c := range t.Columns {
			if c.Relation != nil {
				links++
			}
		}
	}
	fmt.Fprintf(stderr, "Wrote %s: %d tables, %d links between them.\n", *out, len(m.Tables), links)
	if mode == 0o600 {
		fmt.Fprintln(stderr, "It holds the database password, so only you can read it. To keep the password out, write database: ${DATABASE_URL} and set that variable.")
	}
	fmt.Fprintf(stderr, "Start it with: universal-admin --config %s\n", *out)
	return nil
}
