package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/technoprodev/universal-admin/internal/mcp"
	"github.com/technoprodev/universal-admin/internal/workspace"
)

// runMCP lets an AI tool read the database through the admin, over the
// Model Context Protocol on stdin and stdout: the tables and columns the
// config shows, links named, secrets hidden, nothing changed. It runs as the
// account in the database's address, whose own rights still apply, so the
// right account for it is one made to read only what the AI may see.
func runMCP(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	fs.SetOutput(stderr)
	configPath := fs.String("config", "", "config file (default ./config.yaml when it exists)")
	dbURL := fs.String("db", "", "database URL with the account to read as, e.g. postgres://ai_reader:pw@localhost/shop")
	fs.Usage = func() {
		fmt.Fprint(stderr, `Let an AI tool (Claude, Cursor...) read the database through the admin, over MCP on stdin and stdout.
Read-only: the config's hidden tables and columns stay hidden, links show names, and nothing can be changed.

Usage:
  universal-admin mcp --db postgres://ai_reader:pw@localhost/shop [--config config.yaml]

In Claude Code:
  claude mcp add shop -- /path/to/universal-admin mcp --db postgres://ai_reader:pw@localhost/shop

Flags:
`)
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
	if cfg.LoginRequired() {
		return errors.New("mcp reads as one account: put it in the address, e.g. --db postgres://ai_reader:pw@localhost/shop")
	}
	if cfg.PicksDatabase() {
		return errors.New("mcp reads one database: end the address with it, e.g. --db postgres://ai_reader:pw@localhost/shop")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	accounts, err := workspace.New(ctx, cfg)
	if err != nil {
		return err
	}
	defer accounts.Close()
	ws := accounts.Fixed()
	if super, err := ws.DB.Superuser(ctx); err == nil && super && !cfg.SuperusersAllowed() {
		return errors.New("that's a superuser account, which an AI shouldn't read through: use an account with only the rights it needs (the People page makes one), or set allow_superuser: true in the config")
	}
	fmt.Fprintf(stderr, "Universal Admin %s: AI tools can read %s (%d tables), read-only.\n", version, cfg.DatabaseName(), len(ws.Store.Model.Tables))
	s := &mcp.Server{WS: ws, Query: cfg.QueryMode() != "off", Timeout: cfg.QueryLimit(), Version: version}
	return s.Serve(ctx, stdin, stdout)
}
