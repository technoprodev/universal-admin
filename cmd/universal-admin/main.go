// Command universal-admin serves a web-based database tool.
//
//	universal-admin                         use ./config.yaml
//	universal-admin --db sqlite:./app.db    no config file needed
//	universal-admin schema                  print the config's JSON Schema
//	universal-admin mcp --db URL            let an AI tool read it, read-only
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/technoprodev/universal-admin/internal/api"
	"github.com/technoprodev/universal-admin/internal/config"
	"github.com/technoprodev/universal-admin/internal/workspace"
	"github.com/technoprodev/universal-admin/web"
)

// version is set at release time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "universal-admin:", err)
		os.Exit(1)
	}
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		switch args[0] {
		case "init":
			return runInit(args[1:], stdout, stderr)
		case "check":
			return runCheck(args[1:], stdout, stderr)
		case "mcp":
			return runMCP(args[1:], stdin, stdout, stderr)
		case "schema":
			_, err := stdout.Write(config.JSONSchema)
			return err
		case "version":
			fmt.Fprintln(stdout, version)
			return nil
		case "help":
			args = []string{"-h"}
		default:
			return fmt.Errorf("unknown command %q (try --help)", args[0])
		}
	}

	fs := flag.NewFlagSet("universal-admin", flag.ContinueOnError)
	fs.SetOutput(stderr)
	configPath := fs.String("config", "", "config file (default ./config.yaml when it exists)")
	dbURL := fs.String("db", "", "database URL, e.g. sqlite:./app.db; overrides the config's connect")
	listen := fs.String("listen", "", "address to serve on, e.g. 127.0.0.1:8080; overrides the config")
	verbose := fs.Bool("verbose", false, "log every request")
	dev := fs.Bool("dev", false, "dev mode, for your own machine: show everything the guesses hide, allow every change, let superusers in")
	fs.Usage = func() {
		fmt.Fprint(stderr, `Universal Admin: a web-based database tool, in one file.

Usage:
  universal-admin [flags]          serve the admin
  universal-admin init --db URL    write a config file with everything found in the database
  universal-admin check            check config.yaml, and the tables and columns it names
  universal-admin mcp --db URL     let an AI tool read the database, read-only (MCP on stdin/stdout)
  universal-admin schema           print the config file's JSON Schema
  universal-admin version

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

	cfg, cfgDir, err := loadConfig(*configPath, *dbURL, *listen)
	if err != nil {
		return err
	}
	if *dev {
		cfg.Dev = true
		if err := cfg.Validate(); err != nil {
			return err
		}
	}

	level := slog.LevelInfo
	if *verbose {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: level}))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	accounts, err := workspace.New(ctx, cfg)
	if err != nil {
		return err
	}
	defer accounts.Close()

	var secret []byte
	if accounts.LoginRequired() {
		if secret, err = sessionSecret(cfgDir); err != nil {
			return err
		}
	}
	srv := &http.Server{
		Addr:              cfg.ListenAddr(),
		Handler:           api.New(cfg, accounts, web.Handler(cfg.BasePath, cfg.AppLabel()), secret, log),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()

	api.Version = version
	line := startLine(cfg, accounts)
	if cfg.Dev {
		line = "dev mode, everything shown and changeable; " + line
	}
	fmt.Fprintf(stderr, "Universal Admin %s: %s\nOpen http://%s\n", version, line, browseAddr(cfg.ListenAddr()))

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	fmt.Fprintln(stderr, "Stopping...")
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdown)
}

// loadConfig reads the config file, or makes an empty one from --db when
// there is none: that's the zero-config mode. dir is the config file's
// folder, or "" without one.
func loadConfig(path, dbURL, listen string) (cfg *config.Config, dir string, err error) {
	explicit := path != ""
	if !explicit {
		path = "config.yaml"
	}
	raw, err := os.ReadFile(path)
	switch {
	case err == nil:
		if dbURL != "" {
			// Parse validates connect, so put the flag's in first.
			// --db pins one server, so the file's list of servers goes too.
			raw = append([]byte("connect: "+quoteYAML(dbURL)+"\n"), stripTopKey(stripTopKey(raw, "connect"), "servers")...)
		}
		cfg, err = config.Parse(raw)
		if err != nil {
			return nil, "", fmt.Errorf("%s: %w", path, err)
		}
		dir = filepath.Dir(path)
		cfg.File = path
	case errors.Is(err, os.ErrNotExist) && !explicit:
		// With no address at all, the login page asks for everything,
		// as in Adminer.
		cfg = &config.Config{Connect: dbURL, AnyServer: dbURL == ""}
	default:
		return nil, "", err
	}
	if listen != "" {
		cfg.Listen = listen
	}
	if err := cfg.Validate(); err != nil {
		return nil, "", err
	}
	return cfg, dir, nil
}

// startLine says in a few words how the admin runs.
func startLine(cfg *config.Config, accounts *workspace.Manager) string {
	switch {
	case cfg.PicksServer():
		return fmt.Sprintf("people pick one of %d servers and log in with their database accounts", len(cfg.Servers.Keys))
	case cfg.AnyServer:
		return "people pick the database type, type the server and log in with their database accounts (only this machine can reach it)"
	case cfg.LoginRequired() && cfg.AsksServer():
		return "people type the server and log in with their database accounts (only this machine can reach it)"
	case cfg.LoginRequired() && cfg.PicksDatabase():
		return "people log in with their database accounts, then pick a database"
	case cfg.LoginRequired():
		return "people log in with their database accounts"
	case cfg.PicksDatabase():
		return "no login, pick a database (only this machine can reach it)"
	default:
		return fmt.Sprintf("%d tables, no login (only this machine can reach it)", len(accounts.Fixed().Store.Model.Tables))
	}
}

// stripTopKey drops a top-level key and the indented lines under it, so
// --db can replace connect (and servers).
func stripTopKey(raw []byte, key string) []byte {
	var out []string
	inside := false
	for _, line := range strings.Split(string(raw), "\n") {
		top := line != "" && line[0] != ' ' && line[0] != '\t' && line[0] != '#'
		if top {
			inside = strings.HasPrefix(line, key+":")
		}
		if !inside {
			out = append(out, line)
		}
	}
	return []byte(strings.Join(out, "\n"))
}

func quoteYAML(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func browseAddr(addr string) string {
	if strings.HasPrefix(addr, ":") {
		return "localhost" + addr
	}
	return addr
}
