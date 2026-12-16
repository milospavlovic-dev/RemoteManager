// Package ui is the GTK4 front end.
package ui

import (
	"fmt"
	"os"
	"strings"

	"github.com/diamondburned/gotk4/pkg/core/glib"
	"github.com/diamondburned/gotk4/pkg/gdk/v4"
	"github.com/diamondburned/gotk4/pkg/gio/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"
	"github.com/diamondburned/gotk4/pkg/pango"

	"remotemanager/internal/launch"
	"remotemanager/internal/profile"
	"remotemanager/internal/vpn"
)

// Config holds paths and environment the UI needs.
type Config struct {
	Store     *profile.Store
	VPNDir    string
	ShareDir  string
	RDPLogDir string // folder for each profile's last RDP session log; "" = don't save
	VPNSocket string // OpenVPN management socket ("" = VPN in the GUI is off)
	VPNLog    string // OpenVPN output of the last VPN connection
	VPNUsers  string // remembered VPN usernames (JSON)
	Wayland   bool
	Notice    string // shown once at startup (e.g. import result), may be empty
	Version   string // shown dimmed at the right of the status line
}

type App struct {
	cfg      Config
	store    *profile.Store
	gtkApp   *gtk.Application
	win      *gtk.ApplicationWindow
	list     *gtk.ListBox
	search   *gtk.SearchEntry
	status   *gtk.Label
	rowIDs   []string             // profile ID per list row index
	badges   []*gtk.Label         // RDP session state per list row index
	rdp      map[string]*rdpCount // running RDP sessions per profile ID
	vpn      *vpnUI               // the VPN connection, nil if none
	vpnBtn   *gtk.Button
	vpnUsers vpn.Users
}

// appID is also the .desktop file and icon name used by install.sh.
const appID = "local.remotemanager"

func Run(cfg Config) int {
	a := &App{cfg: cfg, store: cfg.Store, rdp: map[string]*rdpCount{}, vpnUsers: vpn.Users{Path: cfg.VPNUsers}}
	a.gtkApp = gtk.NewApplication(appID, gio.ApplicationFlagsNone)
	a.gtkApp.ConnectActivate(func() {
		if a.win != nil { // second launch: just raise the window
			a.win.Present()
			return
		}
		a.build()
	})
	return a.gtkApp.Run(os.Args[:1])
}

