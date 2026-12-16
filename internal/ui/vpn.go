package ui

import (
	"errors"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"

	"github.com/diamondburned/gotk4/pkg/core/glib"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"remotemanager/internal/launch"
	"remotemanager/internal/vpn"
)

// vpnUI is the GUI side of the one VPN connection the app runs.
type vpnUI struct {
	s        *vpn.Session
	config   string // .ovpn file name
	state    string // last OpenVPN state
	progress *gtk.Window
	detail   *gtk.Label
	dialog   *gtk.Window // login / key password, while open
}

func (v *vpnUI) name() string { return strings.TrimSuffix(v.config, ".ovpn") }

func (v *vpnUI) closeWindows() {
	if v.progress != nil {
		v.progress.Destroy()
		v.progress, v.detail = nil, nil
	}
	if v.dialog != nil {
		v.dialog.Destroy()
		v.dialog = nil
	}
}

// vpnStatus is the VPN part of the status line.
func (a *App) vpnStatus() string {
	if v := a.vpn; v != nil {
		name := " (" + escape(v.name()) + ")"
		switch v.state {
		case "CONNECTED":
			return "<span color='green'><b>CONNECTED</b></span>" + name
		case "RECONNECTING":
			return "<span color='#c68000'><b>RECONNECTING…</b></span>" + name
		}
		return "<span color='#c68000'><b>CONNECTING…</b></span>" + name
	}
	if launch.VPNActive() { // a tunnel the app did not start
		return "<span color='green'><b>CONNECTED</b></span>"
	}
	return "<span color='red'><b>INACTIVE</b></span>"
}

func (a *App) updateVPN() {
	if a.vpnBtn != nil {
		if a.vpn != nil {
			a.vpnBtn.SetLabel("Disconnect VPN")
		} else {
			a.vpnBtn.SetLabel("VPN")
		}
	}
	a.updateStatus()
}

// stateText explains an OpenVPN state in the Connecting window.
func stateText(state, detail string) string {
	switch state {
	case "CONNECTING", "RESOLVE", "TCP_CONNECT", "WAIT":
		return "Contacting the server…"
	case "AUTH", "AUTH_PENDING":
		return "Signing in…"
	case "GET_CONFIG":
		return "Getting the configuration…"
	case "ASSIGN_IP", "ADD_ROUTES":
		return "Setting up the tunnel…"
	case "RECONNECTING":
		if detail != "" {
			return "Reconnecting (" + detail + ")…"
		}
		return "Reconnecting…"
	}
	return state
}

// vpnClick is the VPN button: pick a config, or disconnect the running one.
func (a *App) vpnClick() {
	if v := a.vpn; v != nil {
		a.confirm("Disconnect VPN", "Disconnect from "+v.name()+"?", "Disconnect", v.s.Disconnect)
		return
	}
	a.chooseVPN()
}

// attachVPN picks up an OpenVPN left running by an earlier run of the app.
func (a *App) attachVPN() {
	if a.cfg.VPNSocket == "" {
		return
	}
	v := &vpnUI{}
	s, err := vpn.Attach(a.cfg.VPNSocket, a.vpnHandler(v))
	if err != nil {
		return
	}
	v.s, v.config = s, s.Name+".ovpn"
	a.vpn = v
	a.updateVPN()
}

