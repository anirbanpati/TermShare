// Package session implements asciinema-compatible session recording.
// The recording captures PTY byte streams with nanosecond timestamps
// so sessions can be replayed with `asciinema play`.
package session

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"
)

// Recorder records terminal I/O to an asciinema v2 file.
type Recorder struct {
	mu        sync.Mutex
	f         *os.File
	startTime time.Time
	closed    bool
}

// asciinemaHeader is the header written to the recording file.
type asciinemaHeader struct {
	Version   int    `json:"version"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Timestamp int64  `json:"timestamp"`
	Title     string `json:"title"`
	Env       struct {
		Shell string `json:"SHELL"`
		Term  string `json:"TERM"`
	} `json:"env"`
}

// New creates a new recording file at the given path.
// width and height are the initial terminal dimensions.
func New(path string, width, height int) (*Recorder, error) {
	f, err := os.Create(path)
	if err != nil {
		return nil, fmt.Errorf("create recording file: %w", err)
	}

	hdr := asciinemaHeader{
		Version:   2,
		Width:     width,
		Height:    height,
		Timestamp: time.Now().Unix(),
		Title:     "TermShare Recording",
	}
	hdr.Env.Shell = os.Getenv("SHELL")
	hdr.Env.Term = "xterm-256color"

	enc := json.NewEncoder(f)
	if err := enc.Encode(hdr); err != nil {
		f.Close()
		return nil, fmt.Errorf("write asciinema header: %w", err)
	}

	return &Recorder{
		f:         f,
		startTime: time.Now(),
	}, nil
}

// WriteOutput records a chunk of terminal output (stdout) with its timestamp.
func (r *Recorder) WriteOutput(data []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return
	}
	elapsed := time.Since(r.startTime).Seconds()
	// asciinema v2 event: [timestamp, "o", data]
	line := fmt.Sprintf("[%f, \"o\", %s]\n", elapsed, jsonString(string(data)))
	r.f.WriteString(line)
}

// Close flushes and closes the recording file.
func (r *Recorder) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil
	}
	r.closed = true
	return r.f.Close()
}

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
