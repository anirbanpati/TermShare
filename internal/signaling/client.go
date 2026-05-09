// Package signaling provides a WebSocket client for the TermShare signaling server.
// It handles connecting, registering as host/guest, and relaying SDP/ICE messages.
package signaling

import (
	"encoding/json"
	"fmt"
	"net/url"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const defaultServer = "ws://127.0.0.1:8765/ws"

// Message is the JSON envelope exchanged with the signaling server.
type Message struct {
	Type      string `json:"type"`
	Code      string `json:"code"`
	SDP       string `json:"sdp,omitempty"`
	Candidate string `json:"candidate,omitempty"`
	Error     string `json:"error,omitempty"`
}

// Client is a WebSocket signaling client.
type Client struct {
	conn      *websocket.Conn
	mu        sync.Mutex
	recvCh    chan Message
	serverURL string
}

// New creates a new signaling client connecting to serverURL.
// If serverURL is empty, the default public server is used.
func New(serverURL string) (*Client, error) {
	if serverURL == "" {
		serverURL = defaultServer
	}

	u, err := url.Parse(serverURL)
	if err != nil {
		return nil, fmt.Errorf("invalid server URL: %w", err)
	}

	conn, _, err := websocket.DefaultDialer.Dial(u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("connect to signaling server %s: %w", u.String(), err)
	}

	c := &Client{
		conn:      conn,
		recvCh:    make(chan Message, 64),
		serverURL: serverURL,
	}

	go c.readLoop()
	go c.pingLoop()

	return c, nil
}

func (c *Client) readLoop() {
	defer close(c.recvCh)
	for {
		var msg Message
		if err := c.conn.ReadJSON(&msg); err != nil {
			return
		}
		c.recvCh <- msg
	}
}

func (c *Client) pingLoop() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		c.mu.Lock()
		err := c.conn.WriteMessage(websocket.PingMessage, nil)
		c.mu.Unlock()
		if err != nil {
			return
		}
	}
}

// Send sends a message to the signaling server.
func (c *Client) Send(msg Message) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.conn.WriteJSON(msg)
}

// Recv returns the channel on which incoming messages arrive.
func (c *Client) Recv() <-chan Message {
	return c.recvCh
}

// RegisterHost registers this client as a host and returns the session code.
func (c *Client) RegisterHost(preferredCode string) (string, error) {
	if err := c.Send(Message{Type: "host", Code: preferredCode}); err != nil {
		return "", err
	}
	for msg := range c.recvCh {
		if msg.Type == "code" {
			return msg.Code, nil
		}
		if msg.Type == "error" {
			return "", fmt.Errorf("server error: %s", msg.Error)
		}
		// queue non-code messages back (shouldn't happen before code is received)
		go func(m Message) { c.recvCh <- m }(msg)
	}
	return "", fmt.Errorf("connection closed before code received")
}

// RegisterGuest registers this client as a guest for the given code.
func (c *Client) RegisterGuest(code string) error {
	return c.Send(Message{Type: "guest", Code: code})
}

// Close closes the WebSocket connection.
func (c *Client) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.conn.WriteMessage(websocket.CloseMessage,
		websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
	return c.conn.Close()
}

// SendOffer sends an SDP offer to the host via the signaling server.
func (c *Client) SendOffer(code, sdp string) error {
	return c.Send(Message{Type: "offer", Code: code, SDP: sdp})
}

// SendAnswer sends an SDP answer to the guest via the signaling server.
func (c *Client) SendAnswer(code, sdp string) error {
	return c.Send(Message{Type: "answer", Code: code, SDP: sdp})
}

// SendICE sends an ICE candidate to the peer via the signaling server.
func (c *Client) SendICE(code, candidateJSON string) error {
	return c.Send(Message{Type: "ice", Code: code, Candidate: candidateJSON})
}

// MarshalCandidate marshals a Pion ICE candidate to a JSON string.
func MarshalCandidate(v interface{}) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}
