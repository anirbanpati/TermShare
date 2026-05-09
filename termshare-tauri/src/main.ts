import "./styles.css";
import "xterm/css/xterm.css";
import { invoke } from "@tauri-apps/api/core";
import { Terminal } from "xterm";
import { FitAddon } from "@xterm/addon-fit";
import { WebLinksAddon } from "@xterm/addon-web-links";

// ─── Terminal setup ────────────────────────────────────────────────────────

const term = new Terminal({
  theme: {
    background: "#0a0c10",
    foreground: "#eaedf5",
    cursor: "#7c6aff",
    cursorAccent: "#0a0c10",
    selectionBackground: "rgba(124,106,255,0.25)",
    black: "#1e2030",
    red: "#ff5470",
    green: "#2ddc8b",
    yellow: "#ffb830",
    blue: "#7c6aff",
    magenta: "#d677ff",
    cyan: "#50e3c2",
    white: "#c8d3f5",
    brightBlack: "#444b6a",
    brightRed: "#ff6c8a",
    brightGreen: "#4debb5",
    brightYellow: "#ffc948",
    brightBlue: "#9d8fff",
    brightMagenta: "#e09bff",
    brightCyan: "#7ae8d8",
    brightWhite: "#eaedf5",
  },
  fontFamily: "'JetBrains Mono', 'Fira Code', 'Cascadia Code', monospace",
  fontSize: 14,
  lineHeight: 1.4,
  cursorBlink: true,
  cursorStyle: "block",
  scrollback: 5000,
  allowProposedApi: true,
});

const fitAddon = new FitAddon();
term.loadAddon(fitAddon);
term.loadAddon(new WebLinksAddon());

// ─── State ─────────────────────────────────────────────────────────────────

type AppMode = "idle" | "host" | "guest";

let ws: WebSocket | null = null;
let mode: AppMode = "idle";
let tunnelPublicURL: string | null = null;

// ─── DOM refs ──────────────────────────────────────────────────────────────

const $statusBar      = document.getElementById("status-bar")!;
const $statusLabel    = document.getElementById("status-label")!;
const $splash         = document.getElementById("splash")!;
const $termWrap       = document.getElementById("terminal-wrap")!;
const $termTitle      = document.getElementById("terminal-title")!;
const $connBadge      = document.getElementById("conn-badge")!;
const $logEntries     = document.getElementById("log-entries")!;

const $codeDisplay    = document.getElementById("code-display")!;
const $sessionCode    = document.getElementById("session-code")!;
const $codeTip        = document.getElementById("code-tip")!;
const $tunnelBadge    = document.getElementById("tunnel-badge")!;
const $tunnelURL      = document.getElementById("tunnel-url")!;
const $approvalPanel  = document.getElementById("approval-panel")!;
const $btnDisconnect  = document.getElementById("btn-disconnect")!;

const $tabHost        = document.getElementById("tab-host")!;
const $tabGuest       = document.getElementById("tab-guest")!;
const $panelHost      = document.getElementById("panel-host")!;
const $panelGuest     = document.getElementById("panel-guest")!;

const $btnHostStart   = document.getElementById("btn-host-start") as HTMLButtonElement;
const $btnGuestJoin   = document.getElementById("btn-guest-join") as HTMLButtonElement;
const $hostReadonly   = document.getElementById("host-readonly") as HTMLInputElement;
const $hostCfTunnel   = document.getElementById("host-cf-tunnel") as HTMLInputElement;
const $guestCode      = document.getElementById("guest-code") as HTMLInputElement;
const $guestServer    = document.getElementById("guest-server") as HTMLInputElement;
const $btnApprove     = document.getElementById("btn-approve") as HTMLButtonElement;
const $btnReject      = document.getElementById("btn-reject") as HTMLButtonElement;
const $btnCopyTunnel  = document.getElementById("btn-copy-tunnel") as HTMLButtonElement;

// ─── Utilities ─────────────────────────────────────────────────────────────

function log(msg: string, type: "info" | "error" | "success" = "info") {
  const el = document.createElement("div");
  el.className = `log-entry${type !== "info" ? " " + type : ""}`;
  const t = new Date().toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit" });
  el.textContent = `[${t}] ${msg}`;
  $logEntries.appendChild(el);
  $logEntries.scrollTop = $logEntries.scrollHeight;
}

function setStatus(label: string, state: "idle" | "connecting" | "connected" | "error") {
  $statusLabel.textContent = label;
  $statusBar.className = state;
}

