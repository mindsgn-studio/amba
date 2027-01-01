#!/usr/bin/env bash
# Build the native Amba desktop app for this computer's OS. Extra flags go to
# `mygo build`.
#   ./scripts/build.sh                         # all targets for this OS
#   ./scripts/build.sh -platform linux/amd64   # one target
#   ./scripts/build.sh -skip-dmg               # local build without a DMG
#
# The speech engine uses cgo, so each OS builds its own targets:
#   macOS:   darwin/arm64,darwin/amd64,darwin/universal
#   Windows: windows/amd64
#   Linux:   linux/amd64 (and linux/arm64 if aarch64-linux-gnu-gcc is found)
set -euo pipefail
cd "$(dirname "$0")/.."

export CGO_ENABLED=1

case "$(uname -s)" in
  Darwin) PLATFORMS="darwin/arm64,darwin/amd64,darwin/universal" ;;
  Linux) PLATFORMS="linux/amd64"
    if command -v aarch64-linux-gnu-gcc >/dev/null 2>&1; then
      PLATFORMS="linux/amd64,linux/arm64"
    fi
    ;;
  MINGW*|MSYS*|CYGWIN*) PLATFORMS="windows/amd64" ;;
  *)
    echo "error: unsupported OS $(uname -s). Build on macOS, Windows or Linux." >&2
    exit 1
    ;;
esac

if [[ "${1:-}" == "-platform" ]]; then
  PLATFORMS="$2"
  shift 2
fi
if [[ "${1:-}" == "-platform="* ]]; then
  PLATFORMS="${1#-platform=}"
  shift
fi

exec go tool mygo build -platform "${PLATFORMS}" "$@"
