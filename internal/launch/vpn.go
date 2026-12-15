package launch

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// VPNConfigs lists the *.ovpn files directly inside dir, sorted.
func VPNConfigs(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".ovpn") {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out, nil
}

// OpenVPNBinary returns the absolute path of openvpn ("" if missing). It is
// usually in /usr/sbin, which is not on a normal user's PATH; pkexec needs
// the full path anyway.
func OpenVPNBinary() string {
	if p, err := exec.LookPath("openvpn"); err == nil {
		if abs, err := filepath.Abs(p); err == nil {
			return abs
		}
	}
	for _, p := range []string{"/usr/sbin/openvpn", "/sbin/openvpn"} {
		if fileExists(p) {
			return p
		}
	}
	return ""
}

// isTunnelName matches tun0, tap1, ppp0… (prefix followed by a digit).
func isTunnelName(name string) bool {
	for _, p := range []string{"tun", "tap", "ppp"} {
		if rest, ok := strings.CutPrefix(name, p); ok && rest != "" && rest[0] >= '0' && rest[0] <= '9' {
			return true
		}
	}
	return false
}

// VPNActive reports whether any tun/tap/ppp interface exists.
func VPNActive() bool {
	ifs, err := net.Interfaces()
	if err != nil {
		return false
	}
	for _, i := range ifs {
		if isTunnelName(i.Name) {
			return true
		}
	}
	return false
}
