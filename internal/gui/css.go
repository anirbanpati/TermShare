package gui

// AppCSS is the GTK CSS for the entire TermShare application.
// Inspired by skyping.app: dark background, clean mono typography, minimal chrome.
const AppCSS = `
* {
    font-family: "Inter", "SF Pro Display", "Segoe UI", sans-serif;
    -gtk-dpi: 96;
}

window.termshare-window {
    background-color: #0c0c0f;
}

/* ── Header bar ──────────────────────────────────────────────── */
headerbar {
    background-color: #0c0c0f;
    border-bottom: 1px solid #1e1e2a;
    color: #e2e8f0;
    min-height: 48px;
    padding: 0 12px;
    box-shadow: none;
}
headerbar .title {
    font-size: 13px;
    font-weight: 600;
    color: #e2e8f0;
    letter-spacing: 0.02em;
}
headerbar .subtitle {
    font-size: 11px;
    color: #4a5568;
}
headerbar button {
    background: transparent;
    border: 1px solid #1e1e2a;
    border-radius: 6px;
    color: #718096;
    padding: 3px 10px;
    font-size: 12px;
    min-height: 0;
    box-shadow: none;
}
headerbar button:hover {
    background-color: #1a1a24;
    color: #e2e8f0;
    border-color: #2d3748;
}

/* ── Home screen ─────────────────────────────────────────────── */
.home-root {
    background-color: #0c0c0f;
}

.home-hero-title {
    font-size: 38px;
    font-weight: 700;
    color: #f7fafc;
    letter-spacing: -0.03em;
}

.home-hero-sub {
    font-size: 15px;
    color: #718096;
    letter-spacing: 0.01em;
}

.home-divider {
    background-color: #1e1e2a;
    min-height: 1px;
}

/* Primary action button (Host) */
.btn-primary {
    background-color: #f7fafc;
    color: #0c0c0f;
    border: none;
    border-radius: 8px;
    font-size: 14px;
    font-weight: 600;
    padding: 12px 28px;
    min-width: 180px;
    box-shadow: none;
    letter-spacing: 0.01em;
}
.btn-primary:hover {
    background-color: #edf2f7;
}
.btn-primary:active {
    background-color: #e2e8f0;
}

/* Secondary action button (Join) */
.btn-secondary {
    background-color: transparent;
    color: #e2e8f0;
    border: 1px solid #2d3748;
    border-radius: 8px;
    font-size: 14px;
    font-weight: 500;
    padding: 12px 28px;
    min-width: 180px;
    box-shadow: none;
}
.btn-secondary:hover {
    background-color: #1a1a24;
    border-color: #4a5568;
}

/* Terminal preview block on home screen */
.terminal-preview {
    background-color: #111118;
    border: 1px solid #1e1e2a;
    border-radius: 10px;
    padding: 20px 24px;
}
.terminal-preview-dot-bar {
    background-color: #111118;
}
.dot-red   { background-color: #fc5c65; border-radius: 50%; }
.dot-yellow{ background-color: #f9ca24; border-radius: 50%; }
.dot-green { background-color: #26de81; border-radius: 50%; }

.terminal-preview-text {
    font-family: "JetBrains Mono", "Fira Code", "Cascadia Code", "Courier New", monospace;
    font-size: 12px;
    color: #a0aec0;
    background: transparent;
}
.terminal-preview-text .prompt { color: #68d391; }
.terminal-preview-text .code   { color: #f6e05e; font-weight: bold; }
.terminal-preview-text .dim    { color: #4a5568; }

/* ── Code entry (join flow) ──────────────────────────────────── */
.code-entry {
    font-family: "JetBrains Mono", "Fira Code", monospace;
    font-size: 28px;
    font-weight: 700;
    letter-spacing: 6px;
    color: #f7fafc;
    background-color: #111118;
    border: 1px solid #2d3748;
    border-radius: 8px;
    padding: 14px 24px;
    caret-color: #68d391;
}
.code-entry:focus {
    border-color: #68d391;
    box-shadow: 0 0 0 2px rgba(104,211,145,0.15);
}

/* ── Session / host screen ───────────────────────────────────── */
.session-root {
    background-color: #0c0c0f;
}

.session-code-label {
    font-size: 11px;
    font-weight: 600;
    letter-spacing: 0.12em;
    color: #4a5568;
    text-transform: uppercase;
}

.session-code-value {
    font-family: "JetBrains Mono", "Fira Code", monospace;
    font-size: 44px;
    font-weight: 700;
    letter-spacing: 10px;
    color: #f7fafc;
}

.status-dot-waiting {
    background-color: #f6e05e;
    border-radius: 50%;
    min-width: 8px;
    min-height: 8px;
}
.status-dot-connected {
    background-color: #68d391;
    border-radius: 50%;
    min-width: 8px;
    min-height: 8px;
}
.status-dot-error {
    background-color: #fc5c65;
    border-radius: 50%;
    min-width: 8px;
    min-height: 8px;
}

.status-text {
    font-size: 12px;
    color: #718096;
}
.status-text.connected {
    color: #68d391;
}

.copy-btn {
    background-color: #1a1a24;
    color: #a0aec0;
    border: 1px solid #2d3748;
    border-radius: 6px;
    font-size: 12px;
    padding: 4px 12px;
    box-shadow: none;
}
.copy-btn:hover {
    background-color: #22222e;
    color: #e2e8f0;
}

/* ── Terminal widget area ────────────────────────────────────── */
.term-scrolled {
    background-color: #0a0a0d;
    border: 1px solid #1e1e2a;
    border-radius: 0;
}

.term-textview {
    font-family: "JetBrains Mono", "Fira Code", "Cascadia Code", monospace;
    font-size: 13px;
    background-color: #0a0a0d;
    color: #e2e8f0;
    padding: 10px;
    caret-color: #68d391;
}
.term-textview text {
    background-color: #0a0a0d;
    color: #e2e8f0;
}

/* ── Status bar ─────────────────────────────────────────────── */
.statusbar {
    background-color: #0a0a0f;
    border-top: 1px solid #1e1e2a;
    padding: 4px 14px;
    min-height: 24px;
}
.statusbar-label {
    font-size: 11px;
    color: #4a5568;
}
.statusbar-label.ok {
    color: #68d391;
}
.statusbar-label.warn {
    color: #f6e05e;
}

/* ── Spinner ─────────────────────────────────────────────────── */
spinner {
    color: #68d391;
}

/* ── Section label ───────────────────────────────────────────── */
.section-label {
    font-size: 11px;
    font-weight: 600;
    letter-spacing: 0.1em;
    color: #4a5568;
    text-transform: uppercase;
}
`
