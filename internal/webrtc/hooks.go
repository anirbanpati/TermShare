package webrtc

import "sync"

// GUI callback hooks — nil when running in CLI mode.
// These are set by the gui package before calling RunHostGUI / RunGuestGUI.

var (
	guiMu sync.RWMutex

	hostOutputWriter   func([]byte)
	hostStatusCallback func(string)
	hostInputReader    func() []byte

	guestOutputWriter   func([]byte)
	guestStatusCallback func(string)
)

// SetHostOutputWriter sets the callback that receives raw PTY output bytes.
func SetHostOutputWriter(fn func([]byte)) {
	guiMu.Lock()
	hostOutputWriter = fn
	guiMu.Unlock()
}

// SetHostStatusCallback sets the callback for host connection status updates.
func SetHostStatusCallback(fn func(string)) {
	guiMu.Lock()
	hostStatusCallback = fn
	guiMu.Unlock()
}

// SetHostInputReader sets the callback for reading keyboard input for the host (unused in GUI, host has its own PTY).
func SetHostInputReader(fn func() []byte) {
	guiMu.Lock()
	hostInputReader = fn
	guiMu.Unlock()
}

// SetGuestOutputWriter sets the callback that receives remote PTY bytes for the guest.
func SetGuestOutputWriter(fn func([]byte)) {
	guiMu.Lock()
	guestOutputWriter = fn
	guiMu.Unlock()
}

// SetGuestStatusCallback sets the callback for guest connection status updates.
func SetGuestStatusCallback(fn func(string)) {
	guiMu.Lock()
	guestStatusCallback = fn
	guiMu.Unlock()
}

func emitHostOutput(p []byte) {
	guiMu.RLock()
	fn := hostOutputWriter
	guiMu.RUnlock()
	if fn != nil {
		fn(p)
	}
}

func emitHostStatus(s string) {
	guiMu.RLock()
	fn := hostStatusCallback
	guiMu.RUnlock()
	if fn != nil {
		fn(s)
	}
}

func emitGuestOutput(p []byte) {
	guiMu.RLock()
	fn := guestOutputWriter
	guiMu.RUnlock()
	if fn != nil {
		fn(p)
	}
}

func emitGuestStatus(s string) {
	guiMu.RLock()
	fn := guestStatusCallback
	guiMu.RUnlock()
	if fn != nil {
		fn(s)
	}
}
