package gui

import (
	"os"

	"github.com/gotk3/gotk3/gtk"
)

var cachedHostname string

func initHostname() {
	if cachedHostname == "" {
		h, _ := os.Hostname()
		if h == "" {
			h = "localhost"
		}
		cachedHostname = h
	}
}

// newHomePage builds the landing screen with Host / Join actions.
func newHomePage(win *MainWindow) gtk.IWidget {
	initHostname()

	root, _ := gtk.BoxNew(gtk.ORIENTATION_VERTICAL, 0)
	addClass(root, "home-root")

	centre, _ := gtk.BoxNew(gtk.ORIENTATION_HORIZONTAL, 0)
	centre.SetVExpand(true)
	root.PackStart(centre, true, true, 0)

	inner, _ := gtk.BoxNew(gtk.ORIENTATION_VERTICAL, 48)
	inner.SetHAlign(gtk.ALIGN_CENTER)
	inner.SetVAlign(gtk.ALIGN_CENTER)
	inner.SetMarginTop(60)
	inner.SetMarginBottom(60)
	inner.SetMarginStart(60)
	inner.SetMarginEnd(60)
	centre.PackStart(inner, true, true, 0)

	// ── Hero text ────────────────────────────────────────────────────────
	heroBox, _ := gtk.BoxNew(gtk.ORIENTATION_VERTICAL, 12)
	heroBox.SetHAlign(gtk.ALIGN_CENTER)

	heroTitle, _ := gtk.LabelNew("Share your terminal,\ninstantly.")
	heroTitle.SetJustify(gtk.JUSTIFY_CENTER)
	addClass(heroTitle, "home-hero-title")

	heroSub, _ := gtk.LabelNew("Secure, encrypted, peer-to-peer. No port forwarding.\nJust a 6-digit code.")
	heroSub.SetJustify(gtk.JUSTIFY_CENTER)
	addClass(heroSub, "home-hero-sub")

	heroBox.PackStart(heroTitle, false, false, 0)
	heroBox.PackStart(heroSub, false, false, 0)
	inner.PackStart(heroBox, false, false, 0)

	// ── Terminal preview ─────────────────────────────────────────────────
	preview := buildTerminalPreview()
	inner.PackStart(preview, false, false, 0)

	// ── Buttons ──────────────────────────────────────────────────────────
	btnRow, _ := gtk.BoxNew(gtk.ORIENTATION_HORIZONTAL, 16)
	btnRow.SetHAlign(gtk.ALIGN_CENTER)

	hostBtn, _ := gtk.ButtonNewWithLabel("  Host Session")
	addClass(hostBtn, "btn-primary")
	hostBtn.SetSizeRequest(190, 46)
	hostBtn.Connect("clicked", func() {
		go startHostSession(win)
	})

	joinBtn, _ := gtk.ButtonNewWithLabel("  Join Session")
	addClass(joinBtn, "btn-secondary")
	joinBtn.SetSizeRequest(190, 46)
	joinBtn.Connect("clicked", func() {
		showJoinDialog(win)
	})

	btnRow.PackStart(hostBtn, false, false, 0)
	btnRow.PackStart(joinBtn, false, false, 0)
	inner.PackStart(btnRow, false, false, 0)

	// ── Footer ───────────────────────────────────────────────────────────
	footer, _ := gtk.LabelNew("WebRTC P2P · End-to-End Encrypted · No port forwarding")
	addClass(footer, "statusbar-label")
	footer.SetMarginBottom(24)
	root.PackEnd(footer, false, false, 8)

	return root
}

