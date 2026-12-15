// Command remotemanager is a small GTK4 launcher for RDP, SSH and OpenVPN.
//
// Files:
//
//	~/.config/remotemanager/profiles.json   saved profiles (no passwords)
//	~/.config/remotemanager/vpn/*.ovpn      VPN configs (override: REMOTEMANAGER_VPN_DIR;
//	                                        falls back to <binary dir>/VPN when running from a checkout)
//	~ (home)                                default folder shared into RDP sessions
//	~/.cache/remotemanager/last-rdp-<label>.log  last RDP session log per profile (password masked)
//	~/.cache/remotemanager/last-vpn.log     OpenVPN output of the last VPN connection
//	~/.config/remotemanager/vpn-users.json  last VPN username per config (no passwords)
//	$XDG_RUNTIME_DIR/remotemanager/vpn.sock OpenVPN management socket
//
// On first run, profiles are imported from rdp_connections.txt and
// ssh_connections.txt next to the binary (the bash version's files).
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"remotemanager/internal/profile"
	"remotemanager/internal/ui"
)

// version is set at build time: -ldflags "-X main.version=1.0.0".
var version = "dev"

func main() {
	// --version exits before GTK starts; install.sh runs it with
	// LD_BIND_NOW=1 to check that the system GTK has every symbol we need.
	if len(os.Args) > 1 && os.Args[1] == "--version" {
		fmt.Println("remotemanager", version)
		return
	}
	os.Exit(run())
}

func run() int {
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		return fail("Cannot locate the program file: " + err.Error())
	}
	appDir := filepath.Dir(exe)

	cfgDir, err := os.UserConfigDir()
	if err != nil {
		return fail(err.Error())
	}
	store, err := profile.Open(filepath.Join(cfgDir, "remotemanager", "profiles.json"))
	if err != nil {
		return fail("Cannot read the saved profiles:\n" + err.Error() +
			"\n\nFix or move that file away, then start the program again.")
	}

	notice := ""
	if !store.Exists() {
		n, err := store.ImportLegacy(
			filepath.Join(appDir, "rdp_connections.txt"),
			filepath.Join(appDir, "ssh_connections.txt"))
		if err != nil {
			return fail("Import of the old profiles failed:\n" + err.Error())
		}
		if n > 0 {
			notice = fmt.Sprintf("Imported %d profiles from the old connection files.", n)
		}
	}

	vpnDir := vpnDirectory(os.Getenv("REMOTEMANAGER_VPN_DIR"), cfgDir, appDir)
	home, _ := os.UserHomeDir()
	rdpLogDir, vpnLog := "", ""
	if cache, err := os.UserCacheDir(); err == nil {
		rdpLogDir = filepath.Join(cache, "remotemanager")
		vpnLog = filepath.Join(cache, "remotemanager", "last-vpn.log")
	}
	// The management socket lives in the per-user runtime dir (tmpfs, 0700).
	vpnSocket := ""
	if rt := os.Getenv("XDG_RUNTIME_DIR"); rt != "" {
		vpnSocket = filepath.Join(rt, "remotemanager", "vpn.sock")
	} else if cache, err := os.UserCacheDir(); err == nil {
		vpnSocket = filepath.Join(cache, "remotemanager", "vpn.sock")
	}

	return ui.Run(ui.Config{
		Store:     store,
		VPNDir:    vpnDir,
		ShareDir:  home, // like the YAD version; per profile: Shared folder
		Version:   version,
		RDPLogDir: rdpLogDir,
		VPNSocket: vpnSocket,
		VPNLog:    vpnLog,
		VPNUsers:  filepath.Join(cfgDir, "remotemanager", "vpn-users.json"),
		Wayland:   os.Getenv("XDG_SESSION_TYPE") == "wayland" || os.Getenv("WAYLAND_DISPLAY") != "",
		Notice:    notice,
	})
}

// fail reports an error that stops the program: on stderr and in a window,
// since from the applications menu nobody sees stderr.
func fail(msg string) int {
	fmt.Fprintln(os.Stderr, "remotemanager:", msg)
	ui.ShowStartupError(msg)
	return 1
}

// vpnDirectory picks where VPN configs are read from: the env override, else
// ~/.config/remotemanager/vpn (made by install.sh), else <binary dir>/VPN when
// running from a checkout that has one.
func vpnDirectory(env, cfgDir, appDir string) string {
	if env != "" {
		return env
	}
	dir := filepath.Join(cfgDir, "remotemanager", "vpn")
	if dev := filepath.Join(appDir, "VPN"); !dirExists(dir) && dirExists(dev) {
		return dev
	}
	return dir
}

func dirExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}
