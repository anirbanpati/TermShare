// termshare-daemon is the backend process for the TermShare Tauri desktop app.
// It starts an embedded signaling server, then accepts a local WebSocket
// connection from the Tauri frontend. The frontend sends JSON control messages
// (host/join/disconnect) and receives terminal output events in return.
//
// NAT traversal waterfall:
//  1. mDNS (local LAN, zero-config)
//  2. STUN / direct ICE (works for most home routers)
//  3. Cloudflare Tunnel (cloudflared) — optional, exposes signaling server
//     publicly via *.trycloudflare.com so the guest can always connect
//
// Protocol (frontend → daemon):
//
//	{"type":"host","readonly":false,"tunnel":"cloudflare"}  // tunnel: "none"|"cloudflare"
//	{"type":"join","code":"123456","server":"wss://..."}    // server overrides default
//	{"type":"input","data":"<base64>"}
//	{"type":"resize","cols":120,"rows":30}
//	{"type":"approve"}
//	{"type":"reject"}
//	{"type":"disconnect"}
//
// Protocol (daemon → frontend):
//
//	{"type":"code","code":"123456"}
//	{"type":"tunnel_url","url":"https://xyz.trycloudflare.com"}
//	{"type":"output","data":"<base64>"}
//	{"type":"status","msg":"..."}
//	{"type":"connected"}
//	{"type":"disconnected"}
//	{"type":"error","msg":"..."}
//	{"type":"approval_needed","code":"123456"}
package main

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/pion/ice/v2"
	"github.com/pion/webrtc/v3"
	ipty "github.com/termshare/termshare/internal/pty"
	isig "github.com/termshare/termshare/internal/signaling"
	"github.com/termshare/termshare/internal/sigserver"
)

const (
	daemonPort     = "8932"                                                          // Tauri↔daemon WebSocket
	deployedSigURL = "wss://termshare-signaling.anirbanpati-work.workers.dev/ws"     // Cloudflare Worker
	localSigURL    = "ws://localhost:8765/ws"                                         // embedded fallback (LAN)
)

// ─── wire protocol ────────────────────────────────────────────────────────────

type Msg struct {
	Type      string `json:"type"`
	Code      string `json:"code,omitempty"`
	Data      string `json:"data,omitempty"` // base64
	Msg       string `json:"msg,omitempty"`
	URL       string `json:"url,omitempty"`
	Server    string `json:"server,omitempty"` // override signaling server
	Tunnel    string `json:"tunnel,omitempty"` // "none" | "cloudflare"
	Cols      int    `json:"cols,omitempty"`
	Rows      int    `json:"rows,omitempty"`
	ReadOnly  bool   `json:"readonly,omitempty"`
	Candidate string `json:"candidate,omitempty"`
}

// ─── session state ────────────────────────────────────────────────────────────

type session struct {
	mu           sync.Mutex
	ws           *websocket.Conn
	pc           *webrtc.PeerConnection
	termDC       *webrtc.DataChannel
	ptySession   *ipty.Session
	approvalCh   chan bool
	disconnectCh chan struct{}
	cfProc       *exec.Cmd // cloudflared child process
}

func newSession(ws *websocket.Conn) *session {
	return &session{
		ws:           ws,
		approvalCh:   make(chan bool, 1),
		disconnectCh: make(chan struct{}),
	}
}

func (s *session) send(m Msg) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ws.WriteJSON(m)
}

func (s *session) sendStatus(msg string) { s.send(Msg{Type: "status", Msg: msg}) }
func (s *session) sendError(msg string)  { s.send(Msg{Type: "error", Msg: msg}) }

func (s *session) cleanup() {
	if s.cfProc != nil && s.cfProc.Process != nil {
		s.cfProc.Process.Kill()
	}
	if s.ptySession != nil {
		s.ptySession.Close()
	}
	if s.pc != nil {
		s.pc.Close()
	}
}

// ─── Cloudflare Tunnel ────────────────────────────────────────────────────────

