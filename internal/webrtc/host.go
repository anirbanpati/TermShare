// Package webrtc implements the WebRTC host peer for TermShare.
// The host spawns a PTY, creates a WebRTC PeerConnection, and streams
// PTY output to the guest over an encrypted data channel.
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

// HostOptions configures a host session.
type HostOptions struct {
	ServerURL   string
	ReadOnly    bool
	Record      bool
	RecordPath  string
	TunnelPort  int // local port to expose; 0 = disabled
}

// RunHost starts a TermShare host session. It:
//  1. Connects to the signaling server and obtains a 6-digit code.
//  2. Waits for a guest to connect, prompting the host for approval.
//  3. Streams PTY I/O through the WebRTC data channel.
func RunHost(opts HostOptions) error {
	// Connect to signaling server
	sig, err := isig.New(opts.ServerURL)
	if err != nil {
		return fmt.Errorf("signaling: %w", err)
	}
	defer sig.Close()

	code, err := sig.RegisterHost("")
	if err != nil {
		return fmt.Errorf("register host: %w", err)
	}

	fmt.Printf("\n╔══════════════════════════════════════╗\n")
	fmt.Printf("║   TermShare  •  Session Code: %s  ║\n", code)
	if opts.ReadOnly {
		fmt.Printf("║   Mode: VIEW-ONLY                    ║\n")
	}
	if opts.Record {
		fmt.Printf("║   Recording: %s\n", opts.RecordPath)
	}
	fmt.Printf("╚══════════════════════════════════════╝\n\n")
	fmt.Println("Waiting for guest to connect… (Ctrl+C to exit)")

	// WebRTC configuration - connection waterfall per spec:
	// 1. mDNS (local LAN) 2. STUN (direct P2P) 3. TURN (relay fallback)
	config := webrtc.Configuration{
		ICEServers: []webrtc.ICEServer{
			{URLs: []string{"stun:stun.l.google.com:19302"}},
			{URLs: []string{"stun:stun1.l.google.com:19302"}},
		},
		ICETransportPolicy: webrtc.ICETransportPolicyAll,
	}

	// Enable mDNS for local network priority
	settingEngine := webrtc.SettingEngine{}
	settingEngine.SetICEMulticastDNSMode(ice.MulticastDNSModeQueryAndGather)
	api := webrtc.NewAPI(webrtc.WithSettingEngine(settingEngine))

	pc, err := api.NewPeerConnection(config)
	if err != nil {
		return fmt.Errorf("create peer connection: %w", err)
	}
	defer pc.Close()

	// Create the primary terminal data channel
	termDC, err := pc.CreateDataChannel("terminal", nil)
	if err != nil {
		return fmt.Errorf("create terminal data channel: %w", err)
	}

	// Optionally create file transfer data channel
	var fileMgr *transfer.Manager
	if true { // always create for multiplexing
		fileDC, err := pc.CreateDataChannel(transfer.DataChannelLabel, nil)
		if err == nil {
			fileMgr = transfer.NewManager(fileDC)
			_ = fileMgr
		}
	}

	// Optionally expose a port tunnel
	if opts.TunnelPort > 0 {
		tunnelDC, err := pc.CreateDataChannel(tunnel.DataChannelLabel, nil)
		if err == nil {
			ht := tunnel.NewHostTunnel(tunnelDC, opts.TunnelPort)
			tunnelDC.OnMessage(func(msg webrtc.DataChannelMessage) {
				ht.OnMessage(msg.Data)
			})
			fmt.Printf("Port tunnel: localhost:%d exposed to guest\n", opts.TunnelPort)
		}
	}

	// Spawn PTY
	ptySession, err := ipty.Start()
	if err != nil {
		return fmt.Errorf("spawn PTY: %w", err)
	}
	defer ptySession.Close()

	// Session recorder
	var rec *session.Recorder
	if opts.Record {
		cols, rows, _ := ipty.ReadCurrentSize()
		rec, err = session.New(opts.RecordPath, int(cols), int(rows))
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warning: could not open recording file: %v\n", err)
		} else {
			defer rec.Close()
		}
	}

	// Handle ICE candidates
	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			return
		}
		candJSON, err := json.Marshal(c.ToJSON())
		if err != nil {
			return
		}
		sig.SendICE(code, string(candJSON))
	})

	pc.OnConnectionStateChange(func(s webrtc.PeerConnectionState) {
		fmt.Printf("\r[termshare] Connection state: %s\n", s)
		if s == webrtc.PeerConnectionStateFailed {
			fmt.Println("[termshare] Connection failed. Exiting.")
			os.Exit(1)
		}
	})

	// Terminal data channel handlers
	termDC.OnOpen(func() {
		fmt.Println("[termshare] Guest connected! Streaming terminal…")

		// Stream PTY → WebRTC
		go func() {
			buf := make([]byte, 4096)
			for {
				n, err := ptySession.Read(buf)
				if n > 0 {
					chunk := buf[:n]
					termDC.Send(chunk)
					if rec != nil {
						rec.WriteOutput(chunk)
					}
				}
				if err != nil {
					if err != io.EOF {
						fmt.Fprintf(os.Stderr, "[termshare] PTY read error: %v\n", err)
					}
					return
				}
			}
		}()
	})

	termDC.OnMessage(func(msg webrtc.DataChannelMessage) {
		if opts.ReadOnly {
			return // drop all guest input in read-only mode
		}
		ptySession.Write(msg.Data)
	})

	// Process signaling messages
	sigCh := sig.Recv()

	// Wait for offer from guest
	var pendingOffer *webrtc.SessionDescription
	for msg := range sigCh {
		switch msg.Type {
		case "offer":
			// Prompt host for approval
			fmt.Printf("\n[termshare] Connection request received. Accept? [y/N]: ")
			var answer string
			fmt.Scanln(&answer)
			answer = strings.TrimSpace(strings.ToLower(answer))
			if answer != "y" && answer != "yes" {
				fmt.Println("[termshare] Connection rejected.")
				continue
			}

			offer := webrtc.SessionDescription{
				Type: webrtc.SDPTypeOffer,
				SDP:  msg.SDP,
			}
			pendingOffer = &offer
		}
		if pendingOffer != nil {
			break
		}
	}

	if pendingOffer == nil {
		return fmt.Errorf("no offer received")
	}

	// Set remote description and create answer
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

	// Continue relaying ICE candidates
	go func() {
		for msg := range sigCh {
			if msg.Type == "ice" && msg.Candidate != "" {
				var cand webrtc.ICECandidateInit
				if err := json.Unmarshal([]byte(msg.Candidate), &cand); err == nil {
					pc.AddICECandidate(cand)
				}
			}
		}
	}()

	// Block until PTY exits or connection fails
	select {
	case <-ptySession.Done():
		fmt.Println("\n[termshare] Shell exited.")
	case <-time.After(24 * time.Hour):
	}

	return nil
}
