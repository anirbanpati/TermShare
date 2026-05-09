BINARY      := termshare
SIGNALING   := termshare-signaling
GUI         := termshare-gui
DAEMON      := termshare-daemon
BUILD_DIR   := build
VERSION     := 1.0.0-alpha
LDFLAGS     := -s -w -X main.Version=$(VERSION)
TAURI_DIR   := termshare-tauri
SIDECAR     := $(TAURI_DIR)/src-tauri/binaries/termshare-daemon-x86_64-unknown-linux-gnu

.PHONY: all build build-signaling build-gui build-daemon build-tauri dev-tauri tidy clean install run-signaling install-deps help

all: tidy build build-signaling

## build: Build the termshare CLI binary
build:
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(BINARY) ./cmd/termshare
	@echo "✓ Built $(BUILD_DIR)/$(BINARY)"

## build-signaling: Build the standalone signaling server binary
build-signaling:
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(SIGNALING) ./cmd/signaling
	@echo "✓ Built $(BUILD_DIR)/$(SIGNALING)"

## build-gui: Build the native GTK3 desktop GUI
build-gui:
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=1 go build -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(GUI) ./cmd/termshare-gui
	@echo "✓ Built $(BUILD_DIR)/$(GUI)"

## run-gui: Build and run the GTK3 desktop application
run-gui: build-gui
	./$(BUILD_DIR)/$(GUI)

## build-daemon: Build the Tauri sidecar daemon (Go WebSocket bridge)
build-daemon:
	@mkdir -p $(TAURI_DIR)/src-tauri/binaries
	CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o $(SIDECAR) ./cmd/termshare-daemon
	@echo "✓ Built daemon sidecar → $(SIDECAR)"

## dev-tauri: Run the Tauri desktop app in development mode (hot-reload)
dev-tauri: build-daemon
	@echo "Starting TermShare Tauri desktop app (dev mode)…"
	cd $(TAURI_DIR) && npm run tauri dev

## build-tauri: Build the Tauri desktop app for distribution
build-tauri: build-daemon
	@echo "Building TermShare Tauri desktop app…"
	cd $(TAURI_DIR) && npm run tauri build

## install-deps: Install all Linux system prerequisites (requires sudo)
install-deps:
	@echo "Installing Tauri Linux prerequisites + cloudflared…"
	sudo bash scripts/install-deps.sh

## tidy: Download and tidy Go module dependencies
tidy:
	go mod tidy

## install: Install termshare CLI to /usr/local/bin (requires sudo)
install: build
	@echo "Installing to /usr/local/bin/$(BINARY)…"
	sudo cp $(BUILD_DIR)/$(BINARY) /usr/local/bin/$(BINARY)
	@echo "✓ Installed! Run: termshare --help"

## run-signaling: Run the signaling server locally on :8765
run-signaling: build-signaling
	@echo "Starting signaling server on :8765"
	./$(BUILD_DIR)/$(SIGNALING)

## clean: Remove build artifacts
clean:
	rm -rf $(BUILD_DIR)
	rm -f $(SIDECAR)

## help: Show this help message
help:
	@echo "TermShare Build Targets:"
	@grep -E '^## ' $(MAKEFILE_LIST) | sed 's/## /  /'
