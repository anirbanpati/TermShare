package gui

import (
	"fmt"

	"github.com/gotk3/gotk3/gdk"
	"github.com/gotk3/gotk3/glib"
	"github.com/gotk3/gotk3/gtk"
)

// MainWindow is the primary application window.
type MainWindow struct {
	*gtk.ApplicationWindow
	app     *gtk.Application
	stack   *gtk.Stack
	header  *gtk.HeaderBar
	backBtn *gtk.Button
}

// NewMainWindow creates the root GTK window with a native CSD header bar.
func NewMainWindow(app *gtk.Application) *MainWindow {
	win, _ := gtk.ApplicationWindowNew(app)
	win.SetTitle("TermShare")
	win.SetDefaultSize(960, 660)
	win.SetResizable(true)
	addClass(win, "termshare-window")

	// Prefer dark GTK theme
	if settings, err := gtk.SettingsGetDefault(); err == nil {
		settings.SetProperty("gtk-application-prefer-dark-theme", true)
	}

	// Load CSS
	provider, _ := gtk.CssProviderNew()
	provider.LoadFromData(AppCSS)
	screen, _ := gdk.ScreenGetDefault()
	gtk.AddProviderForScreen(screen, provider, gtk.STYLE_PROVIDER_PRIORITY_APPLICATION)

	// Native CSD header bar
	header, _ := gtk.HeaderBarNew()
	header.SetShowCloseButton(true)
	header.SetTitle("TermShare")
	header.SetSubtitle("P2P Terminal Sharing")
	win.SetTitlebar(header)

	// Back button (hidden on home)
	backBtn, _ := gtk.ButtonNewWithLabel("← Back")
	backBtn.SetNoShowAll(true)
	backBtn.Hide()
	header.PackStart(backBtn)

	// Page stack with slide transition
	stack, _ := gtk.StackNew()
	stack.SetTransitionType(gtk.STACK_TRANSITION_TYPE_SLIDE_LEFT_RIGHT)
	stack.SetTransitionDuration(250)
	win.Add(stack)

	mw := &MainWindow{
		ApplicationWindow: win,
		app:               app,
		stack:             stack,
		header:            header,
		backBtn:           backBtn,
	}

	// Home page
	home := newHomePage(mw)
	stack.AddNamed(home, "home")

	return mw
}

// ShowHome navigates back to the home page.
func (w *MainWindow) ShowHome() {
	glib.IdleAdd(func() {
		w.header.SetTitle("TermShare")
		w.header.SetSubtitle("P2P Terminal Sharing")
		w.backBtn.Hide()
		w.stack.SetVisibleChildName("home")
	})
}

// ShowHostSession switches to the host session view with the given code.
func (w *MainWindow) ShowHostSession(code string) {
	glib.IdleAdd(func() {
		if old, err := w.stack.GetChildByName("host"); err == nil && old != nil {
			w.stack.Remove(old)
		}
		hv := newHostView(w, code)
		w.stack.AddNamed(hv, "host")
		w.stack.ShowAll()
		w.header.SetTitle("TermShare  —  Hosting")
		w.header.SetSubtitle(fmt.Sprintf("Code: %s", code))
		w.backBtn.Show()
		w.backBtn.Connect("clicked", func() { w.ShowHome() })
		w.stack.SetVisibleChildName("host")
	})
}

// ShowGuestSession switches to the guest session view for the given code.
func (w *MainWindow) ShowGuestSession(code string) {
	glib.IdleAdd(func() {
		if old, err := w.stack.GetChildByName("guest"); err == nil && old != nil {
			w.stack.Remove(old)
		}
		gv := newGuestView(w, code)
		w.stack.AddNamed(gv, "guest")
		w.stack.ShowAll()
		w.header.SetTitle("TermShare  —  Guest")
		w.header.SetSubtitle(fmt.Sprintf("Session: %s", code))
		w.backBtn.Show()
		w.backBtn.Connect("clicked", func() { w.ShowHome() })
		w.stack.SetVisibleChildName("guest")
	})
}

// showErrorDialog shows a native GTK error dialog.
func showErrorDialog(parent *gtk.ApplicationWindow, msg string) {
	glib.IdleAdd(func() {
		d := gtk.MessageDialogNew(
			parent,
			gtk.DIALOG_MODAL|gtk.DIALOG_DESTROY_WITH_PARENT,
			gtk.MESSAGE_ERROR,
			gtk.BUTTONS_CLOSE,
			msg,
		)
		d.SetTitle("TermShare — Error")
		d.Run()
		d.Destroy()
	})
}
