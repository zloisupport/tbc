#!/usr/bin/env bash
# Builds tbc (CLI) and/or tbc-gui (GUI).
#   ./build_linux.sh        # both
#   ./build_linux.sh cli
#   ./build_linux.sh gui

set -e

cd "$(dirname "$0")"

target="${1:-all}"

case "$target" in
  all|cli|gui) ;;
  *) echo "usage: $0 [all|cli|gui]" >&2; exit 2 ;;
esac

if [ "$target" = "all" ] || [ "$target" = "cli" ]; then
  # The CLI does not link Fyne, so it builds without a C toolchain.
  echo "==> Building CLI (tbc)..."
  CGO_ENABLED=0 go build -ldflags="-s -w" -o tbc ./cmd/tbc
  echo "Output: $(pwd)/tbc"
fi

if [ "$target" = "all" ] || [ "$target" = "gui" ]; then
  # Fyne needs cgo and the OpenGL/X11 headers
  # (Debian/Ubuntu: gcc libgl1-mesa-dev xorg-dev).
  echo "==> Building GUI (tbc-gui)..."
  CGO_ENABLED=1 go build -ldflags="-s -w" -o tbc-gui ./cmd/tbc-gui
  echo "Output: $(pwd)/tbc-gui"
fi

echo "==> Build completed!"
