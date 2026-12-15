package ui

import (
	"os"
	"strings"

	"github.com/diamondburned/gotk4/pkg/gdk/v4"
	"github.com/diamondburned/gotk4/pkg/gio/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"
)

func escape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

// modal creates a modal window transient for the main window. Escape closes it.
func (a *App) modal(title string, width int) *gtk.Window {
	w := gtk.NewWindow()
	w.SetTitle(title)
	w.SetModal(true)
	w.SetTransientFor(&a.win.Window)
	w.SetDefaultSize(width, -1)
	w.SetResizable(false)
	keys := gtk.NewEventControllerKey()
	keys.ConnectKeyPressed(func(keyval, _ uint, _ gdk.ModifierType) bool {
		if keyval == gdk.KEY_Escape {
			w.Close()
			return true
		}
		return false
	})
	w.AddController(keys)
	return w
}

func vbox(spacing, margin int) *gtk.Box {
	b := gtk.NewBox(gtk.OrientationVertical, spacing)
	b.SetMarginTop(margin)
	b.SetMarginBottom(margin)
	b.SetMarginStart(margin)
	b.SetMarginEnd(margin)
	return b
}

func buttonRow() *gtk.Box {
	b := gtk.NewBox(gtk.OrientationHorizontal, 8)
	b.SetHAlign(gtk.AlignEnd)
	b.SetMarginTop(8)
	return b
}

// ask shows a message with buttons and calls cb with the index of the button
// pressed, or -1 if the window was closed. defIdx is the highlighted button.
func (a *App) ask(title, message, detail string, buttons []string, defIdx int, cb func(int)) {
	w := a.modal(title, 360)
	box := vbox(8, 18)

	msg := gtk.NewLabel("")
	msg.SetMarkup("<b>" + escape(message) + "</b>")
	msg.SetXAlign(0)
	msg.SetWrap(true)
	box.Append(msg)
	var d *gtk.Label
	if detail != "" {
		d = gtk.NewLabel(detail)
		d.SetXAlign(0)
		d.SetWrap(true)
		d.SetSelectable(true)
		box.Append(d)
	}

	answered := false
	answer := func(i int) {
		if answered {
			return
		}
		answered = true
		w.Close()
		if cb != nil {
			cb(i)
		}
	}
	row := buttonRow()
	var def *gtk.Button
	for i, label := range buttons {
		btn := gtk.NewButtonWithLabel(label)
		btn.ConnectClicked(func() { answer(i) })
		if i == defIdx {
			btn.AddCSSClass("suggested-action")
			w.SetDefaultWidget(btn)
			def = btn
		}
		row.Append(btn)
	}
	box.Append(row)
	w.ConnectCloseRequest(func() bool {
		if !answered {
			answered = true
			if cb != nil {
				cb(-1)
			}
		}
		return false
	})
	w.SetChild(box)
	w.Present()
	// Otherwise focus lands on the first button (Enter = Cancel) or on the
	// selectable detail, which then shows fully selected.
	if def != nil {
		def.GrabFocus()
	}
	if d != nil {
		d.SelectRegion(0, 0)
	}
}

func (a *App) showError(title, message string) {
	a.ask(title, message, "", []string{"OK"}, 0, nil)
}

func (a *App) confirm(title, message string, yes string, cb func()) {
	a.ask(title, message, "", []string{"Cancel", yes}, 1, func(i int) {
		if i == 1 {
			cb()
		}
	})
}

// ShowStartupError shows message in a window of its own, for errors that stop
// the app before its main window exists: started from the menu, stderr is
// seen by nobody.
func ShowStartupError(message string) {
	app := gtk.NewApplication(appID+".error", gio.ApplicationNonUnique)
	app.ConnectActivate(func() {
		w := gtk.NewApplicationWindow(app)
		w.SetTitle("Remote Access Manager")
		w.SetResizable(false)
		box := vbox(8, 18)
		head := gtk.NewLabel("")
		head.SetMarkup("<b>Remote Access Manager could not start</b>")
		head.SetXAlign(0)
		box.Append(head)
		msg := gtk.NewLabel(message)
		msg.SetXAlign(0)
		msg.SetWrap(true)
		msg.SetMaxWidthChars(60)
		msg.SetSelectable(true)
		box.Append(msg)
		row := buttonRow()
		ok := gtk.NewButtonWithLabel("Close")
		ok.ConnectClicked(w.Close)
		row.Append(ok)
		box.Append(row)
		w.SetChild(box)
		w.Present()
		ok.GrabFocus()
		msg.SelectRegion(0, 0)
	})
	app.Run(os.Args[:1])
}