func (a *App) build() {
	// install.sh puts our icon in the theme under the app ID, so GNOME also
	// matches the window to local.remotemanager.desktop. Running from a
	// checkout it is not there; use a stock icon instead.
	icon := appID
	if !gtk.IconThemeGetForDisplay(gdk.DisplayGetDefault()).HasIcon(icon) {
		icon = "network-workgroup"
	}
	gtk.WindowSetDefaultIconName(icon)
	a.win = gtk.NewApplicationWindow(a.gtkApp)
	a.win.SetTitle("Remote Access Manager")
	a.win.SetDefaultSize(560, 650)

	root := vbox(10, 12)

	a.status = gtk.NewLabel("")
	a.status.SetXAlign(0)
	a.status.SetHExpand(true)
	// A long VPN name must not widen the window for good.
	a.status.SetEllipsize(pango.EllipsizeEnd)
	top := gtk.NewBox(gtk.OrientationHorizontal, 8)
	top.Append(a.status)
	if a.cfg.Version != "" {
		v := gtk.NewLabel(versionText(a.cfg.Version))
		v.AddCSSClass("dim-label")
		v.SetTooltipText("Remote Access Manager " + a.cfg.Version)
		top.Append(v)
	}
	root.Append(top)

	a.search = gtk.NewSearchEntry()
	a.search.SetKeyCaptureWidget(a.win)
	a.search.ConnectSearchChanged(func() {
		a.list.InvalidateFilter()
		a.selectFirstVisible()
	})
	a.search.ConnectActivate(a.connectSelected)
	root.Append(a.search)

	a.list = gtk.NewListBox()
	a.list.SetSelectionMode(gtk.SelectionBrowse)
	// A single click only selects (e.g. before Delete); double-click or
	// Enter opens the connection form.
	a.list.SetActivateOnSingleClick(false)
	placeholder := gtk.NewLabel("No profiles. Click Add to create one.")
	placeholder.AddCSSClass("dim-label")
	placeholder.SetMarginTop(24)
	a.list.SetPlaceholder(placeholder)
	a.list.SetFilterFunc(func(row *gtk.ListBoxRow) bool { return a.visible(row.Index()) })
	a.list.ConnectRowActivated(func(*gtk.ListBoxRow) { a.connectSelected() })
	scroll := gtk.NewScrolledWindow()
	scroll.SetVExpand(true)
	scroll.SetChild(a.list)
	frame := gtk.NewFrame("")
	frame.SetChild(scroll)
	root.Append(frame)

	buttons := gtk.NewBox(gtk.OrientationHorizontal, 8)
	add := func(label string, f func()) *gtk.Button {
		b := gtk.NewButtonWithLabel(label)
		b.ConnectClicked(f)
		buttons.Append(b)
		return b
	}
	connect := add("Connect", a.connectSelected)
	connect.AddCSSClass("suggested-action")
	add("Add New", a.addNew)
	add("Delete", a.deleteSelected)
	spacer := gtk.NewBox(gtk.OrientationHorizontal, 0)
	spacer.SetHExpand(true)
	buttons.Append(spacer)
	a.vpnBtn = add("VPN", a.vpnClick)
	root.Append(buttons)

	a.win.SetChild(root)
	a.reload("")
	a.attachVPN()
	a.updateStatus()
	glib.TimeoutSecondsAdd(3, func() bool { a.updateStatus(); return true })
	a.win.Present()

	if missing := launch.MissingTools(); len(missing) > 0 {
		a.ask("System Check", "Some tools are missing:",
			"• "+strings.Join(missing, "\n• ")+
				"\n\nInstall with:\nsudo apt install freerdp3-x11 openssh-client openvpn pkexec",
			[]string{"OK"}, 0, nil)
	}
	if a.cfg.Notice != "" {
		a.ask("Remote Access Manager", a.cfg.Notice, "", []string{"OK"}, 0, nil)
	}
}

// versionText is "v1.0.5" for a release build; "dev" or a git describe
// string (e.g. "1.0.5-1-g4efeef0") is shown as it is.
func versionText(v string) string {
	if v != "" && v[0] >= '0' && v[0] <= '9' {
		return "v" + v
	}
	return v
}

func rowText(p profile.Profile) string {
	return fmt.Sprintf("%s: %s (%s)", p.Type.Label(), p.Name, p.Host)
}

func (a *App) updateStatus() {
	text := "Network Status: VPN is " + a.vpnStatus()
	var total rdpCount
	for _, c := range a.rdp {
		total.connecting += c.connecting
		total.connected += c.connected
	}
	if total.connecting > 0 {
		text += fmt.Sprintf("   ·   RDP: <span color='#c68000'><b>%d connecting</b></span>", total.connecting)
	}
	if total.connected > 0 {
		text += fmt.Sprintf("   ·   RDP: <span color='green'><b>%d connected</b></span>", total.connected)
	}
	a.status.SetMarkup(text)
}

// rdpCount is how many RDP sessions of one profile are in each state.
type rdpCount struct{ connecting, connected int }

// trackRDP moves session counts for a profile (e.g. -1 connecting, +1
// connected) and updates the row markers and the status line.
func (a *App) trackRDP(id string, connecting, connected int) {
	c := a.rdp[id]
	if c == nil {
		c = &rdpCount{}
		a.rdp[id] = c
	}
	c.connecting += connecting
	c.connected += connected
	if c.connecting <= 0 && c.connected <= 0 {
		delete(a.rdp, id)
	}
	a.refreshBadges()
	a.updateStatus()
}

