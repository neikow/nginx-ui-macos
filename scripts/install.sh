#!/usr/bin/env bash
# install.sh – Install Nginx UI macOS prerequisites
set -euo pipefail

echo "→ Checking Homebrew..."
if ! command -v brew &>/dev/null; then
  echo "Error: Homebrew not found. Install from https://brew.sh"
  exit 1
fi

echo "→ Installing nginx..."
brew install nginx 2>/dev/null || echo "  nginx already installed"

echo "→ Installing certbot and certbot-dns-ovh..."
brew install certbot 2>/dev/null || echo "  certbot already installed"
pip3 install certbot-dns-ovh 2>/dev/null || echo "  certbot-dns-ovh already installed"

echo "→ Done. Run NginxUI from the menu bar or launch:"
echo "   ./nginx-ui-macos-arm64"
