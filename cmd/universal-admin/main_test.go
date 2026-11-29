package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
	if info.Mode().Perm() != 0o600 {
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
	os.WriteFile(path, []byte("database: sqlite:./a.db\napp_name: Shop\n"), 0o644)

	cfg, cfgDir, err := loadConfig(path, "", "")
	if err != nil || cfg.AppName != "Shop" || cfgDir != dir {
		t.Fatalf("file: %+v %q %v", cfg, cfgDir, err)
	}
	cfg, _, err = loadConfig(path, "postgres://u:p@h/d", "127.0.0.1:9000")
	if err != nil || cfg.Database != "postgres://u:p@h/d" || cfg.AppName != "Shop" || cfg.Listen != "127.0.0.1:9000" {
		t.Fatalf("flags over the file: %+v %v", cfg, err)
	}

	t.Chdir(t.TempDir())
	if _, _, err := loadConfig("", "", ""); err == nil || !strings.Contains(err.Error(), "--db") {
		t.Errorf("no file, no flag: %v", err)
	}
	cfg, cfgDir, err = loadConfig("", "sqlite:./b.db", "")
	if err != nil || cfg.Database != "sqlite:./b.db" || cfgDir != "" {
		t.Errorf("zero config: %+v %q %v", cfg, cfgDir, err)
	}
	if _, _, err := loadConfig("missing.yaml", "", ""); err == nil {
		t.Error("a named file that's missing should fail")
	}
}
