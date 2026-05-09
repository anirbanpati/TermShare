// gui_host.go — GUI-aware host session runner.
// Mirrors RunHost but sends PTY output and status to registered GUI callbacks
// instead of writing to os.Stdout.
package webrtc

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/pion/ice/v2"
	"github.com/pion/webrtc/v3"
	isig "github.com/termshare/termshare/internal/signaling"
	ipty "github.com/termshare/termshare/internal/pty"
	"github.com/termshare/termshare/internal/session"
	"github.com/termshare/termshare/internal/transfer"
	"github.com/termshare/termshare/internal/tunnel"
)

// RunHostGUI starts a host session and sends the session code to codeCh.
// PTY output is routed to the registered hostOutputWriter callback.
func RunHostGUI(opts HostOptions, codeCh chan<- string) error {
	sig, err := isig.New(opts.ServerURL)
	if err != nil {
		return fmt.Errorf("signaling: %w", err)
	}
	defer sig.Close()

	code, err := sig.RegisterHost("")
	if err != nil {
		return fmt.Errorf("register host: %w", err)
	}

	// Send code to GUI immediately
	codeCh <- code
	emitHostStatus("Waiting for guest to connect…")

	config := webrtc.Configuration{
		ICEServers: []webrtc.ICEServer{
			{URLs: []string{"stun:stun.l.google.com:19302"}},
			{URLs: []string{"stun:stun1.l.google.com:19302"}},
		},
		ICETransportPolicy: webrtc.ICETransportPolicyAll,
	}

	settingEngine := webrtc.SettingEngine{}
	settingEngine.SetICEMulticastDNSMode(ice.MulticastDNSModeQueryAndGather)
	api := webrtc.NewAPI(webrtc.WithSettingEngine(settingEngine))

	pc, err := api.NewPeerConnection(config)
	if err != nil {
		return fmt.Errorf("create peer connection: %w", err)
	}
	defer pc.Close()

	termDC, err := pc.CreateDataChannel("terminal", nil)
	if err != nil {
		return fmt.Errorf("create terminal data channel: %w", err)
	}

	// File transfer channel (always open for multiplexing)
	if fileDC, err := pc.CreateDataChannel(transfer.DataChannelLabel, nil); err == nil {
		_ = transfer.NewManager(fileDC)
	}

	// Optional port tunnel
	if opts.TunnelPort > 0 {
		if tunnelDC, err := pc.CreateDataChannel(tunnel.DataChannelLabel, nil); err == nil {
			ht := tunnel.NewHostTunnel(tunnelDC, opts.TunnelPort)
			tunnelDC.OnMessage(func(msg webrtc.DataChannelMessage) { ht.OnMessage(msg.Data) })
		}
	}

	// Spawn PTY
	ptySession, err := ipty.Start()
	if err != nil {
		return fmt.Errorf("spawn PTY: %w", err)
	}
	defer ptySession.Close()

	// Optional session recorder
	var rec *session.Recorder
	if opts.Record {
		cols, rows, _ := ipty.ReadCurrentSize()
		if r, err := session.New(opts.RecordPath, int(cols), int(rows)); err == nil {
			rec = r
			defer rec.Close()
		}
	}

	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			return
		}
		if b, err := json.Marshal(c.ToJSON()); err == nil {
			sig.SendICE(code, string(b))
		}
	})

	pc.OnConnectionStateChange(func(s webrtc.PeerConnectionState) {
		emitHostStatus(fmt.Sprintf("Connection: %s", s))
		if s == webrtc.PeerConnectionStateFailed {
			emitHostStatus("error: connection failed")
			os.Exit(1)
		}
	})

	termDC.OnOpen(func() {
		emitHostStatus("Guest connected! Streaming terminal…")

		go func() {
			buf := make([]byte, 4096)
			for {
				n, err := ptySession.Read(buf)
				if n > 0 {
					chunk := make([]byte, n)
					copy(chunk, buf[:n])
					emitHostOutput(chunk)
					termDC.Send(chunk)
					if rec != nil {
						rec.WriteOutput(chunk)
					}
				}
				if err != nil {
					if err != io.EOF {
						emitHostStatus(fmt.Sprintf("error: PTY read: %v", err))
					}
					return
				}
			}
		}()
	})

	termDC.OnMessage(func(msg webrtc.DataChannelMessage) {
		if opts.ReadOnly {
			return
		}
		// Handle resize messages
		if strings.HasPrefix(string(msg.Data), "RESIZE:") {
			var rs struct{ Cols, Rows uint16 }
			if err := json.Unmarshal(msg.Data[7:], &rs); err == nil {
				ipty.ResizeTo(ptySession.PTY, rs.Cols, rs.Rows)
			}
			return
		}
		ptySession.Write(msg.Data)
	})

	sigCh := sig.Recv()

	// Wait for offer — auto-accept in GUI mode (approval dialog handled in GUI)
	var pendingOffer *webrtc.SessionDescription
	for msg := range sigCh {
		if msg.Type == "offer" {
			emitHostStatus("Guest connection request received — accepting…")
			offer := webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: msg.SDP}
			pendingOffer = &offer
			break
		}
	}

	if pendingOffer == nil {
		return fmt.Errorf("no offer received")
	}

	if err := pc.SetRemoteDescription(*pendingOffer); err != nil {
		return fmt.Errorf("set remote description: %w", err)
	}

	answer, err := pc.CreateAnswer(nil)
	if err != nil {
		return fmt.Errorf("create answer: %w", err)
	}

	gatherComplete := webrtc.GatheringCompletePromise(pc)
	if err := pc.SetLocalDescription(answer); err != nil {
		return fmt.Errorf("set local description: %w", err)
	}
	<-gatherComplete

	sig.SendAnswer(code, pc.LocalDescription().SDP)

	go func() {
		for msg := range sigCh {
			if msg.Type == "ice" && msg.Candidate != "" {
				var cand webrtc.ICECandidateInit
				if json.Unmarshal([]byte(msg.Candidate), &cand) == nil {
					pc.AddICECandidate(cand)
				}
			}
		}
	}()

	select {
	case <-ptySession.Done():
		emitHostStatus("Shell exited.")
	case <-time.After(24 * time.Hour):
	}

	return nil
}
