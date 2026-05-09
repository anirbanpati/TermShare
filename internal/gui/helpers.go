package gui

import (
	"github.com/gotk3/gotk3/gtk"
)

// mustSC returns the StyleContext for a widget.
// Unused but kept for future use.
func mustSC(w *gtk.Widget) *gtk.StyleContext {
	sc, _ := w.GetStyleContext()
	return sc
}

// addClass adds a CSS class to any IWidget, ignoring errors gracefully.
func addClass(w gtk.IWidget, class string) {
	sc, err := w.ToWidget().GetStyleContext()
	if err == nil && sc != nil {
		sc.AddClass(class)
	}
}

// removeClass removes a CSS class from any IWidget.
func removeClass(w gtk.IWidget, class string) {
	sc, err := w.ToWidget().GetStyleContext()
	if err == nil && sc != nil {
		sc.RemoveClass(class)
	}
}

// setClasses removes a list of classes and adds a new one atomically.
func setClasses(w gtk.IWidget, remove []string, add string) {
	sc, err := w.ToWidget().GetStyleContext()
	if err != nil || sc == nil {
		return
	}
	for _, r := range remove {
		sc.RemoveClass(r)
	}
	if add != "" {
		sc.AddClass(add)
	}
}
