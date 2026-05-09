/**
 * TermShare Signaling Server — Cloudflare Workers + Durable Objects
 *
 * Architecture:
 *   Worker (stateless edge)  →  routes /ws?code=XXXXXX to a SignalingRoom DO
 *   SignalingRoom (DO)        →  holds live WebSocket connections for one room
 *
 * WebSocket protocol (JSON messages):
 *
 *   Client → Server
 *   ─────────────────────────────────────────────────────────────────────────
 *   { "type": "host" }                          Register as host; get code back
 *   { "type": "guest", "code": "123456" }       Register as guest for a room
 *   { "type": "offer",  "sdp": "…"  }          Guest → host: SDP offer
 *   { "type": "answer", "sdp": "…"  }          Host → guest: SDP answer
 *   { "type": "ice",    "candidate": "…" }     ICE candidate relay
 *
 *   Server → Client
 *   ─────────────────────────────────────────────────────────────────────────
 *   { "type": "code",  "code": "123456" }       Sent to host after registration
 *   { "type": "offer", "sdp": "…"  }            Relayed to host from guest
 *   { "type": "answer","sdp": "…"  }            Relayed to guest from host
 *   { "type": "ice",   "candidate": "…" }       Relayed between peers
 *   { "type": "error", "error": "…" }           Error message
 */

export interface Env {
  ROOMS: DurableObjectNamespace;
}

// ─── Main Worker entry point ───────────────────────────────────────────────

export default {
  async fetch(request: Request, env: Env): Promise<Response> {
    const url = new URL(request.url);

    // Health check endpoint
    if (url.pathname === "/health") {
      return new Response("ok", {
        headers: { "Content-Type": "text/plain" },
      });
    }

    // Info endpoint
    if (url.pathname === "/" || url.pathname === "") {
      return new Response(
        "TermShare Signaling Server\nWebSocket endpoint: /ws\n",
        { headers: { "Content-Type": "text/plain" } }
      );
    }

    // WebSocket endpoint: /ws
    if (url.pathname === "/ws") {
      // Must be a WebSocket upgrade
      if (request.headers.get("Upgrade") !== "websocket") {
        return new Response("Expected WebSocket upgrade", { status: 426 });
      }

      // Route to the shared "lobby" Durable Object initially.
      // The DO handles code-based room routing internally.
      const id = env.ROOMS.idFromName("lobby");
      const stub = env.ROOMS.get(id);
      return stub.fetch(request);
    }

    return new Response("Not Found", { status: 404 });
  },
};

// ─── Signaling Room Durable Object ────────────────────────────────────────

type Role = "host" | "guest" | "unknown";

interface PeerState {
  ws: WebSocket;
  role: Role;
  code: string;
}

export class SignalingRoom implements DurableObject {
  private peers: Map<WebSocket, PeerState> = new Map();
  // code → host WebSocket
  private hosts: Map<string, WebSocket> = new Map();
  // code → guest WebSockets (supports multiple guests)
  private guests: Map<string, WebSocket[]> = new Map();
  // buffered messages before host/guest connects
  private hostBuf: Map<string, object[]> = new Map();
  private guestBuf: Map<string, object[]> = new Map();

  constructor(_state: DurableObjectState, _env: Env) {}

  async fetch(request: Request): Promise<Response> {
    const pair = new WebSocketPair();
    const [client, server] = Object.values(pair) as [WebSocket, WebSocket];

    this.handleSession(server);

    return new Response(null, {
      status: 101,
      webSocket: client,
    });
  }

  private handleSession(ws: WebSocket): void {
    ws.accept();

    const state: PeerState = { ws, role: "unknown", code: "" };
    this.peers.set(ws, state);

    ws.addEventListener("message", (event) => {
      try {
        const msg = JSON.parse(event.data as string) as Record<string, string>;
        this.handleMessage(ws, state, msg);
      } catch {
        this.send(ws, { type: "error", error: "Invalid JSON" });
      }
    });

    ws.addEventListener("close", () => {
      this.handleClose(state);
      this.peers.delete(ws);
    });

    ws.addEventListener("error", () => {
      this.handleClose(state);
      this.peers.delete(ws);
    });
  }

