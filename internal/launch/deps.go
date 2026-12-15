package launch

import (
	"os"
	"os/exec"
)

// MissingTools lists required external tools that are not installed.
func MissingTools() []string {
	have := func(n string) bool { _, err := exec.LookPath(n); return err == nil }
	var missing []string
	if FreeRDPBinary(true) == "" {
		missing = append(missing, "freerdp3 client (for RDP — xfreerdp3, wlfreerdp3 or sdl-freerdp3)")
	}
	if !have("ssh") {
		missing = append(missing, "openssh-client (for SSH)")
	}
	if OpenVPNBinary() == "" {
		missing = append(missing, "openvpn (for VPN)")
	}
	if !have("pkexec") {
		missing = append(missing, "pkexec (for VPN: runs OpenVPN as root)")
	}
	return missing
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
