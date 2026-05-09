#!/bin/bash
# install-deps.sh — Install Tauri Linux prerequisites + cloudflared
# Run once with: sudo bash scripts/install-deps.sh

set -e
echo "🔧 Installing Tauri Linux prerequisites..."

apt-get update -qq

apt-get install -y \
  libwebkit2gtk-4.1-dev \
  libsoup-3.0-dev \
  libjavascriptcoregtk-4.1-dev \
  librsvg2-dev \
  libssl-dev \
  libgtk-3-dev \
  build-essential \
  curl \
  wget \
  file \
  libayatana-appindicator3-dev

echo "✅ Tauri prerequisites installed!"

# Install cloudflared (Cloudflare Tunnel CLI)
echo ""
echo "🌐 Installing cloudflared..."
ARCH=$(dpkg --print-architecture)
CF_URL="https://github.com/cloudflare/cloudflared/releases/latest/download/cloudflared-linux-${ARCH}.deb"
wget -q -O /tmp/cloudflared.deb "$CF_URL"
dpkg -i /tmp/cloudflared.deb
rm /tmp/cloudflared.deb
echo "✅ cloudflared installed: $(cloudflared --version)"

echo ""
echo "All done! Now run from termshare-tauri/:"
echo "  npm install"
echo "  npm run tauri dev"
