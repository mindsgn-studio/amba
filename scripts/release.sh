#!/usr/bin/env bash
# Prepare a local Amba build for this computer's OS from a tag such as
# desktop-v1.0.0. The tag name must match mygo.json version. CI publishes the same build for every platform through
# .github/workflows/release.yml.
set -euo pipefail
cd "$(dirname "$0")/.."

if [[ $# -lt 1 ]]; then
  echo "usage: $0 <desktop-vX.Y.Z> [extra mygo build flags]" >&2
  exit 2
fi
TAG="$1"; shift
if [[ "$TAG" != desktop-v* ]]; then
  echo "error: desktop tags must look like desktop-vX.Y.Z (got $TAG)" >&2
  exit 2
fi
VERSION="${TAG#desktop-v}"
CONFIG_VERSION="$(python3 -c 'import json; print(json.load(open("mygo.json"))["version"])')"
if [[ "$VERSION" != "$CONFIG_VERSION" ]]; then
  echo "error: tag version $VERSION does not match mygo.json version $CONFIG_VERSION" >&2
  exit 1
fi

./scripts/test.sh
exec ./scripts/build.sh "$@"
