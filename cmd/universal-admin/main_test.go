package main

import (
	"context"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/technoprodev/universal-admin/internal/db"
	"github.com/technoprodev/universal-admin/internal/testdb"
)

func TestSessionSecretIsMadeOnceAndKept(t *testing.T) {
	t.Setenv(secretEnv, "")
	dir := t.TempDir()
	first, err := sessionSecret(dir)
	if err != nil {
		t.Fatal(err)
	}
	second, err := sessionSecret(dir)
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) || len(first) < 32 {
		t.Errorf("the key must survive a restart: %q vs %q", first, second)
	}
	info, err := os.Stat(filepath.Join(dir, secretFile))
	if err != nil {
		t.Fatal(err)
	}
	// Windows has no owner-only mode bits (files there report -rw-rw-rw-);
	// who may read the file is decided by its folder's access list instead.
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("key file mode = %v, want 0600", info.Mode().Perm())
	}
}

func TestSessionSecretFromEnv(t *testing.T) {
	t.Setenv(secretEnv, strings.Repeat("k", 40))
	got, err := sessionSecret(t.TempDir())
	if err != nil || string(got) != strings.Repeat("k", 40) {
		t.Errorf("got %q, %v", got, err)
	}
	t.Setenv(secretEnv, "short")
	if _, err := sessionSecret(t.TempDir()); err == nil {
		t.Error("a short key should be refused")
	}
}

func TestLoadConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	os.WriteFile(path, []byte("connect: sqlite:./a.db\nlabel: Shop\n"), 0o644)

	cfg, cfgDir, err := loadConfig(path, "", "")
	if err != nil || cfg.Label != "Shop" || cfgDir != dir {
		t.Fatalf("file: %+v %q %v", cfg, cfgDir, err)
	}
	cfg, _, err = loadConfig(path, "postgres://u:p@h/d", "127.0.0.1:9000")
	if err != nil || cfg.Connect != "postgres://u:p@h/d" || cfg.Label != "Shop" || cfg.Listen != "127.0.0.1:9000" {
		t.Fatalf("flags over the file: %+v %v", cfg, err)
	}

	os.WriteFile(path, []byte("servers:\n  main: postgres://db1\n  legacy: mysql://db2\nlabel: Shop\n"), 0o644)
	cfg, _, err = loadConfig(path, "postgres://u:p@h/d", "")
	if err != nil || cfg.Connect != "postgres://u:p@h/d" || cfg.PicksServer() || cfg.Label != "Shop" {
		t.Fatalf("--db pins one server over the file's list: %+v %v", cfg, err)
	}

	t.Chdir(t.TempDir())
	if cfg, _, err := loadConfig("", "", ""); err != nil || !cfg.AnyServer || cfg.ListenAddr() != "127.0.0.1:8080" {
		t.Errorf("no file, no flag: the login page asks for everything, this machine only: %+v %v", cfg, err)
	}
	cfg, cfgDir, err = loadConfig("", "sqlite:./b.db", "")
	if err != nil || cfg.Connect != "sqlite:./b.db" || cfgDir != "" {
		t.Errorf("zero config: %+v %q %v", cfg, cfgDir, err)
	}
	if _, _, err := loadConfig("missing.yaml", "", ""); err == nil {
		t.Error("a named file that's missing should fail")
	}
}

