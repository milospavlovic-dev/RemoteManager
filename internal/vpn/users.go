package vpn

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Users remembers the last VPN username per config file (never passwords),
// in a small JSON file.
type Users struct{ Path string }

func (u Users) load() map[string]string {
	m := map[string]string{}
	if b, err := os.ReadFile(u.Path); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	return m
}

// Get returns the remembered username for config, or "".
func (u Users) Get(config string) string { return u.load()[config] }

// Set remembers user for config.
func (u Users) Set(config, user string) error {
	m := u.load()
	if m[config] == user {
		return nil
	}
	m[config] = user
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(u.Path), 0o700); err != nil {
		return err
	}
	tmp := u.Path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, u.Path)
}