  private handleMessage(
    ws: WebSocket,
    state: PeerState,
    msg: Record<string, string>
  ): void {
    switch (msg.type) {
      // ── Host registers ──────────────────────────────────────────────────
      case "host": {
        if (state.role !== "unknown") return;

        const code = msg.code || this.generateCode();
        state.role = "host";
        state.code = code;

        this.hosts.set(code, ws);
        this.send(ws, { type: "code", code });

        // Flush any buffered guest messages (guest joined before host)
        const buf = this.hostBuf.get(code) ?? [];
        this.hostBuf.delete(code);
        for (const m of buf) this.send(ws, m);
        break;
      }

      // ── Guest registers ─────────────────────────────────────────────────
      case "guest": {
        if (state.role !== "unknown" || !msg.code) return;

        const code = msg.code;
        state.role = "guest";
        state.code = code;

        const list = this.guests.get(code) ?? [];
        list.push(ws);
        this.guests.set(code, list);

        // Flush any buffered host messages
        const buf = this.guestBuf.get(code) ?? [];
        this.guestBuf.delete(code);
        for (const m of buf) this.send(ws, m);
        break;
      }

      // ── Guest sends offer → relay to host ───────────────────────────────
      case "offer": {
        if (state.role !== "guest" || !state.code) return;
        const payload = { type: "offer", sdp: msg.sdp };
        const host = this.hosts.get(state.code);
        if (host) {
          this.send(host, payload);
        } else {
          // Buffer until host connects
          const buf = this.hostBuf.get(state.code) ?? [];
          buf.push(payload);
          this.hostBuf.set(state.code, buf);
        }
        break;
      }

      // ── Host sends answer → relay to first guest ─────────────────────
      case "answer": {
        if (state.role !== "host" || !state.code) return;
        const payload = { type: "answer", sdp: msg.sdp };
        const guestList = this.guests.get(state.code) ?? [];
        if (guestList.length > 0) {
          this.send(guestList[0], payload);
        } else {
          const buf = this.guestBuf.get(state.code) ?? [];
          buf.push(payload);
          this.guestBuf.set(state.code, buf);
        }
        break;
      }

      // ── ICE candidate relay ─────────────────────────────────────────────
      case "ice": {
        if (!state.code) return;
        const payload = { type: "ice", candidate: msg.candidate };
        if (state.role === "host") {
          // Host → all guests
          for (const g of this.guests.get(state.code) ?? []) {
            this.send(g, payload);
          }
        } else if (state.role === "guest") {
          // Guest → host
          const host = this.hosts.get(state.code);
          if (host) this.send(host, payload);
        }
        break;
      }

      default:
        this.send(ws, { type: "error", error: `Unknown type: ${msg.type}` });
    }
  }

  private handleClose(state: PeerState): void {
    if (!state.code) return;

    if (state.role === "host") {
      this.hosts.delete(state.code);
      this.hostBuf.delete(state.code);
      // Notify all guests
      for (const g of this.guests.get(state.code) ?? []) {
        this.send(g, { type: "error", error: "Host disconnected" });
      }
      this.guests.delete(state.code);
      this.guestBuf.delete(state.code);
    } else if (state.role === "guest") {
      const list = this.guests.get(state.code) ?? [];
      const filtered = list.filter((g) => g !== state.ws);
      if (filtered.length > 0) {
        this.guests.set(state.code, filtered);
      } else {
        this.guests.delete(state.code);
      }
    }
  }

  private send(ws: WebSocket, data: object): void {
    try {
      ws.send(JSON.stringify(data));
    } catch {
      // WebSocket already closed — ignore
    }
  }

  private generateCode(): string {
    return Math.floor(100000 + Math.random() * 900000).toString();
  }
}
