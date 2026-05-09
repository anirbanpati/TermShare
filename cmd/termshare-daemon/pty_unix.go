//go:build !windows

package main

import (
	"encoding/base64"
	"fmt"

	ipty "github.com/termshare/termshare/internal/pty"
)

// ptyStart spawns a shell under a Unix PTY and streams output to the session.
func ptyStart(sess *session) error {
	ptySession, err := ipty.Start()
	if err != nil {
		return fmt.Errorf("PTY start: %w", err)
	}
	sess.ptySession = ptySession

	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := ptySession.Read(buf)
			if n > 0 {
				chunk := make([]byte, n)
				copy(chunk, buf[:n])
				if sess.termDC != nil {
					sess.termDC.Send(chunk)
				}
				sess.send(Msg{Type: "output", Data: base64.StdEncoding.EncodeToString(chunk)})
			}
			if err != nil {
				return
			}
		}
	}()

	return nil
}

// ptyResize resizes the Unix PTY.
func ptyResize(sess *session, cols, rows uint16) {
	if sess.ptySession != nil {
		ipty.ResizeTo(sess.ptySession.PTY, cols, rows)
	}
}

// ptyWrite writes input bytes to the Unix PTY.
func ptyWrite(sess *session, data []byte) {
	if sess.ptySession != nil {
		sess.ptySession.Write(data)
	}
}

// ptyDone returns the channel closed when the shell exits (Unix).
func ptyDone(sess *session) <-chan struct{} {
	if sess.ptySession != nil {
		return sess.ptySession.Done()
	}
	ch := make(chan struct{})
	close(ch)
	return ch
}

// ptyClose terminates the Unix PTY session.
func ptyClose(sess *session) {
	if sess.ptySession != nil {
		sess.ptySession.Close()
	}
}