func (a *App) startVPN(config string) {
	pkexec, err := exec.LookPath("pkexec")
	if err != nil {
		a.showError("VPN Error", "pkexec not found (needed to run OpenVPN as root).\nInstall with: sudo apt install pkexec")
		return
	}
	ovpn := launch.OpenVPNBinary()
	if ovpn == "" {
		a.showError("VPN Error", "OpenVPN not found.\nInstall with: sudo apt install openvpn")
		return
	}
	for _, d := range []string{filepath.Dir(a.cfg.VPNSocket), filepath.Dir(a.cfg.VPNLog)} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			a.showError("VPN Error", err.Error())
			return
		}
	}
	// The management socket is limited to this user; without a username any
	// local user could answer the VPN's password prompt, so don't start.
	me := ""
	if u, err := user.Current(); err == nil {
		me = u.Username
	}
	for _, env := range []string{"USER", "LOGNAME"} { // account lookup can fail on some LDAP/sssd setups
		if me == "" {
			me = os.Getenv(env)
		}
	}
	if me == "" {
		a.showError("VPN Error", "Cannot tell which user is running the program, so the VPN control socket could not be limited to you. The VPN was not started.")
		return
	}
	v := &vpnUI{config: config}
	s, err := vpn.Start(v.name(), vpn.Options{
		Elevate: []string{pkexec}, OpenVPN: ovpn,
		Dir: a.cfg.VPNDir, Config: config,
		Socket: a.cfg.VPNSocket, ClientUser: me, LogPath: a.cfg.VPNLog,
	}, a.vpnHandler(v))
	if err != nil {
		a.showError("VPN Error", err.Error())
		return
	}
	v.s = s
	a.vpn = v
	v.progress, v.detail = a.progressWindow("VPN: "+v.name(), "Connecting VPN "+v.name()+"…",
		"Waiting for authorization…", s.Disconnect)
	a.updateVPN()
}

// vpnHandler turns OpenVPN's reports into GUI updates on the GTK thread.
func (a *App) vpnHandler(v *vpnUI) vpn.Handler {
	return vpn.Handler{
		State: func(state, detail string) {
			glib.IdleAdd(func() {
				v.state = state
				if state == "CONNECTED" {
					v.closeWindows()
				} else if v.detail != nil {
					v.detail.SetText(stateText(state, detail))
				}
				a.updateVPN()
			})
		},
		NeedAuth: func(retry bool) {
			glib.IdleAdd(func() { a.vpnLogin(v, retry, true) })
		},
		NeedKey: func(retry bool) {
			glib.IdleAdd(func() { a.vpnLogin(v, retry, false) })
		},
		Done: func(r vpn.Result) {
			glib.IdleAdd(func() { a.vpnDone(v, r) })
		},
	}
}

func (a *App) vpnDone(v *vpnUI, r vpn.Result) {
	v.closeWindows()
	if a.vpn == v {
		a.vpn = nil
	}
	a.updateVPN()
	again := func(i int) {
		if i == 1 && a.vpn == nil {
			a.startVPN(v.config)
		}
	}
	detail := ""
	if r.Err != nil {
		detail = r.Err.Error()
	}
	switch {
	case r.Stopped, errors.Is(r.Err, vpn.ErrDismissed):
	case !r.Connected:
		if detail == "" {
			detail = "OpenVPN stopped before the tunnel was up."
		}
		a.ask("VPN Failed", "Could not connect VPN "+v.name()+".",
			detail+"\n\nLog: "+a.cfg.VPNLog, []string{"Close", "Retry"}, 1, again)
	default:
		a.ask("VPN Disconnected", "The VPN "+v.name()+" was disconnected. Reconnect?",
			detail, []string{"Close", "Reconnect"}, 1, again)
	}
}