function showTerminal(title: string) {
  $splash.classList.add("hidden");
  $termWrap.classList.remove("hidden");
  $termTitle.textContent = title;
  if (!term.element) {
    term.open(document.getElementById("terminal")!);
  }
  requestAnimationFrame(() => fitAddon.fit());
}

function showSplash() {
  $splash.classList.remove("hidden");
  $termWrap.classList.add("hidden");
}

function setConnBadge(conn: boolean) {
  if (conn) {
    $connBadge.textContent = "● Connected";
    $connBadge.style.color = "var(--success)";
  } else {
    $connBadge.textContent = "○ Disconnected";
    $connBadge.style.color = "var(--danger)";
  }
}

async function copyToClipboard(text: string, btn?: HTMLElement) {
  await navigator.clipboard.writeText(text);
  if (btn) {
    const orig = btn.textContent;
    btn.textContent = "✓ Copied!";
    setTimeout(() => (btn.textContent = orig), 1500);
  }
}

// ─── Daemon communication ───────────────────────────────────────────────────

async function connectDaemon(): Promise<WebSocket> {
  const wsUrl: string = await invoke("start_daemon");
  log("Starting daemon…");
  return new Promise((resolve, reject) => {
    let attempts = 0;
    const tryConnect = () => {
      const socket = new WebSocket(wsUrl);
      socket.onopen  = () => { log("Daemon connected", "success"); resolve(socket); };
      socket.onerror = () => {
        if (++attempts < 10) setTimeout(tryConnect, 400);
        else reject(new Error("Cannot reach daemon after retries"));
      };
    };
    tryConnect();
  });
}

interface DaemonMsg {
  type: string;
  code?: string;
  data?: string;
  msg?: string;
  url?: string;
}

function handleDaemonMsg(msg: DaemonMsg) {
  switch (msg.type) {
    case "status":
      setStatus(msg.msg || "…", "connecting");
      log(msg.msg || "");
      break;

    case "code":
      $sessionCode.textContent = msg.code || "";
      $codeDisplay.classList.remove("hidden");
      setStatus("Session active  •  code " + msg.code, "connected");
      log("Session code: " + msg.code, "success");
      break;

    case "tunnel_url":
      tunnelPublicURL = msg.url || null;
      if (tunnelPublicURL) {
        // Show as https:// for display
        const displayURL = tunnelPublicURL.replace("wss://", "https://").replace("/ws", "");
        $tunnelURL.textContent = displayURL;
        $tunnelBadge.classList.remove("hidden");
        log("Cloudflare Tunnel active: " + displayURL, "success");
        // Update code tip
        $codeTip.textContent = "Share code + tunnel URL with guest";
      }
      break;

    case "output":
      if (msg.data) {
        const bytes = Uint8Array.from(atob(msg.data), (c) => c.charCodeAt(0));
        term.write(bytes);
      }
      break;

    case "connected":
      setConnBadge(true);
      setStatus("Connected", "connected");
      log("Peer connected!", "success");
      break;

    case "disconnected":
      setConnBadge(false);
      setStatus("Idle", "idle");
      log("Session ended.");
      break;

    case "approval_needed":
      $approvalPanel.classList.remove("hidden");
      log("⚠ Guest requesting connection — awaiting your approval");
      break;

    case "error":
      setStatus("Error", "error");
      log("Error: " + (msg.msg || "unknown"), "error");
      term.writeln(`\r\n\x1b[31m[TermShare] ${msg.msg}\x1b[0m\r\n`);
      break;
  }
}

// ─── Session lifecycle ──────────────────────────────────────────────────────

function wireTerminal() {
  term.onData((data) => {
    if (!ws || ws.readyState !== WebSocket.OPEN) return;
    ws.send(JSON.stringify({
      type: "input",
      data: btoa(String.fromCharCode(...new TextEncoder().encode(data))),
    }));
  });
  term.onResize(({ cols, rows }) => {
    if (!ws || ws.readyState !== WebSocket.OPEN) return;
    ws.send(JSON.stringify({ type: "resize", cols, rows }));
  });
}

async function startHostSession() {
  $btnHostStart.disabled = true;
  setStatus("Starting…", "connecting");
  tunnelPublicURL = null;
  $tunnelBadge.classList.add("hidden");

  const useCFTunnel = $hostCfTunnel.checked;

  try {
    ws = await connectDaemon();
    ws.onmessage = (ev) => handleDaemonMsg(JSON.parse(ev.data));
    ws.onclose   = () => { log("Daemon connection closed"); resetUI(); };

    showTerminal("Host — Streaming Terminal");
    $btnDisconnect.classList.remove("hidden");
    wireTerminal();

    ws.send(JSON.stringify({
      type:     "host",
      readonly: $hostReadonly.checked,
      tunnel:   useCFTunnel ? "cloudflare" : "none",
    }));

    mode = "host";
  } catch (err) {
    setStatus("Failed", "error");
    log("Failed to start daemon: " + err, "error");
    $btnHostStart.disabled = false;
  }
}