func TestInitWritesAConfigThatLoads(t *testing.T) {
	dir := t.TempDir()
	dbURL := "sqlite:" + filepath.Join(dir, "shop.db")
	d, err := db.Open(context.Background(), dbURL)
	if err != nil {
		t.Fatal(err)
	}
	if err := testdb.Load(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	d.Close()

	out := filepath.Join(dir, "config.yaml")
	var stderr strings.Builder
	if err := run([]string{"init", "--db", dbURL, "--out", out}, nil, io.Discard, &stderr); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stderr.String(), "8 tables") {
		t.Errorf("summary: %s", stderr.String())
	}
	raw, _ := os.ReadFile(out)
	for _, want := range []string{"# yaml-language-server: $schema=", "schema_migrations: {hidden: true}", "api_token: {hidden: true}", "created_at: {label: Created at} # datetime, filled in on create"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("missing %q in:\n%s", want, raw)
		}
	}
	if _, _, err := loadConfig(out, "", ""); err != nil {
		t.Errorf("the written config doesn't load: %v", err)
	}
	if err := run([]string{"init", "--db", dbURL, "--out", out}, nil, io.Discard, io.Discard); err == nil || !strings.Contains(err.Error(), "--force") {
		t.Errorf("an existing file must not be replaced silently: %v", err)
	}
	var screen strings.Builder
	if err := run([]string{"init", "--db", dbURL, "--out", "-"}, nil, &screen, io.Discard); err != nil || !strings.Contains(screen.String(), "tables:") {
		t.Errorf("--out - writes to the screen: %v", err)
	}
}

// With no database in --db, init writes a block per database (or those
// --only names).
func TestInitForSeveralDatabases(t *testing.T) {
	for _, e := range testdb.Engines(t) {
		if e.Name == "sqlite" {
			continue
		}
		t.Run(e.Name, func(t *testing.T) {
			testdb.Open(t, e)
			u, _ := url.Parse(e.URL)
			u.Path = ""
			var screen strings.Builder
			if err := run([]string{"init", "--db", u.String(), "--only", "ua_test", "--out", "-"}, nil, &screen, io.Discard); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(screen.String(), "databases:\n  ua_test:\n    tables:\n") {
				t.Errorf("one block for ua_test:\n%s", screen.String())
			}
			if err := run([]string{"init", "--db", u.String(), "--only", "nope", "--out", "-"}, nil, io.Discard, io.Discard); err == nil || !strings.Contains(err.Error(), "nope") {
				t.Errorf("an unknown database: %v", err)
			}
		})
	}
}

func TestCheckAConfig(t *testing.T) {
	dir := t.TempDir()
	dbURL := "sqlite:" + filepath.Join(dir, "shop.db")
	d, err := db.Open(context.Background(), dbURL)
	if err != nil {
		t.Fatal(err)
	}
	if err := testdb.Load(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	d.Close()
	path := filepath.Join(dir, "config.yaml")

	os.WriteFile(path, []byte("connect: '"+dbURL+"'\ndatabases:\n  shop:\n    tables:\n      customers: {label: Members}\n"), 0o644)
	var out strings.Builder
	if err := run([]string{"check", "--config", path}, nil, &out, io.Discard); err != nil || !strings.Contains(out.String(), "databases.shop matches the database: 8 tables") {
		t.Errorf("a right config: %v\n%s", err, out.String())
	}

	os.WriteFile(path, []byte("connect: '"+dbURL+"'\ndatabases:\n  shop:\n    tables:\n      customers: {lable: Members}\n"), 0o644)
	if err := run([]string{"check", "--config", path}, nil, io.Discard, io.Discard); err == nil || !strings.Contains(err.Error(), "line 5") || !strings.Contains(err.Error(), "did you mean label?") {
		t.Errorf("a typo: %v", err)
	}

	os.WriteFile(path, []byte("connect: '"+dbURL+"'\ndatabases:\n  shop:\n    tables:\n      customrs: {label: Members}\n"), 0o644)
	if err := run([]string{"check", "--config", path}, nil, io.Discard, io.Discard); err == nil || !strings.Contains(err.Error(), "customrs") {
		t.Errorf("a table that isn't there: %v", err)
	}

	os.WriteFile(path, []byte("connect: 'postgres://localhost/shop'\n"), 0o644)
	out.Reset()
	if err := run([]string{"check", "--config", path}, nil, &out, io.Discard); err != nil || !strings.Contains(out.String(), "weren't checked") {
		t.Errorf("people log in, so only the file is checked: %v\n%s", err, out.String())
	}
}
