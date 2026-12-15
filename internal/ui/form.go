package ui

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/diamondburned/gotk4/pkg/gio/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"remotemanager/internal/profile"
)

// showForm opens the connection form for p (new if p.ID == ""). On Connect
// the profile is validated and saved, then onSubmit gets the stored profile
// and the password (RDP only; never saved).
func (a *App) showForm(p profile.Profile, onSubmit func(profile.Profile, string)) {
	w := a.modal(p.Type.Label()+" Connection", 420)
	box := vbox(10, 18)

	grid := gtk.NewGrid()
	grid.SetRowSpacing(8)
	grid.SetColumnSpacing(12)
	row := 0
	addRow := func(label string, field gtk.Widgetter) {
		l := gtk.NewLabel(label)
		l.SetXAlign(1)
		grid.Attach(l, 0, row, 1, 1)
		gtk.BaseWidget(field).SetHExpand(true)
		grid.Attach(field, 1, row, 1, 1)
		row++
	}
	entry := func(label, value string) *gtk.Entry {
		e := gtk.NewEntry()
		e.SetText(value)
		addRow(label, e)
		return e
	}

	name := entry("Label", p.Name)
	host := entry("Server / IP", p.Host)
	port := entry("Port", strconv.Itoa(p.Port))
	user := entry("User", p.User)
	var domain *gtk.Entry
	var pass *gtk.PasswordEntry
	var full *gtk.CheckButton
	var share *gtk.Entry
	if p.Type == profile.RDP {
		domain = entry("Domain", p.Domain)
		pass = gtk.NewPasswordEntry()
		pass.SetShowPeekIcon(true)
		addRow("Password", pass)
		full = gtk.NewCheckButtonWithLabel("Fullscreen on this monitor")
		full.SetActive(p.Fullscreen)
		addRow("Display", full)
		share = gtk.NewEntry()
		share.SetText(p.ShareDir)
		share.SetPlaceholderText("home folder (default)")
		share.SetHExpand(true)
		browse := gtk.NewButtonWithLabel("Browse…")
		browse.ConnectClicked(func() { a.pickFolder(w, share) })
		shareRow := gtk.NewBox(gtk.OrientationHorizontal, 6)
		shareRow.Append(share)
		shareRow.Append(browse)
		addRow("Shared folder", shareRow)
	}
	var key *gtk.Entry
	if p.Type == profile.SSH {
		key = gtk.NewEntry()
		key.SetText(p.KeyFile)
		key.SetPlaceholderText("default keys / ssh-agent")
		key.SetHExpand(true)
		browse := gtk.NewButtonWithLabel("Browse…")
		browse.ConnectClicked(func() { a.pickKeyFile(w, key) })
		keyRow := gtk.NewBox(gtk.OrientationHorizontal, 6)
		keyRow.Append(key)
		keyRow.Append(browse)
		addRow("Key file", keyRow)
	}
	box.Append(grid)

	note := "Password or key passphrase is asked in the terminal and never saved."
	if p.Type == profile.RDP {
		note = "Password is used for this session only and will not be saved."
	}
	hint := gtk.NewLabel(note)
	hint.AddCSSClass("dim-label")
	hint.SetXAlign(0)
	hint.SetWrap(true)
	box.Append(hint)

	submit := func() {
		n, err := strconv.Atoi(strings.TrimSpace(port.Text()))
		if err != nil {
			a.showError("Validation Error", "Port must be a number between 1 and 65535")
			return
		}
		next := p
		next.Name, next.Host, next.Port, next.User = name.Text(), host.Text(), n, user.Text()
		password := ""
		if domain != nil {
			next.Domain = domain.Text()
			next.Fullscreen = full.Active()
			next.ShareDir = expandHome(strings.TrimSpace(share.Text()))
			password = pass.Text()
		}
		if key != nil {
			next.KeyFile = expandHome(strings.TrimSpace(key.Text()))
		}
		saved, err := a.store.Upsert(next)
		if err != nil {
			a.showError("Validation Error", err.Error())
			return
		}
		w.Close()
		a.reload(saved.ID)
		onSubmit(saved, password)
	}

	for _, e := range []*gtk.Entry{name, host, port, user, domain, key, share} {
		if e != nil {
			e.ConnectActivate(submit)
		}
	}
	if pass != nil {
		pass.ConnectActivate(submit)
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
	// Existing RDP profile: jump straight to the password.
	if pass != nil && p.ID != "" {
		pass.GrabFocus()
	} else {
		name.GrabFocus()
	}
}

// pickKeyFile opens a file chooser in ~/.ssh and puts the chosen path into
// entry.
func (a *App) pickKeyFile(parent *gtk.Window, entry *gtk.Entry) {
	fd := gtk.NewFileDialog()
	fd.SetTitle("Choose SSH private key")
	start := filepath.Dir(entry.Text())
	if entry.Text() == "" {
		home, _ := os.UserHomeDir()
		start = filepath.Join(home, ".ssh")
	}
	fd.SetInitialFolder(gio.NewFileForPath(start))
	fd.Open(context.Background(), parent, func(res gio.AsyncResulter) {
		f, err := fd.OpenFinish(res)
		if err != nil {
			return // cancelled
		}
		entry.SetText(f.Path())
	})
}

// pickFolder opens a folder chooser and puts the chosen path into entry.
func (a *App) pickFolder(parent *gtk.Window, entry *gtk.Entry) {
	fd := gtk.NewFileDialog()
	fd.SetTitle("Choose folder to share")
	start := expandHome(strings.TrimSpace(entry.Text()))
	if start == "" {
		start, _ = os.UserHomeDir()
	}
	fd.SetInitialFolder(gio.NewFileForPath(start))
	fd.SelectFolder(context.Background(), parent, func(res gio.AsyncResulter) {
		f, err := fd.SelectFolderFinish(res)
		if err != nil {
			return // cancelled
		}
		entry.SetText(f.Path())
	})
}

// expandHome turns a typed "~/..." into an absolute path; ssh would expand
// it too, but CheckKeyFile and the stored profile need the real path.
func expandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, strings.TrimPrefix(p, "~"))
		}
	}
	return p
}
