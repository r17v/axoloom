#!/bin/sh
# Axoloom POSIX Installer (macOS, Linux, Android Termux)
set -eu

REPO="r17v/axoloom"
INSTALL_DIR="${AXOLOOM_INSTALL_DIR:-$HOME/.local/bin}"

OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
ARCH="$(uname -m)"

case "$ARCH" in
  x86_64|amd64) ARCH="amd64" ;;
  arm64|aarch64) ARCH="arm64" ;;
  *)
    echo "Unsupported architecture: $ARCH" >&2
    exit 1
    ;;
esac

case "$OS" in
  darwin) PLATFORM="darwin-$ARCH" ;;
  linux*) PLATFORM="linux-$ARCH" ;;
  *)
    echo "Unsupported OS: $OS (on Windows, download axoloom-windows-amd64.exe from GitHub Releases)" >&2
    exit 1
    ;;
esac

mkdir -p "$INSTALL_DIR"
BIN_NAME="axoloom-$PLATFORM"
DOWNLOAD_URL="https://github.com/$REPO/releases/latest/download/$BIN_NAME"
TMP_BIN="$(mktemp)"
trap 'rm -f "$TMP_BIN"' EXIT

echo "==> Downloading Axoloom ($PLATFORM) from $DOWNLOAD_URL ..."
if curl -fsSL "$DOWNLOAD_URL" -o "$TMP_BIN" 2>/dev/null; then
  chmod +x "$TMP_BIN"
  mv "$TMP_BIN" "$INSTALL_DIR/axoloom"
  echo "==> Installed axoloom to $INSTALL_DIR/axoloom"
elif command -v go >/dev/null 2>&1; then
  echo "==> Release binary not published yet; building from source via Go ..."
  GOBIN="$INSTALL_DIR" CGO_ENABLED=0 go install "github.com/$REPO/cmd/axoloom@latest"
  echo "==> Built and installed axoloom to $INSTALL_DIR/axoloom"
else
  echo "ERROR: Could not download binary from $DOWNLOAD_URL and Go is not installed." >&2
  exit 1
fi

case ":$PATH:" in
  *":$INSTALL_DIR:"*) ;;
  *) echo "NOTE: Add $INSTALL_DIR to your PATH: export PATH=\"$INSTALL_DIR:\$PATH\"" ;;
esac

"$INSTALL_DIR/axoloom" version
