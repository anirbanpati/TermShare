package gui

import (
	"github.com/gotk3/gotk3/gtk"
)

// newTerminalWidget creates a GTK ScrolledWindow containing a dark TextView
// styled as a terminal emulator with ANSI colour support.
func newTerminalWidget() (*gtk.TextView, gtk.IWidget) {
	scroll, _ := gtk.ScrolledWindowNew(nil, nil)
	scroll.SetPolicy(gtk.POLICY_AUTOMATIC, gtk.POLICY_AUTOMATIC)
	addClass(scroll, "term-scrolled")

	tv, _ := gtk.TextViewNew()
	tv.SetEditable(false)
	tv.SetCursorVisible(true)
	tv.SetWrapMode(gtk.WRAP_CHAR)
	addClass(tv, "term-textview")

	// Terminal colors are applied via CSS (.term-textview in css.go)

	buf, _ := tv.GetBuffer()
	defineANSITags(buf)

	scroll.Add(tv)
	return tv, scroll
}

// appendToTerminal parses raw bytes (including ANSI codes) and appends
// coloured text to the terminal TextView's TextBuffer.
func appendToTerminal(tv *gtk.TextView, data []byte) {
	buf, _ := tv.GetBuffer()
	end := buf.GetEndIter()
	parseANSI(buf, end, data)

	// Auto-scroll to bottom via the parent ScrolledWindow
	if p, err := tv.GetParent(); err == nil && p != nil {
		if sw, ok := p.(*gtk.ScrolledWindow); ok {
			adj := sw.GetVAdjustment()
			if adj != nil {
				adj.SetValue(adj.GetUpper() - adj.GetPageSize())
			}
		}
	}
}

// ── ANSI state ────────────────────────────────────────────────────────────────

type ansiState struct {
	fgTag string
	bgTag string
	bold  bool
}

var currentANSI ansiState

// parseANSI is a minimal VT100/ANSI escape sequence parser.
func parseANSI(buf *gtk.TextBuffer, iter *gtk.TextIter, data []byte) {
	i := 0
	for i < len(data) {
		if data[i] == 0x1B && i+1 < len(data) && data[i+1] == '[' {
			// CSI sequence: ESC [ ... cmd
			j := i + 2
			for j < len(data) && (data[j] < 0x40 || data[j] > 0x7E) {
				j++
			}
			if j < len(data) {
				handleCSI(string(data[i+2:j]), data[j])
				i = j + 1
			} else {
				i = j
			}
		} else if data[i] == '\r' {
			i++
		} else {
			j := i + 1
			for j < len(data) && data[j] != 0x1B {
				j++
			}
			insertWithTags(buf, iter, string(data[i:j]))
			i = j
		}
	}
}

func handleCSI(params string, cmd byte) {
	if cmd != 'm' {
		return
	}
	if params == "" || params == "0" {
		currentANSI = ansiState{}
		return
	}
	codes := splitParams(params)
	for _, c := range codes {
		switch c {
		case 0:
			currentANSI = ansiState{}
		case 1:
			currentANSI.bold = true
		case 22:
			currentANSI.bold = false
		case 30:
			currentANSI.fgTag = "fg-black"
		case 31:
			currentANSI.fgTag = "fg-red"
		case 32:
			currentANSI.fgTag = "fg-green"
		case 33:
			currentANSI.fgTag = "fg-yellow"
		case 34:
			currentANSI.fgTag = "fg-blue"
		case 35:
			currentANSI.fgTag = "fg-magenta"
		case 36:
			currentANSI.fgTag = "fg-cyan"
		case 37:
			currentANSI.fgTag = "fg-white"
		case 39:
			currentANSI.fgTag = ""
		case 90:
			currentANSI.fgTag = "fg-bright-black"
		case 91:
			currentANSI.fgTag = "fg-bright-red"
		case 92:
			currentANSI.fgTag = "fg-bright-green"
		case 93:
			currentANSI.fgTag = "fg-bright-yellow"
		case 94:
			currentANSI.fgTag = "fg-bright-blue"
		case 95:
			currentANSI.fgTag = "fg-bright-magenta"
		case 96:
			currentANSI.fgTag = "fg-bright-cyan"
		case 97:
			currentANSI.fgTag = "fg-bright-white"
		}
	}
}

func insertWithTags(buf *gtk.TextBuffer, iter *gtk.TextIter, text string) {
	tagNames := []string{}
	if currentANSI.fgTag != "" {
		tagNames = append(tagNames, currentANSI.fgTag)
	}
	if currentANSI.bgTag != "" {
		tagNames = append(tagNames, currentANSI.bgTag)
	}
	if currentANSI.bold {
		tagNames = append(tagNames, "bold")
	}

	if len(tagNames) == 0 {
		buf.Insert(iter, text)
		return
	}

	table, _ := buf.GetTagTable()
	// Apply tags one at a time using InsertWithTag
	// (this version of gotk3 lacks InsertWithTags variadic)
	buf.Insert(iter, text)
	// Get the range we just inserted and apply tags
	for _, name := range tagNames {
		t, _ := table.Lookup(name)
		if t != nil {
			start := buf.GetEndIter()
			buf.ApplyTag(t, offsetIter(buf, start, -len(text)), start)
		}
	}
}

func splitParams(s string) []int {
	out := []int{}
	cur := 0
	for i := 0; i <= len(s); i++ {
		if i == len(s) || s[i] == ';' {
			out = append(out, cur)
			cur = 0
		} else if s[i] >= '0' && s[i] <= '9' {
			cur = cur*10 + int(s[i]-'0')
		}
	}
	return out
}

// defineANSITags pre-creates all ANSI colour TextTags with TokyoNight palette.
func defineANSITags(buf *gtk.TextBuffer) {
	type tagDef struct {
		name string
		fg   string
		bold bool
	}
	defs := []tagDef{
		{name: "fg-black", fg: "#414868"},
		{name: "fg-red", fg: "#f7768e"},
		{name: "fg-green", fg: "#9ece6a"},
		{name: "fg-yellow", fg: "#e0af68"},
		{name: "fg-blue", fg: "#7aa2f7"},
		{name: "fg-magenta", fg: "#bb9af7"},
		{name: "fg-cyan", fg: "#7dcfff"},
		{name: "fg-white", fg: "#c0caf5"},
		{name: "fg-bright-black", fg: "#565f89"},
		{name: "fg-bright-red", fg: "#ff899d"},
		{name: "fg-bright-green", fg: "#b9f27c"},
		{name: "fg-bright-yellow", fg: "#ff9e64"},
		{name: "fg-bright-blue", fg: "#7dcfff"},
		{name: "fg-bright-magenta", fg: "#c9a8ff"},
		{name: "fg-bright-cyan", fg: "#9cdbff"},
		{name: "fg-bright-white", fg: "#ffffff"},
		{name: "bold", bold: true},
	}

	for _, d := range defs {
		tag := buf.CreateTag(d.name, nil)
		if tag != nil {
			if d.fg != "" {
				tag.SetProperty("foreground", d.fg)
			}
			if d.bold {
				tag.SetProperty("weight", 700)
			}
		}
	}
}



// offsetIter returns an iterator offsetIter bytes before end in buf.
func offsetIter(buf *gtk.TextBuffer, end *gtk.TextIter, offset int) *gtk.TextIter {
	pos := end.GetOffset() + offset
	if pos < 0 {
		pos = 0
	}
	return buf.GetIterAtOffset(pos)
}

