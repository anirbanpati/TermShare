package gui

import (
	"fmt"
	"strings"

	"github.com/gotk3/gotk3/gdk"
	"github.com/gotk3/gotk3/glib"
	"github.com/gotk3/gotk3/gtk"
	tswebrtc "github.com/termshare/termshare/internal/webrtc"
)

// startHostSession runs in a goroutine: starts the WebRTC host and
// switches the UI to the host view once we have the session code.
func startHostSession(win *MainWindow) {
	codeCh := make(chan string, 1)
	errCh := make(chan error, 1)

	go func() {
		err := tswebrtc.RunHostGUI(tswebrtc.HostOptions{}, codeCh)
		if err != nil {
			errCh <- err
		}
	}()

	select {
	case code := <-codeCh:
		win.ShowHostSession(code)
	case err := <-errCh:
		showErrorDialog(win.ApplicationWindow, fmt.Sprintf("Failed to start session:\n%v", err))
	}
}

// startGuestSession runs in a goroutine: starts the WebRTC guest connection.
func startGuestSession(win *MainWindow, code string) {
	err := tswebrtc.RunGuestGUI(tswebrtc.GuestOptions{Code: code})
	if err != nil {
		showErrorDialog(win.ApplicationWindow, fmt.Sprintf("Connection failed:\n%v", err))
	}
}

// ── Host view ─────────────────────────────────────────────────────────────────

// newHostView builds the host session page: code display + terminal output.
func newHostView(win *MainWindow, code string) gtk.IWidget {
	root, _ := gtk.BoxNew(gtk.ORIENTATION_VERTICAL, 0)
	addClass(root, "session-root")

	codePanel := buildCodePanel(win, code, "HOST")
	root.PackStart(codePanel, false, false, 0)

	sep, _ := gtk.SeparatorNew(gtk.ORIENTATION_HORIZONTAL)
	addClass(sep, "home-divider")
	root.PackStart(sep, false, false, 0)

	tv, tw := newTerminalWidget()
	root.PackStart(tw, true, true, 0)

	sb, statusLabel, dotWidget := buildStatusBar("Waiting for guest to connect…", "waiting")
	root.PackEnd(sb, false, false, 0)

	tswebrtc.SetHostOutputWriter(func(p []byte) {
		cp := make([]byte, len(p))
		copy(cp, p)
		glib.IdleAdd(func() { appendToTerminal(tv, cp) })
	})

	tswebrtc.SetHostStatusCallback(func(status string) {
		glib.IdleAdd(func() {
			switch {
			case strings.Contains(status, "connected") || strings.Contains(status, "Connected"):
				statusLabel.SetText("Guest connected  •  Session active")
				setDotState(dotWidget, "connected")
			case strings.Contains(status, "error"):
				statusLabel.SetText(status)
				setDotState(dotWidget, "error")
			default:
				statusLabel.SetText(status)
			}
		})
	})

	return root
}

// ── Guest view ────────────────────────────────────────────────────────────────

// newGuestView builds the guest session page: status panel + interactive terminal.
func newGuestView(win *MainWindow, code string) gtk.IWidget {
	root, _ := gtk.BoxNew(gtk.ORIENTATION_VERTICAL, 0)
	addClass(root, "session-root")

	statusPanel := buildGuestStatusPanel(code)
	root.PackStart(statusPanel, false, false, 0)

	sep, _ := gtk.SeparatorNew(gtk.ORIENTATION_HORIZONTAL)
	addClass(sep, "home-divider")
	root.PackStart(sep, false, false, 0)

	tv, tw := newTerminalWidget()
	tv.SetEditable(true)
	root.PackStart(tw, true, true, 0)

	sb, statusLabel, dotWidget := buildStatusBar("Connecting…", "waiting")
	root.PackEnd(sb, false, false, 0)

	tswebrtc.SetGuestOutputWriter(func(p []byte) {
		cp := make([]byte, len(p))
		copy(cp, p)
		glib.IdleAdd(func() { appendToTerminal(tv, cp) })
	})

	tswebrtc.SetGuestStatusCallback(func(status string) {
		glib.IdleAdd(func() {
			switch {
			case strings.Contains(status, "Connected") || strings.Contains(status, "active"):
				statusLabel.SetText("Connected  •  Session active")
				setDotState(dotWidget, "connected")
			case strings.Contains(status, "error") || strings.Contains(status, "failed"):
				statusLabel.SetText(status)
				setDotState(dotWidget, "error")
			default:
				statusLabel.SetText(status)
			}
		})
	})

	// Forward key presses to the host via WebRTC
	tv.Connect("key-press-event", func(_ *gtk.TextView, ev *gdk.Event) bool {
		keyEv := gdk.EventKeyNewFromEvent(ev)
		keyval := keyEv.KeyVal()
		state := keyEv.State()

		var data []byte
		switch keyval {
		case gdk.KEY_Return, gdk.KEY_KP_Enter:
			data = []byte{'\r'}
		case gdk.KEY_BackSpace:
			data = []byte{0x7f}
		case gdk.KEY_Tab:
			data = []byte{'\t'}
		case gdk.KEY_Escape:
			data = []byte{0x1b}
		case gdk.KEY_Up:
			data = []byte{0x1b, '[', 'A'}
		case gdk.KEY_Down:
			data = []byte{0x1b, '[', 'B'}
		case gdk.KEY_Right:
			data = []byte{0x1b, '[', 'C'}
		case gdk.KEY_Left:
			data = []byte{0x1b, '[', 'D'}
		case gdk.KEY_Home:
			data = []byte{0x1b, '[', 'H'}
		case gdk.KEY_End:
			data = []byte{0x1b, '[', 'F'}
		case gdk.KEY_Delete:
			data = []byte{0x1b, '[', '3', '~'}
		default:
			if state&gdk.CONTROL_MASK != 0 && keyval >= 'a' && keyval <= 'z' {
				data = []byte{byte(keyval - 'a' + 1)}
			} else if keyval < 0x80 {
				data = []byte{byte(keyval)}
			}
		}

		if len(data) > 0 {
			select {
			case tswebrtc.GuestInputCh <- data:
			default:
			}
			return true
		}
		return false
	})

	return root
}

