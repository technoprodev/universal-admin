package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/technoprodev/universal-admin/internal/config"
	"github.com/technoprodev/universal-admin/internal/workspace"
)

// runCheck says whether a config file is right, without serving anything:
// first the file itself (settings, values, typos, with their lines), then,
// when it can reach the database on its own, every table and column the
// file names.
func runCheck(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	configPath := fs.String("config", "config.yaml", "config file to check")
	dbURL := fs.String("db", "", "connect with this URL instead, e.g. with an account when the file has none")
	fs.Usage = func() {
		fmt.Fprint(stderr, "Check a config file, and the tables and columns it names, without starting the admin.\n\nUsage:\n  universal-admin check [--config config.yaml] [--db postgres://ana:pw@host/shop]\n\nFlags:\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	cfg, _, err := loadConfig(*configPath, *dbURL, "")
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "%s: the settings are right.\n", *configPath)

	if cfg.LoginRequired() {
		fmt.Fprintln(stdout, "The tables and columns it names weren't checked: people log in, so there's no account to read the database with. Add one for the check: --db postgres://ana:pw@host/shop")
		return nil
	}
	ctx := context.Background()
	accounts, err := workspace.New(ctx, cfg)
	if err != nil {
		return err
	}
	defer accounts.Close()
	if !cfg.PicksDatabase() {
		m := accounts.Fixed().Store.Model
		fmt.Fprintf(stdout, "databases.%s matches the database: %d tables, %d views.\n", cfg.DatabaseName(), len(m.Tables), len(m.Views))
		return nil
	}
	var errs []error
	for _, name := range cfg.Databases.Keys {
		w, err := accounts.For(ctx, config.Login{}, name)
		if err != nil {
			errs = append(errs, fmt.Errorf("databases.%s: %w", name, err))
			continue
		}
		fmt.Fprintf(stdout, "databases.%s matches the database: %d tables, %d views.\n", name, len(w.Store.Model.Tables), len(w.Store.Model.Views))
	}
	return errors.Join(errs...)
}
