package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/diamondburned/gotk4/pkg/core/glib"
	"github.com/diamondburned/gotk4/pkg/gdk/v4"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"remotemanager/internal/launch"
	"remotemanager/internal/profile"
)

// runSSH checks the profile's key file first: ssh's own complaints would
// show in a terminal window that closes as soon as ssh exits.
func (a *App) runSSH(p profile.Profile) {
	start := func() {
		if err := launch.SSH(p); err != nil {
			a.showError("SSH Error", err.Error())
		}
	}
	if p.KeyFile == "" {
		start()
		return
	}
	err := launch.CheckKeyFile(p.KeyFile)
	switch {
	case errors.Is(err, launch.ErrKeyTooOpen):
		a.ask("SSH Key", "ssh refuses this key: other users can read it.",
			p.KeyFile+"\n\nRestrict it to you only (chmod 600) and connect?",
			[]string{"Cancel", "Fix and Connect"}, 1, func(i int) {
				if i != 1 {
					return
				}
				if err := os.Chmod(p.KeyFile, 0o600); err != nil {
					a.showError("SSH Key", err.Error())
					return
				}
				start()
			})
	case err != nil:
		a.showError("SSH Key", err.Error())
	default:
		start()
	}
}

// runRDP starts FreeRDP in the background so the window stays usable, and
// handles the outcome back on the GTK thread.
func (a *App) runRDP(p profile.Profile, password string) {
	bin := launch.FreeRDPBinary(a.cfg.Wayland)
	if bin == "" {
		a.showError("RDP Error", "No FreeRDP 3 client found.\nInstall with: sudo apt install freerdp3-x11")
		return
	}
	share := p.ShareDir
	if share == "" {
		share = a.cfg.ShareDir
	}
	if fi, err := os.Stat(share); err != nil || !fi.IsDir() {
		// FreeRDP would silently skip it and Windows would show no share.
		a.showError("RDP Error", "Shared folder not found:\n"+share)
		return
	}
	args, err := launch.RDPArgs(p, password, share, a.currentMonitor(bin))
	if err != nil {
		a.showError("RDP Error", err.Error())
		return
	}
	a.startRDP(p, bin, args)
}

// startRDP runs one session in the background. Until FreeRDP reports the
// session is up, a small "Connecting to …" window with Cancel is shown and
// the row says "Connecting…"; then the row says "● Connected". How it ended
// decides the message: wrong credentials, could not connect (Retry), or a
// session that was up and ended (Reconnect — like the bash version, also
// after closing the window, since exit codes don't tell these apart).
func (a *App) startRDP(p profile.Profile, bin string, args []string) {
	ctx, cancel := context.WithCancel(context.Background())
	a.trackRDP(p.ID, +1, 0)
	progress, _ := a.progressWindow("RDP: "+p.Name, "Connecting to "+p.Name+"…",
		fmt.Sprintf("%s:%d", p.Host, p.Port), cancel)
	connected := false
	onConnected := func() {
		glib.IdleAdd(func() {
			connected = true
			a.trackRDP(p.ID, -1, +1)
			progress.Destroy()
		})
	}
	go func() {
		res, err := launch.RunRDP(ctx, bin, args, launch.RDPOptions{LogPath: rdpLogPath(a.cfg.RDPLogDir, p), OnConnected: onConnected})
		glib.IdleAdd(func() {
			cancel()
			if connected {
				a.trackRDP(p.ID, 0, -1)
			} else {
				a.trackRDP(p.ID, -1, 0)
				progress.Destroy()
			}
			again := func(i int) {
				if i == 1 {
					a.startRDP(p, bin, args)
				}
			}
			switch {
			case err != nil:
				a.showError("RDP Error", err.Error())
			case res.Outcome == launch.Cancelled:
			case res.Outcome == launch.AuthFailed:
				a.ask("Login Failed", "Could not sign in to "+p.Name+".", launch.Describe(res),
					[]string{"Close", "Try Again"}, 1, func(i int) {
						if i == 1 {
							a.showForm(p, a.launch)
						}
					})
			case !res.Connected:
				a.ask("Connection Failed", "Could not connect to "+p.Name+" ("+p.Host+").",
					launch.Describe(res), []string{"Close", "Retry"}, 1, again)
			case res.Outcome == launch.Lost:
				a.ask("Connection Lost", "The session to "+p.Name+" was lost. Reconnect?",
					launch.Describe(res), []string{"Close", "Reconnect"}, 1, again)
			default:
				a.ask("Session Ended", "The session to "+p.Name+" ended. Reconnect?",
					launch.Describe(res), []string{"Close", "Reconnect"}, 1, again)
			}
		})
	}()
}

