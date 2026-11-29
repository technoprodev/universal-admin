package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	secretEnv  = "UA_SESSION_SECRET"
	secretFile = ".universal-admin-secret"
)

// sessionSecret returns the key that signs login cookies, so logins survive
// a restart without anyone managing a key. In order:
//   - UA_SESSION_SECRET, for containers whose disk is thrown away
//   - .universal-admin-secret next to the config file
//   - the same file in the user's config folder, without a config file
//
// The file is made on first start, readable only by its owner.
func sessionSecret(configDir string) ([]byte, error) {
	if v := os.Getenv(secretEnv); v != "" {
		if len(v) < 32 {
			return nil, fmt.Errorf("%s must be at least 32 characters", secretEnv)
		}
		return []byte(v), nil
	}
	dir := configDir
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return nil, fmt.Errorf("no folder to keep the login key in; set %s: %w", secretEnv, err)
		}
		dir = filepath.Join(base, "universal-admin")
	}
	path := filepath.Join(dir, secretFile)
	if b, err := os.ReadFile(path); err == nil {
		if s := strings.TrimSpace(string(b)); len(s) >= 32 {
			return []byte(s), nil
		}
		return nil, fmt.Errorf("%s is too short; delete it to make a new one (everyone will log in again)", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return nil, err
	}
	key := hex.EncodeToString(raw)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("can't keep the login key: %w; set %s instead", err, secretEnv)
	}
	// O_EXCL: if two copies start at once, the second reads the first's key.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		return sessionSecret(configDir)
	}
	if err != nil {
		return nil, fmt.Errorf("can't keep the login key: %w; set %s instead", err, secretEnv)
	}
	defer f.Close()
	if _, err := f.WriteString(key + "\n"); err != nil {
		return nil, err
	}
	return []byte(key), nil
}