// ── Shared UI builders ────────────────────────────────────────────────────────

func buildCodePanel(win *MainWindow, code, role string) *gtk.Box {
	panel, _ := gtk.BoxNew(gtk.ORIENTATION_HORIZONTAL, 0)
	panel.SetMarginTop(32)
	panel.SetMarginBottom(32)
	panel.SetMarginStart(48)
	panel.SetMarginEnd(48)

	left, _ := gtk.BoxNew(gtk.ORIENTATION_VERTICAL, 10)
	left.SetVAlign(gtk.ALIGN_CENTER)
	left.SetHExpand(true)

	roleLabel, _ := gtk.LabelNew(role + " SESSION")
	addClass(roleLabel, "session-code-label")
	roleLabel.SetXAlign(0)

	displayCode := code
	if len(code) == 6 {
		displayCode = code[:3] + "-" + code[3:]
	}

	codeValue, _ := gtk.LabelNew(displayCode)
	addClass(codeValue, "session-code-value")
	codeValue.SetXAlign(0)

	shareHint, _ := gtk.LabelNew("Share this code with your guest")
	addClass(shareHint, "statusbar-label")
	shareHint.SetXAlign(0)

	left.PackStart(roleLabel, false, false, 0)
	left.PackStart(codeValue, false, false, 0)
	left.PackStart(shareHint, false, false, 0)

	right, _ := gtk.BoxNew(gtk.ORIENTATION_VERTICAL, 0)
	right.SetVAlign(gtk.ALIGN_CENTER)

	copyBtn, _ := gtk.ButtonNewWithLabel("Copy Code")
	addClass(copyBtn, "copy-btn")
	copyBtn.Connect("clicked", func() {
		cb, err := gtk.ClipboardGet(gdk.GdkAtomIntern("CLIPBOARD", false))
		if err == nil {
			cb.SetText(code)
		}
		copyBtn.SetLabel("✓ Copied!")
		glib.TimeoutAdd(1500, func() bool {
			copyBtn.SetLabel("Copy Code")
			return false
		})
	})
	right.PackStart(copyBtn, false, false, 0)

	panel.PackStart(left, true, true, 0)
	panel.PackEnd(right, false, false, 0)
	return panel
}

func buildGuestStatusPanel(code string) *gtk.Box {
	panel, _ := gtk.BoxNew(gtk.ORIENTATION_HORIZONTAL, 0)
	panel.SetMarginTop(24)
	panel.SetMarginBottom(24)
	panel.SetMarginStart(48)
	panel.SetMarginEnd(48)

	left, _ := gtk.BoxNew(gtk.ORIENTATION_VERTICAL, 8)
	left.SetVAlign(gtk.ALIGN_CENTER)

	roleLabel, _ := gtk.LabelNew("GUEST SESSION")
	addClass(roleLabel, "session-code-label")
	roleLabel.SetXAlign(0)

	displayCode := code
	if len(code) == 6 {
		displayCode = code[:3] + "-" + code[3:]
	}
	codeValue, _ := gtk.LabelNew(displayCode)
	addClass(codeValue, "session-code-value")
	codeValue.SetXAlign(0)

	left.PackStart(roleLabel, false, false, 0)
	left.PackStart(codeValue, false, false, 0)

	right, _ := gtk.BoxNew(gtk.ORIENTATION_VERTICAL, 0)
	right.SetVAlign(gtk.ALIGN_CENTER)
	spinner, _ := gtk.SpinnerNew()
	spinner.Start()
	right.PackStart(spinner, false, false, 0)

	panel.PackStart(left, true, true, 0)
	panel.PackEnd(right, false, false, 0)
	return panel
}

func buildStatusBar(msg, state string) (*gtk.Box, *gtk.Label, *gtk.Box) {
	bar, _ := gtk.BoxNew(gtk.ORIENTATION_HORIZONTAL, 8)
	addClass(bar, "statusbar")

	dot, _ := gtk.BoxNew(gtk.ORIENTATION_HORIZONTAL, 0)
	dot.SetSizeRequest(8, 8)
	dot.SetVAlign(gtk.ALIGN_CENTER)
	if state == "connected" {
		addClass(dot, "status-dot-connected")
	} else {
		addClass(dot, "status-dot-waiting")
	}

	label, _ := gtk.LabelNew(msg)
	addClass(label, "statusbar-label")

	bar.PackStart(dot, false, false, 0)
	bar.PackStart(label, false, false, 0)

	enc, _ := gtk.LabelNew("🔒 WebRTC E2E Encrypted")
	addClass(enc, "statusbar-label")
	enc.SetHAlign(gtk.ALIGN_END)
	bar.PackEnd(enc, false, false, 0)

	return bar, label, dot
}

// setDotState updates the status dot colour class.
func setDotState(dot *gtk.Box, state string) {
	setClasses(dot, []string{
		"status-dot-waiting",
		"status-dot-connected",
		"status-dot-error",
	}, "status-dot-"+state)
}