// startCloudflareTunnel launches cloudflared to expose the local signaling
// server publicly. It returns the public *.trycloudflare.com URL (wss://).
// If cloudflared is not installed or fails, it returns ("", err).
func startCloudflareTunnel(sess *session) (string, error) {
	sess.sendStatus("Starting Cloudflare Tunnel…")

	// cloudflared tunnel --url http://localhost:8765
	cmd := exec.Command("cloudflared", "tunnel", "--url", "http://localhost:8765",
		"--no-autoupdate",
	)
	sess.cfProc = cmd

	stderr, err := cmd.StderrPipe()
	if err != nil {
		return "", fmt.Errorf("pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("cloudflared not found or failed to start: %w\nInstall: https://developers.cloudflare.com/cloudflare-one/connections/connect-apps/install-and-setup/", err)
	}

	// Parse the public URL from cloudflared's stderr output
	urlCh := make(chan string, 1)
	go func() {
		scanner := bufio.NewScanner(stderr)
		for scanner.Scan() {
			line := scanner.Text()
			log.Printf("[cloudflared] %s", line)
			// cloudflared emits lines like:
			//   INF |  https://xyz.trycloudflare.com       |
			if strings.Contains(line, "trycloudflare.com") {
				// extract URL
				parts := strings.Fields(line)
				for _, p := range parts {
					if strings.HasPrefix(p, "https://") && strings.Contains(p, "trycloudflare.com") {
						urlCh <- p
						return
					}
				}
			}
		}
		close(urlCh)
	}()

	// Wait up to 20 seconds for the tunnel URL
	select {
	case url := <-urlCh:
		if url == "" {
			return "", fmt.Errorf("cloudflared started but no public URL emitted")
		}
		// Convert https:// → wss:// for WebSocket usage
		wsURL := "wss://" + strings.TrimPrefix(url, "https://") + "/ws"
		return wsURL, nil
	case <-time.After(20 * time.Second):
		cmd.Process.Kill()
		return "", fmt.Errorf("cloudflared timed out — ensure cloudflared is installed")
	}
}

// ─── WebRTC helpers ───────────────────────────────────────────────────────────

func newPeerConnection() (*webrtc.PeerConnection, error) {
	config := webrtc.Configuration{
		ICEServers: []webrtc.ICEServer{
			{URLs: []string{"stun:stun.l.google.com:19302"}},
			{URLs: []string{"stun:stun1.l.google.com:19302"}},
			// Cloudflare STUN
			{URLs: []string{"stun:stun.cloudflare.com:3478"}},
		},
		ICETransportPolicy: webrtc.ICETransportPolicyAll,
	}
	se := webrtc.SettingEngine{}
	se.SetICEMulticastDNSMode(ice.MulticastDNSModeQueryAndGather)
	api := webrtc.NewAPI(webrtc.WithSettingEngine(se))
	return api.NewPeerConnection(config)
}

// ─── host mode ────────────────────────────────────────────────────────────────

func runHost(sess *session, opts Msg) {
	defer func() {
		sess.cleanup()
		select {
		case <-sess.disconnectCh:
		default:
			close(sess.disconnectCh)
		}
	}()

	// Determine signaling server URL + optional Cloudflare tunnel
	// Default: use the deployed public server so cross-network sessions work
	sigURL := deployedSigURL
	if opts.Server != "" {
		sigURL = opts.Server
	}

	if opts.Tunnel == "cloudflare" {
		tunnelURL, err := startCloudflareTunnel(sess)
		if err != nil {
			sess.sendError("Cloudflare Tunnel failed: " + err.Error())
			sess.sendStatus("Falling back to local signaling…")
			// Fall back gracefully — local signaling still works for LAN
		} else {
			sigURL = tunnelURL
			// Notify frontend of the public URL
			sess.send(Msg{Type: "tunnel_url", URL: tunnelURL})
			sess.sendStatus("Cloudflare Tunnel active → " + tunnelURL)
		}
	}

	sess.sendStatus("Connecting to signaling server…")

	sig, err := isig.New(sigURL)
	if err != nil {
		sess.sendError("Signaling server unavailable: " + err.Error())
		return
	}
	defer sig.Close()

	code, err := sig.RegisterHost("")
	if err != nil {
		sess.sendError("Failed to register host: " + err.Error())
		return
	}

	sess.send(Msg{Type: "code", Code: code})
	sess.sendStatus("Waiting for guest… (code: " + code + ")")

	pc, err := newPeerConnection()
	if err != nil {
		sess.sendError("WebRTC error: " + err.Error())
		return
	}
	sess.pc = pc

	termDC, err := pc.CreateDataChannel("terminal", nil)
	if err != nil {
		sess.sendError("Data channel error: " + err.Error())
		return
	}
	sess.termDC = termDC

	// Spawn PTY
	ptySession, err := ipty.Start()
	if err != nil {
		sess.sendError("PTY error: " + err.Error())
		return
	}
	sess.ptySession = ptySession

	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			return
		}
		b, _ := json.Marshal(c.ToJSON())
		sig.SendICE(code, string(b))
	})

	pc.OnConnectionStateChange(func(s webrtc.PeerConnectionState) {
		sess.sendStatus("WebRTC: " + s.String())
		if s == webrtc.PeerConnectionStateFailed {
			sess.sendError("WebRTC connection failed.")
		}
	})

	termDC.OnOpen(func() {
		sess.send(Msg{Type: "connected"})
		sess.sendStatus("Guest connected — streaming terminal")

		// PTY → WebRTC + mirror to frontend
		go func() {
			buf := make([]byte, 4096)
			for {
				n, err := ptySession.Read(buf)
				if n > 0 {
					chunk := make([]byte, n)
					copy(chunk, buf[:n])
					termDC.Send(chunk)
					sess.send(Msg{Type: "output", Data: base64.StdEncoding.EncodeToString(chunk)})
				}
				if err != nil {
					return
				}
			}
		}()
	})

	termDC.OnMessage(func(msg webrtc.DataChannelMessage) {
		if opts.ReadOnly {
			return
		}
		ptySession.Write(msg.Data)
	})

	sigCh := sig.Recv()

	// Wait for guest offer
	var pendingOffer *webrtc.SessionDescription
	for msg := range sigCh {
		if msg.Type == "offer" {
			sess.send(Msg{Type: "approval_needed", Code: code})
			approved := <-sess.approvalCh
			if !approved {
				sess.sendStatus("Connection rejected.")
				continue
			}
			offer := webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: msg.SDP}
			pendingOffer = &offer
		}
		if pendingOffer != nil {
			break
		}
	}

	if pendingOffer == nil {
		sess.sendError("No offer received")
		return
	}

	if err := pc.SetRemoteDescription(*pendingOffer); err != nil {
		sess.sendError("SDP error: " + err.Error())
		return
	}

	answer, err := pc.CreateAnswer(nil)
	if err != nil {
		sess.sendError("Answer error: " + err.Error())
		return
	}

	gatherDone := webrtc.GatheringCompletePromise(pc)
	pc.SetLocalDescription(answer)
	<-gatherDone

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
		sess.send(Msg{Type: "disconnected"})
		sess.sendStatus("Shell exited.")
	case <-time.After(24 * time.Hour):
	}
}

