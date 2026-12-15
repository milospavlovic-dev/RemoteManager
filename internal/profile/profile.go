// Package profile holds connection profiles and persists them as JSON.
package profile

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

type Type string

const (
	RDP Type = "rdp"
	SSH Type = "ssh"
)

// DefaultPort returns the standard port for the protocol.
func (t Type) DefaultPort() int {
	if t == RDP {
		return 3389
	}
	return 22
}

func (t Type) Label() string { return strings.ToUpper(string(t)) }

// Profile is one saved connection. Passwords are never stored.
type Profile struct {
	ID     string `json:"id"`
	Type   Type   `json:"type"`
	Name   string `json:"name"`
	Host   string `json:"host"`
	Port   int    `json:"port"`
	User   string `json:"user,omitempty"`
	Domain string `json:"domain,omitempty"`
	// Fullscreen (RDP): open directly in fullscreen instead of a window.
	Fullscreen bool `json:"fullscreen,omitempty"`
	// KeyFile (SSH): private key passed to ssh -i. Empty means ssh's own
	// defaults (~/.ssh/id_*, ssh-agent). Only the path is stored.
	KeyFile string `json:"key_file,omitempty"`
	// ShareDir (RDP): folder shared into the session as "share". Empty
	// means the default (the home folder).
	ShareDir string `json:"share_dir,omitempty"`
}

// Validate checks the profile's own fields (not uniqueness; see Store.Upsert).
func (p Profile) Validate() error {
	if p.Type != RDP && p.Type != SSH {
		return fmt.Errorf("unknown protocol %q", p.Type)
	}
	if strings.TrimSpace(p.Name) == "" || strings.TrimSpace(p.Host) == "" {
		return errors.New("Label and Server / IP cannot be empty")
	}
	if p.Port < 1 || p.Port > 65535 {
		return errors.New("Port must be a number between 1 and 65535")
	}
	if p.Type == SSH && strings.TrimSpace(p.User) == "" {
		return errors.New("User cannot be empty for SSH")
	}
	for _, f := range []string{p.Name, p.Host, p.User, p.Domain, p.KeyFile, p.ShareDir} {
		if strings.ContainsAny(f, "\r\n\x00") {
			return errors.New("Fields cannot contain line breaks")
		}
	}
	return nil
}

func newID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand never fails on Linux
	}
	return hex.EncodeToString(b)
}
