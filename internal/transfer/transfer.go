// Package transfer implements P2P file transfer over a WebRTC data channel.
// It multiplexes a secondary "file" data channel on the existing PeerConnection.
package transfer

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/pion/webrtc/v3"
)

const (
	chunkSize     = 32 * 1024 // 32KB per chunk
	DataChannelLabel = "file"
)

// FileHeader is sent before file data to convey metadata.
type FileHeader struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// Manager manages file transfer over a WebRTC data channel.
type Manager struct {
	dc        *webrtc.DataChannel
	mu        sync.Mutex
	recvQueue chan receiveJob
}

type receiveJob struct {
	header FileHeader
	data   []byte
}

// NewManager wraps an existing data channel for file transfer.
func NewManager(dc *webrtc.DataChannel) *Manager {
	m := &Manager{
		dc:        dc,
		recvQueue: make(chan receiveJob, 8),
	}
	return m
}

// SendFile sends a local file to the remote peer over the data channel.
func (m *Manager) SendFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open file: %w", err)
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return fmt.Errorf("stat file: %w", err)
	}

	hdr := FileHeader{Name: filepath.Base(path), Size: info.Size()}
	hdrJSON, err := json.Marshal(hdr)
	if err != nil {
		return err
	}

	// Send header with a 4-byte length prefix
	m.mu.Lock()
	hdrLen := make([]byte, 4)
	binary.BigEndian.PutUint32(hdrLen, uint32(len(hdrJSON)))
	if err := m.dc.SendText(fmt.Sprintf("HDR:%s", hdrJSON)); err != nil {
		m.mu.Unlock()
		return err
	}
	m.mu.Unlock()

	buf := make([]byte, chunkSize)
	sent := int64(0)
	for {
		n, err := f.Read(buf)
		if n > 0 {
			m.mu.Lock()
			sendErr := m.dc.Send(buf[:n])
			m.mu.Unlock()
			if sendErr != nil {
				return sendErr
			}
			sent += int64(n)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}
	fmt.Printf("Sent %s (%d bytes)\n", hdr.Name, sent)
	return nil
}

// ReceiveFile saves a file received from the remote peer to destDir.
func (m *Manager) ReceiveFile(destDir string, data []byte, header FileHeader) error {
	destPath := filepath.Join(destDir, header.Name)
	f, err := os.Create(destPath)
	if err != nil {
		return fmt.Errorf("create destination file: %w", err)
	}
	defer f.Close()

	if _, err := f.Write(data); err != nil {
		return err
	}
	fmt.Printf("Received %s → %s\n", header.Name, destPath)
	return nil
}