async function startGuestSession(code: string) {
  $btnGuestJoin.disabled = true;
  setStatus("Connecting…", "connecting");

  const serverOverride = $guestServer.value.trim();

  try {
    ws = await connectDaemon();
    ws.onmessage = (ev) => handleDaemonMsg(JSON.parse(ev.data));
    ws.onclose   = () => { log("Daemon connection closed"); resetUI(); };

    showTerminal(`Guest — Session ${code}`);
    $btnDisconnect.classList.remove("hidden");
    wireTerminal();

    ws.send(JSON.stringify({
      type:   "join",
      code,
      server: serverOverride || undefined,
    }));

    mode = "guest";
  } catch (err) {
    setStatus("Failed", "error");
    log("Failed to join: " + err, "error");
    $btnGuestJoin.disabled = false;
  }
}

function disconnect() {
  if (ws && ws.readyState === WebSocket.OPEN) {
    ws.send(JSON.stringify({ type: "disconnect" }));
    setTimeout(() => ws?.close(), 300);
  }
  ws = null;
  resetUI();
}

function resetUI() {
  mode = "idle";
  tunnelPublicURL = null;
  $btnHostStart.disabled = false;
  $btnGuestJoin.disabled = false;
  $btnDisconnect.classList.add("hidden");
  $codeDisplay.classList.add("hidden");
  $tunnelBadge.classList.add("hidden");
  $approvalPanel.classList.add("hidden");
  setStatus("Idle", "idle");
  setConnBadge(false);
  showSplash();
  term.reset();
  log("Session ended.");
}

// ─── Event listeners ────────────────────────────────────────────────────────

[$tabHost, $tabGuest].forEach((tab) => {
  tab.addEventListener("click", () => {
    const m = (tab as HTMLElement).dataset.mode as "host" | "guest";
    $tabHost.classList.toggle("active", m === "host");
    $tabGuest.classList.toggle("active", m === "guest");
    $panelHost.classList.toggle("hidden", m !== "host");
    $panelGuest.classList.toggle("hidden", m !== "guest");
    $panelHost.classList.toggle("active", m === "host");
    $panelGuest.classList.toggle("active", m === "guest");
  });
});

$btnHostStart.addEventListener("click", startHostSession);

$btnGuestJoin.addEventListener("click", () => {
  const code = $guestCode.value.trim();
  if (code.length !== 6 || !/^\d+$/.test(code)) {
    log("Invalid code — must be exactly 6 digits", "error");
    $guestCode.classList.add("shake");
    setTimeout(() => $guestCode.classList.remove("shake"), 500);
    return;
  }
  startGuestSession(code);
});

$guestCode.addEventListener("keydown", (e) => {
  if (e.key === "Enter") $btnGuestJoin.click();
});

$btnApprove.addEventListener("click", () => {
  ws?.send(JSON.stringify({ type: "approve" }));
  $approvalPanel.classList.add("hidden");
  log("Connection approved", "success");
});

$btnReject.addEventListener("click", () => {
  ws?.send(JSON.stringify({ type: "reject" }));
  $approvalPanel.classList.add("hidden");
  log("Connection rejected");
});

$btnDisconnect.addEventListener("click", disconnect);

// Copy session code
$sessionCode.addEventListener("click", () => {
  const code = $sessionCode.textContent?.trim() || "";
  if (code && code !== "------") {
    copyToClipboard(code).then(() => {
      $sessionCode.style.background = "rgba(124,106,255,0.2)";
      setTimeout(() => ($sessionCode.style.background = ""), 800);
      log("Code copied!", "success");
    });
  }
});

// Copy tunnel URL
$btnCopyTunnel.addEventListener("click", () => {
  if (tunnelPublicURL) copyToClipboard(tunnelPublicURL, $btnCopyTunnel);
});

window.addEventListener("resize", () => {
  if (!$termWrap.classList.contains("hidden")) fitAddon.fit();
});

window.addEventListener("DOMContentLoaded", () => {
  setStatus("Idle", "idle");
  log("TermShare ready.");
});