func buildTerminalPreview() *gtk.Box {
	card, _ := gtk.BoxNew(gtk.ORIENTATION_VERTICAL, 0)
	addClass(card, "terminal-preview")
	card.SetSizeRequest(560, -1)

	// Traffic-light dots
	dotBar, _ := gtk.BoxNew(gtk.ORIENTATION_HORIZONTAL, 6)
	dotBar.SetMarginBottom(12)
	for _, cls := range []string{"dot-red", "dot-yellow", "dot-green"} {
		dot, _ := gtk.BoxNew(gtk.ORIENTATION_HORIZONTAL, 0)
		dot.SetSizeRequest(12, 12)
		addClass(dot, cls)
		dotBar.PackStart(dot, false, false, 0)
	}
	card.PackStart(dotBar, false, false, 0)

	type line struct{ text, class string }
	lines := []line{
		{"$ termshare host", "prompt"},
		{"", "dim"},
		{"  ● TermShare agent running", "dim"},
		{"  Machine:  " + cachedHostname, "dim"},
		{"  Code:     __CODE__", "code"},
		{"  Waiting for connections...", "dim"},
		{"", "dim"},
		{"  ✓ Guest connected (WebRTC P2P)", "ok"},
		{"  Session active — terminal shared", "ok"},
	}

	for _, l := range lines {
		lbl, _ := gtk.LabelNew("")
		addClass(lbl, "terminal-preview-text")
		lbl.SetXAlign(0)
		lbl.SetMarkup(formatPreviewLine(l.text, l.class))
		card.PackStart(lbl, false, false, 1)
	}

	return card
}

func formatPreviewLine(text, class string) string {
	switch class {
	case "prompt":
		return `<span foreground="#68d391" font_family="monospace">` + escapeMarkup(text) + `</span>`
	case "code":
		return `<span foreground="#718096" font_family="monospace">  Code:     </span>` +
			`<span foreground="#f6e05e" font_weight="bold" font_family="monospace">4 8 3 - 2 9 1</span>`
	case "ok":
		return `<span foreground="#68d391" font_family="monospace">` + escapeMarkup(text) + `</span>`
	default:
		return `<span foreground="#4a5568" font_family="monospace">` + escapeMarkup(text) + `</span>`
	}
}

func escapeMarkup(s string) string {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '&':
			out = append(out, '&', 'a', 'm', 'p', ';')
		case '<':
			out = append(out, '&', 'l', 't', ';')
		case '>':
			out = append(out, '&', 'g', 't', ';')
		default:
			out = append(out, s[i])
		}
	}
	return string(out)
}

// showJoinDialog shows a modal dialog for entering the 6-digit code.
func showJoinDialog(win *MainWindow) {
	d, _ := gtk.DialogNew()
	d.SetTitle("Join a Session")
	d.SetTransientFor(win.ApplicationWindow)
	d.SetModal(true)
	d.SetDefaultSize(380, -1)
	d.SetResizable(false)

	content, _ := d.GetContentArea()
	content.SetSpacing(0)

	box, _ := gtk.BoxNew(gtk.ORIENTATION_VERTICAL, 20)
	box.SetMarginTop(32)
	box.SetMarginBottom(32)
	box.SetMarginStart(40)
	box.SetMarginEnd(40)
	content.Add(box)

	label, _ := gtk.LabelNew("ENTER SESSION CODE")
	addClass(label, "section-label")
	label.SetXAlign(0)
	box.PackStart(label, false, false, 0)

	entry, _ := gtk.EntryNew()
	entry.SetPlaceholderText("000000")
	entry.SetMaxLength(6)
	entry.SetAlignment(0.5)
	addClass(entry, "code-entry")
	box.PackStart(entry, false, false, 0)

	errLabel, _ := gtk.LabelNew("")
	addClass(errLabel, "statusbar-label")
	addClass(errLabel, "warn")
	errLabel.SetNoShowAll(true)
	box.PackStart(errLabel, false, false, 0)

	connectBtn, _ := gtk.ButtonNewWithLabel("Connect →")
	addClass(connectBtn, "btn-primary")
	box.PackStart(connectBtn, false, false, 0)

	d.ShowAll()

	doConnect := func() {
		code, _ := entry.GetText()
		if len(code) != 6 {
			errLabel.SetText("⚠  Code must be exactly 6 digits")
			errLabel.Show()
			return
		}
		d.Destroy()
		win.ShowGuestSession(code)
		go startGuestSession(win, code)
	}

	connectBtn.Connect("clicked", func() { doConnect() })
	entry.Connect("activate", func() { doConnect() })
}
