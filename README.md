# TermShare

**Zero-config, peer-to-peer terminal sharing over WebRTC.**

TermShare lets you instantly share your terminal session with anyone — no port forwarding, no SSH tunnels, no account required. Built with Go + WebRTC for low-latency, encrypted connections.

## ✨ Features

- **P2P Terminal Sharing** — Direct WebRTC connections between host and guest
- **Zero Configuration** — No firewall rules, no port forwarding needed
- **Cross-Platform** — Linux, macOS, and Windows support
- **Encrypted** — All traffic is end-to-end encrypted via DTLS
- **Desktop App** — Native Tauri-based GUI with embedded terminal
- **Session Recording** — Record and replay terminal sessions (`.cast` format)
- **Cloudflare Tunnel** — Optional HTTPS tunnel for web-based access
- **Self-Contained Signaling** — Embedded signaling server, no external dependencies

## 🏗️ Architecture

```
┌──────────────┐    WebRTC (P2P)    ┌──────────────┐
│   Host CLI   │◄──────────────────►│   Guest CLI  │
│  (PTY + Go)  │                    │   (Go)       │
└──────┬───────┘                    └──────────────┘
       │
       │  Signaling (WebSocket)
       ▼
┌──────────────┐
│   Signaling  │  Cloudflare Worker / Embedded
│   Server     │
└──────────────┘
```

## 📦 Project Structure

```
TermShare/
├── cmd/
│   ├── termshare/          # CLI entry point
│   ├── termshare-daemon/   # Daemon with PTY management
│   ├── termshare-gui/      # GTK-based GUI (Go)
│   └── signaling/          # Standalone signaling server
├── internal/
│   ├── webrtc/             # WebRTC host/guest logic
│   ├── gui/                # GUI components
│   ├── pty/                # PTY abstraction
│   ├── session/            # Session recording
│   ├── signaling/          # Signaling client
│   ├── sigserver/          # Embedded signaling server
│   ├── transfer/           # Data transfer helpers
│   └── tunnel/             # Cloudflare tunnel integration
├── termshare-tauri/        # Tauri desktop app (TypeScript + Rust)
├── signaling-worker/       # Cloudflare Worker signaling server
├── scripts/                # Build & install scripts
├── .github/workflows/      # CI/CD (GitHub Actions)
├── Dockerfile              # Container build
├── Makefile                # Build targets
└── render.yaml             # Render.com deployment
```

## 🚀 Quick Start

### Prerequisites

- **Go** 1.21+
- **GTK 4** and **libadwaita** (for GUI builds)
- **Node.js** 18+ (for Tauri desktop app)

### Build from Source

```bash
# Install system dependencies (Ubuntu/Debian)
./scripts/install-deps.sh

# Build all binaries
make all

# Or build individually
make termshare          # CLI only
make termshare-daemon   # Daemon
make termshare-gui      # GTK GUI
```

### Usage

#### Host a Session
```bash
./build/termshare host
```
This starts a terminal session and displays a session ID for guests to join.

#### Join a Session
```bash
./build/termshare join <session-id>
```

### Tauri Desktop App

```bash
cd termshare-tauri
npm install
npm run tauri dev
```

## 🔧 Development

```bash
# Run signaling server locally
go run cmd/signaling/main.go

# Build with race detector
make GOFLAGS="-race" termshare

# Deploy signaling worker to Cloudflare
cd signaling-worker
npx wrangler deploy
```

## 📋 CI/CD

GitHub Actions workflows build and package for:
- **Linux** (x86_64) — `.deb`, `.AppImage`
- **Windows** (x86_64) — `.msi`, `.exe`
- **macOS** (x86_64, aarch64) — `.dmg`

## 🛡️ Security

All peer-to-peer connections use **DTLS encryption** provided by WebRTC. The signaling server only relays connection metadata (SDP offers/answers and ICE candidates) — no terminal data passes through it.

## 📄 License

MIT

## 🤝 Contributing

Contributions welcome! Please open an issue or PR.

---

**Built with** [Go](https://go.dev) • [Pion WebRTC](https://github.com/pion/webrtc) • [Tauri](https://tauri.app) • [Cloudflare Workers](https://workers.cloudflare.com)
