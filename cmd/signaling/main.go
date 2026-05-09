// Package main implements the deployed TermShare signaling server.
// Reads PORT from env (Render/Railway/Fly set this automatically).
// Supports WebSocket connections at /ws and health checks at /health.
package main

import (
	"log"
	"math/rand"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type Message struct {
	Type      string `json:"type"`
	Code      string `json:"code"`
	SDP       string `json:"sdp,omitempty"`
	Candidate string `json:"candidate,omitempty"`
	Error     string `json:"error,omitempty"`
}

type room struct {
	mu       sync.Mutex
	host     *websocket.Conn
	guests   []*websocket.Conn
	hostBuf  []Message
	guestBuf []Message
}

var (
	rooms   = make(map[string]*room)
	roomsMu sync.Mutex
	upgrader = websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool { return true },
	}
)

func generateCode() string {
	const digits = "0123456789"
	b := make([]byte, 6)
	for i := range b {
		b[i] = digits[rand.Intn(len(digits))]
	}
	return string(b)
}

func getOrCreateRoom(code string) *room {
	roomsMu.Lock()
	defer roomsMu.Unlock()
	r, ok := rooms[code]
	if !ok {
		r = &room{}
		rooms[code] = r
	}
	return r
}

func deleteRoom(code string) {
	roomsMu.Lock()
	defer roomsMu.Unlock()
	delete(rooms, code)
}

func handleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	conn.SetReadDeadline(time.Now().Add(120 * time.Second))
	conn.SetPongHandler(func(string) error {
		conn.SetReadDeadline(time.Now().Add(120 * time.Second))
		return nil
	})

	// Ping keepalive so cloud proxies don't drop the connection
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}()

	var isHost bool
	var sessionCode string

	for {
		var msg Message
		if err := conn.ReadJSON(&msg); err != nil {
			break
		}
		conn.SetReadDeadline(time.Now().Add(120 * time.Second))

		switch msg.Type {
		case "host":
			if sessionCode == "" {
				code := msg.Code
				if code == "" {
					code = generateCode()
				}
				sessionCode = code
				isHost = true
				rm := getOrCreateRoom(code)
				rm.mu.Lock()
				rm.host = conn
				buffered := rm.hostBuf
				rm.hostBuf = nil
				rm.mu.Unlock()
				conn.WriteJSON(Message{Type: "code", Code: code})
				log.Printf("[sig] host registered code=%s", code)
				for _, bm := range buffered {
					conn.WriteJSON(bm)
				}
			}

		case "guest":
			sessionCode = msg.Code
			isHost = false
			rm := getOrCreateRoom(sessionCode)
			rm.mu.Lock()
			rm.guests = append(rm.guests, conn)
			buffered := rm.guestBuf
			rm.guestBuf = nil
			rm.mu.Unlock()
			log.Printf("[sig] guest joined code=%s", sessionCode)
			for _, bm := range buffered {
				conn.WriteJSON(bm)
			}

		case "offer":
			if sessionCode == "" {
				conn.WriteJSON(Message{Type: "error", Error: "not registered"})
				continue
			}
			rm := getOrCreateRoom(sessionCode)
			rm.mu.Lock()
			if rm.host != nil {
				rm.host.WriteJSON(msg)
			} else {
				rm.hostBuf = append(rm.hostBuf, msg)
			}
			rm.mu.Unlock()

		case "answer":
			if sessionCode == "" {
				conn.WriteJSON(Message{Type: "error", Error: "not registered"})
				continue
			}
			rm := getOrCreateRoom(sessionCode)
			rm.mu.Lock()
			if len(rm.guests) > 0 {
				rm.guests[0].WriteJSON(msg)
			} else {
				rm.guestBuf = append(rm.guestBuf, msg)
			}
			rm.mu.Unlock()

		case "ice":
			if sessionCode == "" {
				continue
			}
			rm := getOrCreateRoom(sessionCode)
			rm.mu.Lock()
			if isHost {
				for _, g := range rm.guests {
					g.WriteJSON(msg)
				}
			} else if rm.host != nil {
				rm.host.WriteJSON(msg)
			}
			rm.mu.Unlock()
		}
	}

	if sessionCode != "" && isHost {
		deleteRoom(sessionCode)
		log.Printf("[sig] host left, room %s closed", sessionCode)
	}
}

func main() {
	rand.Seed(time.Now().UnixNano())

	port := os.Getenv("PORT")
	if port == "" {
		port = "8765"
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", handleWS)
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.Write([]byte("ok"))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.Write([]byte("TermShare Signaling Server\nWebSocket endpoint: /ws\n"))
	})

	addr := ":" + port
	log.Printf("[sig] TermShare signaling server listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("[sig] fatal: %v", err)
	}
}