// vpnLogin asks for the VPN username and password (auth) or for the
// private key password (!auth). Closing it stops the connection.
func (a *App) vpnLogin(v *vpnUI, retry, auth bool) {
	if a.vpn != v {
		return
	}
	if v.dialog != nil {
		v.dialog.Destroy()
	}
	title, heading := "VPN Login", "Sign in to VPN "+v.name()
	wrong := "Wrong username or password. Try again."
	if !auth {
		title, heading = "VPN Certificate", "Password for the certificate of "+v.name()
		wrong = "Wrong password. Try again."
	}
	w := a.modal(title, 380)
	v.dialog = w
	box := vbox(10, 18)
	msg := gtk.NewLabel("")
	msg.SetMarkup("<b>" + escape(heading) + "</b>")
	msg.SetXAlign(0)
	box.Append(msg)
	if retry {
		bad := gtk.NewLabel("")
		bad.SetMarkup("<span color='red'>" + escape(wrong) + "</span>")
		bad.SetXAlign(0)
		box.Append(bad)
	}
	grid := gtk.NewGrid()
	grid.SetRowSpacing(8)
	grid.SetColumnSpacing(12)
	var userEntry *gtk.Entry
	row := 0
	if auth {
		userEntry = gtk.NewEntry()
		userEntry.SetText(a.vpnUsers.Get(v.config))
		userEntry.SetHExpand(true)
		l := gtk.NewLabel("Username")
		l.SetXAlign(1)
		grid.Attach(l, 0, row, 1, 1)
		grid.Attach(userEntry, 1, row, 1, 1)
		row++
	}
	pass := gtk.NewPasswordEntry()
	pass.SetShowPeekIcon(true)
	pass.SetHExpand(true)
	l := gtk.NewLabel("Password")
	l.SetXAlign(1)
	grid.Attach(l, 0, row, 1, 1)
	grid.Attach(pass, 1, row, 1, 1)
	box.Append(grid)
	hint := gtk.NewLabel("Used for this connection only and never saved.")
	hint.AddCSSClass("dim-label")
	hint.SetXAlign(0)
	box.Append(hint)

	sent := false
	submit := func() {
		p := pass.Text()
		u := ""
		if userEntry != nil {
			u = strings.TrimSpace(userEntry.Text())
			if u == "" {
				userEntry.GrabFocus()
				return
			}
		}
		if strings.ContainsAny(u+p, "\r\n") {
			a.showError("VPN", "Username and password cannot contain line breaks")
			return
		}
		sent = true
		v.dialog = nil
		w.Close()
		if auth {
			_ = a.vpnUsers.Set(v.config, u)
			v.s.Auth(u, p)
		} else {
			v.s.KeyPassword(p)
		}
	}
	w.ConnectCloseRequest(func() bool {
		if !sent {
			v.dialog = nil
			v.s.Disconnect()
		}
		return false
	})
	pass.ConnectActivate(submit)
	if userEntry != nil {
		userEntry.ConnectActivate(submit)
	}
	buttons := buttonRow()
	cancel := gtk.NewButtonWithLabel("Cancel")
	cancel.ConnectClicked(w.Close)
	ok := gtk.NewButtonWithLabel("Connect")
	ok.AddCSSClass("suggested-action")
	ok.ConnectClicked(submit)
	buttons.Append(cancel)
	buttons.Append(ok)
	box.Append(buttons)
	w.SetChild(box)
	w.Present()
	if userEntry != nil && userEntry.Text() == "" {
		userEntry.GrabFocus()
	} else {
		pass.GrabFocus()
	}
}

func (a *App) chooseVPN() {
	configs, err := launch.VPNConfigs(a.cfg.VPNDir)
	if err != nil {
		a.showError("VPN Error", "VPN directory not found:\n"+a.cfg.VPNDir+"\n\nCreate it and add .ovpn config files.")
		return
	}
	if len(configs) == 0 {
		a.showError("VPN", "No .ovpn config files found in:\n"+a.cfg.VPNDir)
		return
	}

	w := a.modal("Select VPN", 420)
	box := vbox(10, 14)
	list := gtk.NewListBox()
	list.SetSelectionMode(gtk.SelectionBrowse)
	for _, c := range configs {
		l := gtk.NewLabel(c)
		l.SetXAlign(0)
		l.SetMarginTop(6)
		l.SetMarginBottom(6)
		l.SetMarginStart(8)
		list.Append(l)
	}
	list.SelectRow(list.RowAtIndex(0))
	start := func() {
		row := list.SelectedRow()
		if row == nil {
			return
		}
		w.Close()
		a.startVPN(configs[row.Index()])
	}
	list.ConnectRowActivated(func(*gtk.ListBoxRow) { start() })
	frame := gtk.NewFrame("")
	frame.SetChild(list)
	box.Append(frame)

	buttons := buttonRow()
	cancel := gtk.NewButtonWithLabel("Cancel")
	cancel.ConnectClicked(w.Close)
	ok := gtk.NewButtonWithLabel("Connect")
	ok.AddCSSClass("suggested-action")
	ok.ConnectClicked(start)
	buttons.Append(cancel)
	buttons.Append(ok)
	box.Append(buttons)

	w.SetChild(box)
	w.Present()
	list.GrabFocus()
}
