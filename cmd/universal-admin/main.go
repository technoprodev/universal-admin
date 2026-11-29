// Command universal-admin serves an admin panel for a database.
//
//	universal-admin                         use ./config.yaml
//	universal-admin --db sqlite:./app.db    no config file needed
//	universal-admin hash-password           make a password_hash for users
//	universal-admin schema                  print the config's JSON Schema
package main

import (
	"bufio"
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

	"golang.org/x/crypto/bcrypt"
	"golang.org/x/term"

	"github.com/technoprodev/universal-admin/internal/api"
	"github.com/technoprodev/universal-admin/internal/config"
	"github.com/technoprodev/universal-admin/internal/db"
	"github.com/technoprodev/universal-admin/internal/model"
	"github.com/technoprodev/universal-admin/internal/store"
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
		case "hash-password":
			return hashPassword(stdin, stdout, stderr)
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
	dbURL := fs.String("db", "", "database URL, e.g. sqlite:./app.db; overrides the config's database")
	listen := fs.String("listen", "", "address to serve on, e.g. 127.0.0.1:8080; overrides the config")
	verbose := fs.Bool("verbose", false, "log every request")
	fs.Usage = func() {
		fmt.Fprint(stderr, `Universal Admin: an admin panel for your database.

Usage:
  universal-admin [flags]          serve the admin
  universal-admin init --db URL    write a config file with everything found in the database
  universal-admin hash-password    make a password_hash for the users list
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

	level := slog.LevelInfo
	if *verbose {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: level}))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	conn, err := db.Open(ctx, cfg.Database)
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
		return fmt.Errorf("the config doesn't match the database:\n%w", err)
	}

	var secret []byte
	if len(cfg.Users) > 0 {
		if secret, err = sessionSecret(cfgDir); err != nil {
			return err
		}
	}
	srv := &http.Server{
		Addr:              cfg.ListenAddr(),
		Handler:           api.New(cfg, store.New(conn, schema, m), web.Handler(cfg.BasePath), secret, log),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()

	login := "no login (only this machine can reach it)"
	if len(cfg.Users) > 0 {
		login = fmt.Sprintf("%d user(s) can log in", len(cfg.Users))
	}
	fmt.Fprintf(stderr, "Universal Admin %s: %d tables, %s\nOpen http://%s\n", version, len(m.Tables), login, browseAddr(cfg.ListenAddr()))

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
			// Parse validates the database, so put the flag's in first.
			raw = append([]byte("database: "+quoteYAML(dbURL)+"\n"), stripDatabaseLine(raw)...)
		}
		cfg, err = config.Parse(raw)
		if err != nil {
			return nil, "", fmt.Errorf("%s: %w", path, err)
		}
		dir = filepath.Dir(path)
	case errors.Is(err, os.ErrNotExist) && !explicit:
		if dbURL == "" {
			return nil, "", errors.New("no config.yaml here; pass --db, e.g. universal-admin --db sqlite:./app.db (see --help)")
		}
		cfg = &config.Config{Database: dbURL}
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

// stripDatabaseLine drops a top-level database: line, so --db can replace it.
func stripDatabaseLine(raw []byte) []byte {
	var out []string
	for _, line := range strings.Split(string(raw), "\n") {
		if !strings.HasPrefix(line, "database:") {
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

func hashPassword(stdin io.Reader, stdout, stderr io.Writer) error {
	var pw string
	if f, ok := stdin.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		fmt.Fprint(stderr, "Password: ")
		b, err := term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(stderr)
		if err != nil {
			return err
		}
		pw = string(b)
	} else {
		line, err := bufio.NewReader(stdin).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		pw = strings.TrimRight(line, "\r\n")
	}
	if len(pw) < 8 {
		return errors.New("use at least 8 characters")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "%s\n", hash)
	return nil
}
