#!/usr/bin/env bash
# Run the full local verification suite for Amba.
set -euo pipefail
cd "$(dirname "$0")/.."

# The speech engine uses cgo.
export CGO_ENABLED=1

echo "==> gofmt"
test -z "$(gofmt -l main.go internal)"

echo "==> go vet"
go vet ./...

echo "==> mygo vet (native UI)"
go tool mygo vet

echo "==> release decision shell tests"
./scripts/release-decide_test.sh

echo "==> auto-release workflow checks"
python3 - <<'PY'
import pathlib, re
auto = pathlib.Path(".github/workflows/auto-release.yml").read_text()
m = re.search(r"\n  tag:\n(.*?)(?=\n  [a-z-]+:\n|\Z)", auto, re.S)
assert m, "auto-release tag job not found"
job = m.group(1)
for needle in ("contents: write", "actions: write",
               'git config user.name "github-actions[bot]"',
               'git config user.email "41898282+github-actions[bot]@users.noreply.github.com"',
               'git push origin "$TAG"', "gh workflow run release.yml"):
    assert needle in job, f"auto-release tag job missing: {needle}"
rel = pathlib.Path(".github/workflows/release.yml").read_text()
assert "workflow_dispatch:" in rel, "release.yml must allow workflow_dispatch"
# Releases are created published, not drafts.
assert "--draft" not in job, "auto-release tag job must not create a draft release"
for line in rel.splitlines():
    if "release create" in line:
        assert "--draft" not in line, f"release.yml must not create draft releases: {line}"
# Publishing a published-from-start release still runs checksums; its gh
# calls need an explicit repo (the job has no checkout to infer it from).
pub = re.search(r"\n  desktop-publish:\n(.*?)(?=\n  [a-z-]+:\n|\Z)", rel, re.S)
assert pub and "GH_REPO:" in pub.group(1), "desktop-publish must set GH_REPO for gh release commands"
# A published release creation already creates the tag ref; only push a
# tag that is still missing.
assert 'ls-remote --exit-code --tags origin' in job, "tag push must skip an already-existing tag"
# The speech engine uses cgo, so each OS builds its own targets on its own
# runner. Check that all supported targets are built.
for needle in ('darwin/arm64,darwin/amd64,darwin/universal',
               'windows/amd64', 'linux/amd64', 'linux/arm64',
               'aarch64-linux-gnu-gcc'):
    assert needle in rel, f"release.yml missing supported target: {needle}"
# Update signing: the public key and its repository live in mygo.json, always
# this repository; the private key is a repo secret passed to every build so
# mygo build signs the update archives, and the per-target update manifests
# must be among the uploaded release assets.
import json as _json
_updates = _json.load(open("mygo.json")).get("updates", {})
assert _updates.get("github") == "mindsgn-studio/amba", \
    f"mygo.json updates.github must be mindsgn-studio/amba, got {_updates.get('github')!r}"
assert _updates.get("publicKey"), "mygo.json updates.publicKey is not set"
n_keys = rel.count("secrets.MYGO_UPDATER_PRIVATE_KEY")
assert n_keys >= 3, f"release.yml must pass MYGO_UPDATER_PRIVATE_KEY to the builds (found {n_keys})"
assert "-name 'update-*.json'" in rel, "release.yml upload must include update-<target>.json manifests"
print("auto-release workflow checks passed")
PY

echo "==> changelog checks"
python3 - <<'PY'
import json, pathlib
version = json.load(open("mygo.json"))["version"]
text = pathlib.Path("CHANGELOG.md").read_text()
assert f"## [{version}]" in text, f"CHANGELOG.md has no section for {version}"
print(f"CHANGELOG.md has a section for {version}")
PY

echo "==> tests with race detector"
go test -race ./...

echo "==> build"
go build ./...

echo "==> all checks passed"
