// Package launch starts RDP, SSH and VPN sessions.
package launch

import (
	"errors"
	"os"
	"os/exec"
	"strings"
)

// Quote returns s as a single-quoted POSIX shell word.
func Quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// QuoteArgs quotes each argument and joins them with spaces.
func QuoteArgs(args ...string) string {
	q := make([]string, len(args))
	for i, a := range args {
		q[i] = Quote(a)
	}
	return strings.Join(q, " ")
}

// terminalCommand returns argv that opens a new terminal window running the
// executable script at path, or nil if no terminal is found. lookPath and
// env are injectable for tests.
//
// The system's choice wins: the freedesktop xdg-terminal-exec, then
// $TERMINAL, then the Debian/Ubuntu default (x-terminal-emulator, set with
// update-alternatives). Only if none is configured do we try known terminals.
// The command is a single path, so it survives every terminal's -e parsing
// (xfce4-terminal takes one string, Debian's gnome-terminal wrapper joins
// words, others take the rest of argv).
func terminalCommand(title, path string, lookPath func(string) (string, error), getenv func(string) string) []string {
	have := func(name string) bool { _, err := lookPath(name); return err == nil }

	if have("xdg-terminal-exec") {
		return []string{"xdg-terminal-exec", path}
	}
	if t := getenv("TERMINAL"); t != "" && have(t) {
		return []string{t, "-e", path}
	}
	if have("x-terminal-emulator") {
		return []string{"x-terminal-emulator", "-e", path}
	}
	switch {
	case have("kgx"): // GNOME Console
		return []string{"kgx", "--title=" + title, "--", path}
	case have("ptyxis"):
		return []string{"ptyxis", "--new-window", "--", path}
	case have("gnome-terminal"):
		return []string{"gnome-terminal", "--title=" + title, "--", path}
	case have("konsole"):
		return []string{"konsole", "-p", "tabtitle=" + title, "-e", path}
	case have("xfce4-terminal"):
		return []string{"xfce4-terminal", "--title=" + title, "-x", path}
	case have("xterm"):
		return []string{"xterm", "-T", title, "-e", path}
	}
	return nil
}

// ErrNoTerminal is returned when no supported terminal emulator is installed.
var ErrNoTerminal = errors.New("No supported terminal emulator found.\nInstall one (e.g. gnome-console or xterm).")

// InTerminal runs a bash script in a new terminal window without waiting.
// The script goes into a private temp file (0700, in $XDG_RUNTIME_DIR when
// set) that deletes itself as soon as it starts. Scripts never contain
// passwords.
func InTerminal(title, script string) error {
	f, err := os.CreateTemp(os.Getenv("XDG_RUNTIME_DIR"), "remotemanager-*.sh")
	if err != nil {
		return err
	}
	path := f.Name()
	_, err = f.WriteString("#!/bin/bash\nrm -f -- \"$0\"\n" + script + "\n")
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(path, 0o700)
	}
	argv := terminalCommand(title, path, exec.LookPath, os.Getenv)
	if err == nil && argv == nil {
		err = ErrNoTerminal
	}
	if err == nil {
		cmd := exec.Command(argv[0], argv[1:]...)
		if err = cmd.Start(); err == nil {
			go cmd.Wait() // reap; the terminal outlives nothing we care about
			return nil
		}
	}
	os.Remove(path)
	return err
}
