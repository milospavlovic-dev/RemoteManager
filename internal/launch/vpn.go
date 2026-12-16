package launch

import (
	"net"
	"os"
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

// OpenVPNBinary returns the absolute path of openvpn ("" if missing). It
// runs as root, so only system locations are used, never PATH: a directory
// the user controls (e.g. ~/bin) must not decide what root executes.
func OpenVPNBinary() string {
	for _, p := range []string{"/usr/sbin/openvpn", "/usr/bin/openvpn", "/sbin/openvpn",
		"/usr/local/sbin/openvpn", "/usr/local/bin/openvpn"} {
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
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

// VPNActive reports whether any tun/tap/ppp interface is up and running. A
// persistent tun device can stay up after its OpenVPN exits, but it has no
// carrier (not RUNNING) then.
func VPNActive() bool {
	ifs, err := net.Interfaces()
	if err != nil {
		return false
	}
	for _, i := range ifs {
		if isTunnelName(i.Name) && i.Flags&net.FlagUp != 0 && i.Flags&net.FlagRunning != 0 {
			return true
		}
	}
	return false
}
