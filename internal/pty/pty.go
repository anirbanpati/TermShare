// Package pty provides pseudo-terminal (PTY) creation and I/O interception.
// On the host side, this spawns a new shell process under a PTY so that
// stdout can be captured and stdin can be injected from remote peers.
package pty

import (
	"io"
	"os"
	"os/exec"
	"syscall"
	"unsafe"

	"github.com/creack/pty"
)

// Session represents an active PTY session.
type Session struct {
	PTY    *os.File
	Cmd    *exec.Cmd
	doneCh chan struct{}
}

// Start spawns the user's preferred shell (or /bin/bash) under a PTY.
// It returns a Session whose PTY field is the master side of the pseudoterminal.
func Start() (*Session, error) {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/bash"
	}

	cmd := exec.Command(shell)
	cmd.Env = append(os.Environ(), "TERM=xterm-256color")

	ptmx, err := pty.Start(cmd)
	if err != nil {
		return nil, err
	}

	// Set initial terminal size to match caller's terminal
	if err := ResizeTo(ptmx, 80, 24); err != nil {
		// non-fatal
		_ = err
	}

	s := &Session{
		PTY:    ptmx,
		Cmd:    cmd,
		doneCh: make(chan struct{}),
	}

	go func() {
		cmd.Wait()
		close(s.doneCh)
	}()

	return s, nil
}

// Done returns a channel that is closed when the shell process exits.
func (s *Session) Done() <-chan struct{} {
	return s.doneCh
}

// Write injects bytes into the PTY stdin (keyboard input from a peer).
func (s *Session) Write(p []byte) (n int, err error) {
	return s.PTY.Write(p)
}

// Read reads bytes from the PTY stdout (terminal output to send to peers).
func (s *Session) Read(p []byte) (n int, err error) {
	return s.PTY.Read(p)
}

// Close terminates the PTY session and the shell process.
func (s *Session) Close() error {
	s.Cmd.Process.Signal(syscall.SIGHUP)
	return s.PTY.Close()
}

// ResizeTo resizes the PTY to the given columns and rows.
func ResizeTo(ptmx *os.File, cols, rows uint16) error {
	ws := &struct {
		Row    uint16
		Col    uint16
		Xpixel uint16
		Ypixel uint16
	}{Row: rows, Col: cols}
	_, _, errno := syscall.Syscall(
		syscall.SYS_IOCTL,
		ptmx.Fd(),
		syscall.TIOCSWINSZ,
		uintptr(unsafe.Pointer(ws)),
	)
	if errno != 0 {
		return errno
	}
	return nil
}

// ReadCurrentSize returns the current terminal dimensions of the calling process.
func ReadCurrentSize() (cols, rows uint16, err error) {
	type winsize struct {
		Row, Col, Xpixel, Ypixel uint16
	}
	var ws winsize
	_, _, errno := syscall.Syscall(
		syscall.SYS_IOCTL,
		uintptr(os.Stdin.Fd()),
		syscall.TIOCGWINSZ,
		uintptr(unsafe.Pointer(&ws)),
	)
	if errno != 0 {
		return 80, 24, errno
	}
	return ws.Col, ws.Row, nil
}

// Pipe copies PTY output to the provided writer, returning when the PTY closes.
func (s *Session) Pipe(dst io.Writer) error {
	buf := make([]byte, 4096)
	for {
		n, err := s.PTY.Read(buf)
		if n > 0 {
			if _, werr := dst.Write(buf[:n]); werr != nil {
				return werr
			}
		}
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
	}
}
