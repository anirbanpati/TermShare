# ── Stage 1: build ────────────────────────────────────────────────────────────
FROM golang:1.21-alpine AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build \
    -ldflags="-s -w" \
    -o /signaling-server \
    ./cmd/signaling

# ── Stage 2: minimal runtime ──────────────────────────────────────────────────
FROM scratch
COPY --from=builder /signaling-server /signaling-server
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/

EXPOSE 8765
ENV PORT=8765

ENTRYPOINT ["/signaling-server"]
