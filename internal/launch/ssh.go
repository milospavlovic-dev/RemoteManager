package launch

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"

	"remotemanager/internal/profile"
)

// SSHScript is the shell script run in the terminal for an SSH profile.
// "--" stops a host starting with "-" from being read as an ssh option.
// With a key file, IdentitiesOnly keeps ssh from offering every agent key
// first (servers cut off after a few with "Too many authentication failures").
func SSHScript(p profile.Profile) string {
	args := []string{"ssh", "-p", strconv.Itoa(p.Port)}
	if p.KeyFile != "" {
		args = append(args, "-i", p.KeyFile, "-o", "IdentitiesOnly=yes")
	}
	args = append(args, "--", p.User+"@"+p.Host)
	return QuoteArgs(args...) +
		"\necho\nread -rp 'Session closed. Press Enter to exit.'\n"
}

func SSH(p profile.Profile) error {
	return InTerminal("SSH: "+p.Name, SSHScript(p))
}

// ErrKeyTooOpen means group or others can access the key; ssh then refuses
// it ("UNPROTECTED PRIVATE KEY FILE"). chmod 600 fixes it.
var ErrKeyTooOpen = errors.New("key file is readable by other users")

// CheckKeyFile reports problems ssh would hit with the private key at path,
// before a terminal opens and shows them in a window that may close.
func CheckKeyFile(path string) error {
	if strings.HasSuffix(path, ".pub") {
		return fmt.Errorf("%s is a public key. Choose the private key (the same name without .pub)", path)
	}
	fi, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("key file not found: %s", path)
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("not a key file: %s", path)
	}
	// Same rule as OpenSSH's sshkey_perm_ok: only enforced on our own files.
	if fi.Mode().Perm()&0o077 != 0 && ownedByMe(fi) {
		return fmt.Errorf("%w: %s (mode %04o)", ErrKeyTooOpen, path, fi.Mode().Perm())
	}
	return nil
}

func ownedByMe(fi os.FileInfo) bool {
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Getuid()
}
