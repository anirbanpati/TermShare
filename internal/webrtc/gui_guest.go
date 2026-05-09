// gui_guest.go — GUI-aware guest session runner.
// Mirrors RunGuest but routes received terminal bytes to the GUI callback
// instead of writing to os.Stdout, and reads input from a channel.
package webrtc

import (
	"encoding/json"
	"fmt"
	"net"
	"strings"

	"github.com/pion/ice/v2"
	"github.com/pion/webrtc/v3"
	isig "github.com/termshare/termshare/internal/signaling"
	"github.com/termshare/termshare/internal/transfer"
	"github.com/termshare/termshare/internal/tunnel"
)

// GuestInputCh is the channel through which the GUI sends keyboard bytes to the guest.
var GuestInputCh = make(chan []byte, 256)

// RunGuestGUI connects to a host as a guest, routing output to the registered callback.
func RunGuestGUI(opts GuestOptions) error {
	sig, err := isig.New(opts.ServerURL)
	if err != nil {
		return fmt.Errorf("signaling: %w", err)
	}
	defer sig.Close()

	if err := sig.RegisterGuest(opts.Code); err != nil {
		return fmt.Errorf("register guest: %w", err)
	}

	emitGuestStatus("Connecting to session " + opts.Code + "…")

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

	var termDC *webrtc.DataChannel
	var fileHeaderPending *transfer.FileHeader
	var fileBuffer []byte

	pc.OnDataChannel(func(dc *webrtc.DataChannel) {
		switch dc.Label() {
		case "terminal":
			termDC = dc
			dc.OnOpen(func() {
				emitGuestStatus("Connected — session active")
				// Forward keyboard input from GUI to host
				go func() {
					for data := range GuestInputCh {
						if termDC != nil {
							termDC.Send(data)
						}
					}
				}()
			})
			dc.OnMessage(func(msg webrtc.DataChannelMessage) {
				data := make([]byte, len(msg.Data))
				copy(data, msg.Data)
				emitGuestOutput(data)
			})
			dc.OnClose(func() {
				emitGuestStatus("Session ended.")
				select {
				case <-disconnectedCh:
				default:
					close(disconnectedCh)
				}
			})

		case transfer.DataChannelLabel:
			dc.OnMessage(func(msg webrtc.DataChannelMessage) {
				text := string(msg.Data)
				if strings.HasPrefix(text, "HDR:") {
					var hdr transfer.FileHeader
					if err := json.Unmarshal([]byte(text[4:]), &hdr); err == nil {
						fileHeaderPending = &hdr
						fileBuffer = make([]byte, 0, hdr.Size)
					}
					return
				}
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
					emitGuestStatus(fmt.Sprintf("tunnel error: %v", err))
					return
				}
				dc.OnMessage(func(msg webrtc.DataChannelMessage) { gt.OnMessage(msg.Data) })
			}
		}
	})

	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			return
		}
		if b, err := json.Marshal(c.ToJSON()); err == nil {
			sig.SendICE(opts.Code, string(b))
		}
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
				if json.Unmarshal([]byte(msg.Candidate), &cand) == nil {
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
	emitGuestStatus("Connected — session active")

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

	<-disconnectedCh
	emitGuestStatus("Session ended.")
	return nil
}

// Ensure net is imported (used transitively by tunnel)
var _ = net.Dial
