#!/usr/bin/env bash
# Build Amba release packages for this computer's OS.
#   ./scripts/build-release.sh                 # this OS, version from mygo.json
#   ./scripts/build-release.sh macos           # macOS only (.app and .dmg)
#   ./scripts/build-release.sh windows         # Windows installer
#   ./scripts/build-release.sh linux           # Linux packages and archives
# Set SKIP_TESTS=1 to skip the test suite before building.
#
# The version comes from mygo.json; bump it there (and in CHANGELOG.md)
# before building. The speech engine uses cgo, so each OS builds only its
# own packages. Release builds for all platforms run in CI
# (see .github/workflows/release.yml).
set -euo pipefail
cd "$(dirname "$0")/.."

TARGET="${1:-all}"
VERSION="$(python3 -c 'import json; print(json.load(open("mygo.json"))["version"])')"

case "$(uname -s)" in
  Darwin) HOST="macos" ;;
  Linux) HOST="linux" ;;
  MINGW*|MSYS*|CYGWIN*) HOST="windows" ;;
  *)
    echo "error: unsupported OS $(uname -s). Build on macOS, Windows or Linux." >&2
    exit 1
    ;;
esac

case "$TARGET" in
  all) PLATFORMS="" ;;
  macos|darwin|mac) PLATFORMS="darwin" ;;
  windows|win) PLATFORMS="windows" ;;
  linux) PLATFORMS="linux" ;;
  *)
    echo "usage: $0 [all|macos|windows|linux]" >&2
    exit 2
    ;;
esac

if [[ -n "$PLATFORMS" && "$PLATFORMS" != "$HOST" ]]; then
  echo "error: cannot build $PLATFORMS packages on $HOST; build on that OS or let CI do it." >&2
  exit 1
fi

if [[ "${SKIP_TESTS:-0}" != "1" ]]; then
  ./scripts/test.sh
fi

OUT="${OUT:-dist/release}"
echo "==> building $HOST packages (version $VERSION) into $OUT"
./scripts/build.sh -o "$OUT"

echo "==> done. Packages are in $OUT:"
find "$OUT" -maxdepth 2 -type f \( -name "*.dmg" -o -name "*.exe" -o -name "*.deb" -o -name "*.rpm" -o -name "*.tar.gz" -o -name "PKGBUILD" \) -print 2>/dev/null | sort