// ─── guest mode ───────────────────────────────────────────────────────────────

func runGuest(sess *session, code string, serverURL string) {
	defer func() {
		select {
		case <-sess.disconnectCh:
		default:
			close(sess.disconnectCh)
		}
	}()

	sigURL := deployedSigURL
	if serverURL != "" {
		sigURL = serverURL
	}

	sess.sendStatus("Connecting to signaling server…")

	sig, err := isig.New(sigURL)
	if err != nil {
		sess.sendError("Signaling server unavailable: " + err.Error())
		return
	}
	defer sig.Close()

	if err := sig.RegisterGuest(code); err != nil {
		sess.sendError("Failed to register: " + err.Error())
		return
	}

	sess.sendStatus("Registered — creating WebRTC offer…")

	pc, err := newPeerConnection()
	if err != nil {
		sess.sendError("WebRTC error: " + err.Error())
		return
	}
	defer pc.Close()
	sess.pc = pc

	connectedCh := make(chan struct{})

	pc.OnConnectionStateChange(func(s webrtc.PeerConnectionState) {
		sess.sendStatus("WebRTC: " + s.String())
		if s == webrtc.PeerConnectionStateConnected {
			select {
			case <-connectedCh:
			default:
				close(connectedCh)
			}
		}
	})

	pc.OnDataChannel(func(dc *webrtc.DataChannel) {
		if dc.Label() != "terminal" {
			return
		}
		sess.termDC = dc
		dc.OnOpen(func() {
			sess.send(Msg{Type: "connected"})
			sess.sendStatus("Connected to host terminal")
		})
		dc.OnMessage(func(msg webrtc.DataChannelMessage) {
			sess.send(Msg{Type: "output", Data: base64.StdEncoding.EncodeToString(msg.Data)})
		})
		dc.OnClose(func() {
			sess.send(Msg{Type: "disconnected"})
		})
	})

	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			return
		}
		b, _ := json.Marshal(c.ToJSON())
		sig.SendICE(code, string(b))
	})

	offer, err := pc.CreateOffer(nil)
	if err != nil {
		sess.sendError("Offer error: " + err.Error())
		return
	}

	gatherDone := webrtc.GatheringCompletePromise(pc)
	pc.SetLocalDescription(offer)
	<-gatherDone

	if err := sig.SendOffer(code, pc.LocalDescription().SDP); err != nil {
		sess.sendError("Send offer error: " + err.Error())
		return
	}

	sess.sendStatus("Offer sent — waiting for host answer…")

	sigCh := sig.Recv()
	for msg := range sigCh {
		switch msg.Type {
		case "answer":
			pc.SetRemoteDescription(webrtc.SessionDescription{
				Type: webrtc.SDPTypeAnswer,
				SDP:  msg.SDP,
			})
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
	sess.sendStatus("P2P connected!")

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
	case <-sess.disconnectCh:
	case <-time.After(24 * time.Hour):
	}
}

