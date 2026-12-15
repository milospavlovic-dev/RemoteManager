package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVPNDirectory(t *testing.T) {
	cfg, app := t.TempDir(), t.TempDir()
	installed := filepath.Join(cfg, "remotemanager", "vpn")
	dev := filepath.Join(app, "VPN")

	if got := vpnDirectory("/custom", cfg, app); got != "/custom" {
		t.Errorf("env override: got %s", got)
	}
	// Nothing exists yet: the config dir is the default (UI then says to create it).
	if got := vpnDirectory("", cfg, app); got != installed {
		t.Errorf("default: got %s, want %s", got, installed)
	}
	// Checkout with VPN/ next to the binary and no installed dir.
	if err := os.Mkdir(dev, 0o700); err != nil {
		t.Fatal(err)
	}
	if got := vpnDirectory("", cfg, app); got != dev {
		t.Errorf("dev fallback: got %s, want %s", got, dev)
	}
	// Once installed, the config dir wins.
	if err := os.MkdirAll(installed, 0o700); err != nil {
		t.Fatal(err)
	}
	if got := vpnDirectory("", cfg, app); got != installed {
		t.Errorf("installed: got %s, want %s", got, installed)
	}
}