func (a *App) refreshBadges() {
	for i, id := range a.rowIDs {
		if i >= len(a.badges) {
			return
		}
		c := a.rdp[id]
		switch {
		case c == nil:
			a.badges[i].SetText("")
		case c.connected > 1:
			a.badges[i].SetMarkup(fmt.Sprintf("<span color='green'><b>● Connected ×%d</b></span>", c.connected))
		case c.connected == 1:
			a.badges[i].SetMarkup("<span color='green'><b>● Connected</b></span>")
		default:
			a.badges[i].SetMarkup("<span color='#c68000'><b>◌ Connecting…</b></span>")
		}
	}
}

// reload rebuilds the list from the store and selects selectID if given.
func (a *App) reload(selectID string) {
	a.list.RemoveAll()
	profiles := a.store.List()
	// Fill rowIDs before appending: GTK runs the filter func during Append,
	// and the filter looks rows up by index in rowIDs.
	a.rowIDs = a.rowIDs[:0]
	for _, p := range profiles {
		a.rowIDs = append(a.rowIDs, p.ID)
	}
	a.badges = a.badges[:0]
	for _, p := range profiles {
		row := gtk.NewBox(gtk.OrientationHorizontal, 8)
		row.SetMarginTop(6)
		row.SetMarginBottom(6)
		row.SetMarginStart(8)
		row.SetMarginEnd(8)
		l := gtk.NewLabel(rowText(p))
		l.SetXAlign(0)
		l.SetHExpand(true)
		badge := gtk.NewLabel("")
		row.Append(l)
		row.Append(badge)
		a.badges = append(a.badges, badge)
		a.list.Append(row)
	}
	a.refreshBadges()
	for i, id := range a.rowIDs {
		if id == selectID {
			if !a.visible(i) { // e.g. a new profile that the search text hides
				a.search.SetText("")
				a.list.InvalidateFilter()
			}
			a.list.SelectRow(a.list.RowAtIndex(i))
			return
		}
	}
	a.selectFirstVisible()
}

func (a *App) profileAt(i int) (profile.Profile, bool) {
	if i < 0 || i >= len(a.rowIDs) {
		return profile.Profile{}, false
	}
	return a.store.Get(a.rowIDs[i])
}

// visible reports whether row i matches the search text (the list filter).
func (a *App) visible(i int) bool {
	p, ok := a.profileAt(i)
	if !ok {
		return false
	}
	q := strings.ToLower(strings.TrimSpace(a.search.Text()))
	return q == "" || strings.Contains(strings.ToLower(rowText(p)), q)
}

func (a *App) selectFirstVisible() {
	for i := range a.rowIDs {
		if row := a.list.RowAtIndex(i); row != nil && a.visible(i) {
			a.list.SelectRow(row)
			return
		}
	}
}

func (a *App) selected() (profile.Profile, bool) {
	row := a.list.SelectedRow()
	if row == nil || !a.visible(row.Index()) {
		return profile.Profile{}, false
	}
	return a.profileAt(row.Index())
}

func (a *App) connectSelected() {
	p, ok := a.selected()
	if !ok {
		return
	}
	a.showForm(p, a.launch)
}

func (a *App) addNew() {
	a.ask("Add New", "Select protocol", "", []string{"Cancel", "SSH", "RDP"}, 2, func(i int) {
		var t profile.Type
		switch i {
		case 1:
			t = profile.SSH
		case 2:
			t = profile.RDP
		default:
			return
		}
		p := profile.Profile{Type: t, Port: t.DefaultPort()}
		if t == profile.RDP {
			p.Domain = "WORKGROUP"
		}
		a.showForm(p, a.launch)
	})
}

func (a *App) deleteSelected() {
	p, ok := a.selected()
	if !ok {
		return
	}
	a.confirm("Delete Profile", fmt.Sprintf("Remove profile %q?", p.Name), "Delete", func() {
		if err := a.store.Delete(p.ID); err != nil {
			a.showError("Error", err.Error())
			return
		}
		a.reload("")
	})
}

func (a *App) launch(p profile.Profile, password string) {
	if p.Type == profile.SSH {
		a.runSSH(p)
		return
	}
	a.runRDP(p, password)
}
