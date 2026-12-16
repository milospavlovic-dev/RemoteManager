package ui

import (
	"os"
	"path/filepath"
	"remotemanager/internal/profile"
	"strings"
	"testing"
)

func TestExpandHome(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	for in, want := range map[string]string{
		"~/.ssh/id":  filepath.Join(home, ".ssh/id"),
		"~":          home,
		"/abs/key":   "/abs/key",
		"rel/~/key":  "rel/~/key",
		"~other/key": "~other/key",
		"":           "",
	} {
		if got := expandHome(in); got != want {
			t.Errorf("expandHome(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestVersionText(t *testing.T) {
	for in, want := range map[string]string{"1.0.5": "v1.0.5", "dev": "dev", "v1.0.6": "v1.0.6", "1.0.5-1-g4efeef0": "v1.0.5-1-g4efeef0"} {
		if got := versionText(in); got != want {
			t.Errorf("versionText(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStateText(t *testing.T) {
	for _, c := range [][3]string{
		{"WAIT", "", "Contacting the server…"},
		{"AUTH", "", "Signing in…"},
		{"RECONNECTING", "ping-restart", "Reconnecting (ping-restart)…"},
		{"ASSIGN_IP", "", "Setting up the tunnel…"},
	} {
		if got := stateText(c[0], c[1]); got != c[2] {
			t.Errorf("stateText(%q, %q) = %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

func TestRDPLogPathIsPerProfileAndSafe(t *testing.T) {
	cases := map[string]string{
		"Win Server":             "/c/last-rdp-Win_Server-id1.log",
		"../../etc/x":            "/c/last-rdp-.._.._etc_x-id1.log",
		"Bad & <Name>":           "/c/last-rdp-Bad____Name_-id1.log",
		"ćao":                    "/c/last-rdp-_ao-id1.log",
		"čć":                     "/c/last-rdp-id1.log",
		strings.Repeat("x", 300): "/c/last-rdp-" + strings.Repeat("x", 60) + "-id1.log",
	}
	for name, want := range cases {
		if got := rdpLogPath("/c", profile.Profile{ID: "id1", Name: name}); got != want {
			t.Errorf("%q: got %s, want %s", name, got, want)
		}
	}
	if rdpLogPath("", profile.Profile{Name: "x"}) != "" {
		t.Error("no dir must mean no log")
	}
}
