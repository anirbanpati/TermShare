package main

import (
	"fmt"
	"os"

	"github.com/gotk3/gotk3/glib"
	"github.com/gotk3/gotk3/gtk"
	"github.com/termshare/termshare/internal/gui"
	"github.com/termshare/termshare/internal/sigserver"
)

const signalingAddr = "127.0.0.1:8765"

func main() {
	// Auto-start the embedded signaling server before the GTK app runs.
	// This makes the GUI fully self-contained — no separate process needed.
	if err := sigserver.StartEmbedded(signalingAddr); err != nil {
		// Port already in use (another signaling server running) — that's fine.
		fmt.Fprintf(os.Stderr, "[gui] signaling server note: %v (using existing)\n", err)
	}

	app, err := gtk.ApplicationNew("io.termshare.App", glib.APPLICATION_FLAGS_NONE)
	if err != nil {
		panic(err)
	}
	app.Connect("activate", func() {
		win := gui.NewMainWindow(app)
		win.ShowAll()
	})
	os.Exit(app.Run(os.Args))
}
