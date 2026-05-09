//go:build windows

package main

import (
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"

	"golang.org/x/sys/windows"
	"github.com/UserExistsError/conpty"
)

// ptyStart spawns a shell under Windows ConPTY and streams output to the session.
func ptyStart(sess *session) error {
	shell := os.Getenv("COMSPEC")
	if shell == "" {
		shell = "cmd.exe"
	}
	// Prefer PowerShell if available
	if _, err := exec.LookPath("pwsh.exe"); err == nil {
		shell = "pwsh.exe"
	} else if _, err := exec.LookPath("powershell.exe"); err == nil {
		shell = "powershell.exe"
	}

	cpty, err := conpty.Start(shell, conpty.ConPtyDimensions(80, 24))
	if err != nil {
		return fmt.Errorf("ConPTY start: %w", err)
	}
	sess.winPTY = cpty

	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := cpty.Read(buf)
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

	// Watch for process exit
	go func() {
		cpty.Wait(windows.INFINITE)
		close(sess.winDoneCh)
	}()

	return nil
}

func ptyResize(sess *session, cols, rows uint16) {
	if sess.winPTY != nil {
		sess.winPTY.Resize(uint16(cols), uint16(rows))
	}
}

func ptyWrite(sess *session, data []byte) {
	if sess.winPTY != nil {
		sess.winPTY.Write(data)
	}
}

func ptyDone(sess *session) <-chan struct{} {
	return sess.winDoneCh
}

func ptyClose(sess *session) {
	if sess.winPTY != nil {
		sess.winPTY.Close()
	}
}
