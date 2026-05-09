// Package webrtc implements the WebRTC guest peer for TermShare.
// The guest connects to a host session via a 6-digit code and renders
// the received terminal stream to its local stdout using raw terminal mode.
package webrtc

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/pion/ice/v2"
	"github.com/pion/webrtc/v3"
	isig "github.com/termshare/termshare/internal/signaling"
	"github.com/termshare/termshare/internal/transfer"
	"github.com/termshare/termshare/internal/tunnel"
	"golang.org/x/term"
)

// GuestOptions configures a guest session.
type GuestOptions struct {
	ServerURL  string
	Code       string
	TunnelPort int // local port to listen on for tunnel; 0 = disabled
}

// RunGuest connects to a TermShare host session identified by opts.Code.
// It renders the terminal stream to stdout and forwards local keyboard input.
func RunGuest(opts GuestOptions) error {
	sig, err := isig.New(opts.ServerURL)
	if err != nil {
		return fmt.Errorf("signaling: %w", err)
	}
	defer sig.Close()

	if err := sig.RegisterGuest(opts.Code); err != nil {
		return fmt.Errorf("register guest: %w", err)
	}

	fmt.Printf("[termshare] Connecting to session %s…\n", opts.Code)

	// WebRTC configuration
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

	connectedCh := make(chan struct{})
	disconnectedCh := make(chan struct{})

	pc.OnConnectionStateChange(func(s webrtc.PeerConnectionState) {
		switch s {
		case webrtc.PeerConnectionStateConnected:
			select {
			case <-connectedCh:
			default:
				close(connectedCh)
			}
		case webrtc.PeerConnectionStateFailed,
			webrtc.PeerConnectionStateDisconnected,
			webrtc.PeerConnectionStateClosed:
			select {
			case <-disconnectedCh:
			default:
				close(disconnectedCh)
			}
		}
	})

	// Terminal data channel
	var termDC *webrtc.DataChannel

	// File transfer buffer
	var fileHeaderPending *transfer.FileHeader
	var fileBuffer []byte

	pc.OnDataChannel(func(dc *webrtc.DataChannel) {
		switch dc.Label() {
		case "terminal":
			termDC = dc
			dc.OnOpen(func() {
				fmt.Println("[termshare] Connected! Press Ctrl+C to disconnect.\n")
			})
			dc.OnMessage(func(msg webrtc.DataChannelMessage) {
				// Write raw PTY output to stdout
				os.Stdout.Write(msg.Data)
			})
			dc.OnClose(func() {
				fmt.Println("\n[termshare] Session ended.")
				select {
				case <-disconnectedCh:
				default:
					close(disconnectedCh)
				}
			})

		case transfer.DataChannelLabel:
			dc.OnMessage(func(msg webrtc.DataChannelMessage) {
				// Check for file header
				text := string(msg.Data)
				if strings.HasPrefix(text, "HDR:") {
					var hdr transfer.FileHeader
					if err := json.Unmarshal([]byte(text[4:]), &hdr); err == nil {
						fileHeaderPending = &hdr
						fileBuffer = make([]byte, 0, hdr.Size)
					}
					return
				}
				// Accumulate file chunks
				if fileHeaderPending != nil {
					fileBuffer = append(fileBuffer, msg.Data...)
					if int64(len(fileBuffer)) >= fileHeaderPending.Size {
						mgr := transfer.NewManager(dc)
						mgr.ReceiveFile(".", fileBuffer, *fileHeaderPending)
						fileHeaderPending = nil
						fileBuffer = nil
					}
				}
			})

		case tunnel.DataChannelLabel:
			if opts.TunnelPort > 0 {
				gt, err := tunnel.NewGuestTunnel(dc, opts.TunnelPort)
				if err != nil {
					fmt.Fprintf(os.Stderr, "[tunnel] %v\n", err)
					return
				}
				dc.OnMessage(func(msg webrtc.DataChannelMessage) {
					gt.OnMessage(msg.Data)
				})
				fmt.Printf("[termshare] Port tunnel active: localhost:%d → host\n", opts.TunnelPort)
			}
		}
	})

	// ICE candidate relay
	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			return
		}
		candJSON, err := json.Marshal(c.ToJSON())
		if err != nil {
			return
		}
		sig.SendICE(opts.Code, string(candJSON))
	})

	// Create offer
	offer, err := pc.CreateOffer(nil)
	if err != nil {
		return fmt.Errorf("create offer: %w", err)
	}

	gatherComplete := webrtc.GatheringCompletePromise(pc)
	if err := pc.SetLocalDescription(offer); err != nil {
		return fmt.Errorf("set local description: %w", err)
	}
	<-gatherComplete

	if err := sig.SendOffer(opts.Code, pc.LocalDescription().SDP); err != nil {
		return fmt.Errorf("send offer: %w", err)
	}

	// Wait for answer from host
	sigCh := sig.Recv()
	for msg := range sigCh {
		switch msg.Type {
		case "answer":
			if err := pc.SetRemoteDescription(webrtc.SessionDescription{
				Type: webrtc.SDPTypeAnswer,
				SDP:  msg.SDP,
			}); err != nil {
				return fmt.Errorf("set remote description: %w", err)
			}
		case "ice":
			if msg.Candidate != "" {
				var cand webrtc.ICECandidateInit
				if err := json.Unmarshal([]byte(msg.Candidate), &cand); err == nil {
					pc.AddICECandidate(cand)
				}
			}
		}
		select {
		case <-connectedCh:
			goto connected
		default:
		}
	}

connected:
	// Switch stdin to raw mode so keypresses are forwarded immediately
	oldState, err := term.MakeRaw(int(os.Stdin.Fd()))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: couldn't set raw terminal: %v\n", err)
	} else {
		defer term.Restore(int(os.Stdin.Fd()), oldState)
	}

	// Relay SIGWINCH (terminal resize) → host
	go relayResize(termDC)

	// Forward keyboard input → WebRTC
	go func() {
		buf := make([]byte, 256)
		for {
			n, err := os.Stdin.Read(buf)
			if n > 0 && termDC != nil {
				termDC.Send(buf[:n])
			}
			if err != nil {
				break
			}
		}
	}()

	// Continue ICE relay in background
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

	// Handle Ctrl+C gracefully
	sigOS := make(chan os.Signal, 1)
	signal.Notify(sigOS, syscall.SIGINT, syscall.SIGTERM)
	select {
	case <-disconnectedCh:
	case <-sigOS:
		fmt.Println("\r\n[termshare] Disconnecting…")
	}

	return nil
}

// relayResize listens for SIGWINCH and sends terminal dimensions to the host.
func relayResize(dc *webrtc.DataChannel) {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGWINCH)
	for range ch {
		if dc == nil {
			continue
		}
		ws, err := getTermSize()
		if err != nil {
			continue
		}
		// Send resize as special JSON message prefixed with RESIZE:
		msg := fmt.Sprintf(`RESIZE:{"cols":%d,"rows":%d}`, ws.Col, ws.Row)
		dc.SendText(msg)
	}
}

type winsize struct {
	Row, Col uint16
}

func getTermSize() (*winsize, error) {
	cols, rows, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil {
		return nil, err
	}
	return &winsize{Row: uint16(rows), Col: uint16(cols)}, nil
}

// Ensure net is imported (used in tunnel)
var _ = net.Dial