// progressWindow shows a spinner with heading and detail until destroyed.
// Cancel, Escape or closing it calls cancel. The detail label can be
// updated (e.g. with the VPN state).
func (a *App) progressWindow(title, heading, detail string, cancel func()) (*gtk.Window, *gtk.Label) {
	w := gtk.NewWindow()
	w.SetTitle(title)
	w.SetTransientFor(&a.win.Window)
	w.SetResizable(false)
	w.SetDefaultSize(340, -1)
	box := vbox(10, 18)
	row := gtk.NewBox(gtk.OrientationHorizontal, 12)
	spin := gtk.NewSpinner()
	spin.Start()
	row.Append(spin)
	text := gtk.NewBox(gtk.OrientationVertical, 2)
	head := gtk.NewLabel("")
	head.SetMarkup("<b>" + escape(heading) + "</b>")
	head.SetXAlign(0)
	text.Append(head)
	sub := gtk.NewLabel(detail)
	sub.SetXAlign(0)
	text.Append(sub)
	row.Append(text)
	box.Append(row)
	buttons := buttonRow()
	stop := gtk.NewButtonWithLabel("Cancel")
	stop.ConnectClicked(func() { w.Close() })
	buttons.Append(stop)
	box.Append(buttons)
	w.SetChild(box)
	w.ConnectCloseRequest(func() bool {
		cancel()
		return false
	})
	keys := gtk.NewEventControllerKey()
	keys.ConnectKeyPressed(func(keyval, _ uint, _ gdk.ModifierType) bool {
		if keyval == gdk.KEY_Escape {
			w.Close()
			return true
		}
		return false
	})
	w.AddController(keys)
	w.Present()
	return w, sub
}

// currentMonitor returns FreeRDP's index of the monitor this window is on,
// so fullscreen (Ctrl+Alt+Enter) lands where the user is working. -1 if
// unknown, which leaves the choice to FreeRDP.
func (a *App) currentMonitor(bin string) int {
	surface := a.win.Window.Root.NativeSurface.Surface()
	if surface == nil {
		return -1
	}
	mon := a.win.Window.Widget.Display().MonitorAtSurface(surface)
	if mon == nil {
		return -1
	}
	g := mon.Geometry()
	return launch.FreeRDPMonitorAt(bin, g.X()+g.Width()/2, g.Y()+g.Height()/2)
}

// rdpLogPath is the profile's own log file, so sessions running at the same
// time don't overwrite each other's log: last-rdp-<label>.log.
func rdpLogPath(dir string, p profile.Profile) string {
	if dir == "" {
		return ""
	}
	name := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			return r
		}
		return '_'
	}, p.Name)
	if len(name) > 60 { // file names are limited to 255 bytes
		name = name[:60]
	}
	id := p.ID
	if len(id) > 8 {
		id = id[:8]
	}
	if strings.Trim(name, "._") == "" {
		return filepath.Join(dir, "last-rdp-"+id+".log")
	}
	// The ID keeps "A B" and "A_B" apart.
	return filepath.Join(dir, "last-rdp-"+name+"-"+id+".log")
}
