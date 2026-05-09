// Package tunnel implements local port tunneling over a WebRTC data channel.
// The host exposes a local TCP port; the guest connects to their local port
// and traffic is proxied through the WebRTC "tunnel" data channel.
package tunnel

import (
	"fmt"
	"io"
	"net"
	"sync"

	"github.com/pion/webrtc/v3"
)

const DataChannelLabel = "tunnel"

// HostTunnel listens on the host side and forwards WebRTC data to localhost:port.
type HostTunnel struct {
	port int
	dc   *webrtc.DataChannel
	conn net.Conn
	mu   sync.Mutex
}

// NewHostTunnel creates a host-side tunnel that proxies data channel traffic
// to/from localPort on localhost.
func NewHostTunnel(dc *webrtc.DataChannel, localPort int) *HostTunnel {
	t := &HostTunnel{port: localPort, dc: dc}
	dc.OnOpen(func() {
		go t.dialLocal()
	})
	return t
}

func (t *HostTunnel) dialLocal() {
	conn, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", t.port))
	if err != nil {
		fmt.Printf("[tunnel] failed to connect to localhost:%d: %v\n", t.port, err)
		return
	}
	t.mu.Lock()
	t.conn = conn
	t.mu.Unlock()

	// local → WebRTC
	buf := make([]byte, 32*1024)
	for {
		n, err := conn.Read(buf)
		if n > 0 {
			t.dc.Send(buf[:n])
		}
		if err != nil {
			break
		}
	}
}

// OnMessage should be called when the data channel receives data from the guest.
func (t *HostTunnel) OnMessage(data []byte) {
	t.mu.Lock()
	conn := t.conn
	t.mu.Unlock()
	if conn != nil {
		conn.Write(data)
	}
}

// GuestTunnel listens on localPort and forwards traffic through the WebRTC data channel.
type GuestTunnel struct {
	listenPort int
	dc         *webrtc.DataChannel
	ln         net.Listener
	conn       net.Conn
	mu         sync.Mutex
}

// NewGuestTunnel creates a guest-side TCP listener on listenPort and pipes traffic
// through the WebRTC data channel to the host.
func NewGuestTunnel(dc *webrtc.DataChannel, listenPort int) (*GuestTunnel, error) {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", listenPort))
	if err != nil {
		return nil, fmt.Errorf("listen on port %d: %w", listenPort, err)
	}
	t := &GuestTunnel{listenPort: listenPort, dc: dc, ln: ln}
	go t.acceptLoop()
	return t, nil
}

func (t *GuestTunnel) acceptLoop() {
	conn, err := t.ln.Accept()
	if err != nil {
		return
	}
	t.mu.Lock()
	t.conn = conn
	t.mu.Unlock()

	buf := make([]byte, 32*1024)
	for {
		n, err := conn.Read(buf)
		if n > 0 {
			t.dc.Send(buf[:n])
		}
		if err == io.EOF || err != nil {
			break
		}
	}
}

// OnMessage should be called when the data channel receives data from the host.
func (t *GuestTunnel) OnMessage(data []byte) {
	t.mu.Lock()
	conn := t.conn
	t.mu.Unlock()
	if conn != nil {
		conn.Write(data)
	}
}

// Close shuts down the guest tunnel listener.
func (t *GuestTunnel) Close() error {
	return t.ln.Close()
}