// ─── daemon WebSocket handler ─────────────────────────────────────────────────

var wsUpgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

func handleClient(w http.ResponseWriter, r *http.Request) {
	ws, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("WS upgrade error: %v", err)
		return
	}
	defer ws.Close()

	sess := newSession(ws)

	for {
		var msg Msg
		if err := ws.ReadJSON(&msg); err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway) {
				log.Printf("client disconnected: %v", err)
			}
			break
		}

		switch msg.Type {
		case "host":
			go runHost(sess, msg)

		case "join":
			code := strings.TrimSpace(msg.Code)
			if len(code) != 6 {
				sess.sendError("Invalid code — must be 6 digits")
				continue
			}
			go runGuest(sess, code, msg.Server)

		case "approve":
			select {
			case sess.approvalCh <- true:
			default:
			}

		case "reject":
			select {
			case sess.approvalCh <- false:
			default:
			}

		case "input":
			raw, err := base64.StdEncoding.DecodeString(msg.Data)
			if err != nil {
				continue
			}
			// Host: write to local PTY
			if sess.ptySession != nil {
				sess.ptySession.Write(raw)
			}
			// Guest: forward over WebRTC data channel
			if sess.termDC != nil && sess.ptySession == nil {
				sess.termDC.Send(raw)
			}

		case "resize":
			if sess.ptySession != nil && msg.Cols > 0 && msg.Rows > 0 {
				ipty.ResizeTo(sess.ptySession.PTY, uint16(msg.Cols), uint16(msg.Rows))
			}
			if sess.termDC != nil {
				resizeMsg := fmt.Sprintf(`RESIZE:{"cols":%d,"rows":%d}`, msg.Cols, msg.Rows)
				sess.termDC.SendText(resizeMsg)
			}

		case "disconnect":
			sess.cleanup()
			sess.send(Msg{Type: "disconnected"})
		}
	}

	sess.cleanup()
}

// ─── main ─────────────────────────────────────────────────────────────────────

func main() {
	// Start embedded signaling server
	if err := sigserver.StartEmbedded(":8765"); err != nil {
		log.Fatalf("Failed to start signaling server: %v", err)
	}

	// Wait for port to be ready
	for i := 0; i < 20; i++ {
		c, err := net.DialTimeout("tcp", "localhost:8765", 200*time.Millisecond)
		if err == nil {
			c.Close()
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	log.Println("[daemon] Signaling server ready on :8765")

	// Start daemon WebSocket server
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", handleClient)
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "ok")
	})

	addr := "127.0.0.1:" + daemonPort
	log.Printf("[daemon] Listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		fmt.Fprintf(os.Stderr, "[daemon] server error: %v\n", err)
		os.Exit(1)
	}
}
