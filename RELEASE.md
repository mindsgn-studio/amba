# Releasing

Releases use `desktop-vX.Y.Z` tags on the `mindsgn-studio/amba`
repository. `mygo.json` `version` must be bumped and must match the tag.
The prepare job fails if the tag does not match `mygo.json`.

## Release flow

1. Bump `version` in `mygo.json` and add the matching section to
   `CHANGELOG.md`.
2. Merge to `main`, or push a `desktop-vX.Y.Z` tag by hand.
3. `.github/workflows/auto-release.yml` runs on every push to `main`. If
   the `mygo.json` version changed and the tag does not exist yet, it
   creates a published GitHub release with notes from `CHANGELOG.md`,
   pushes the tag and dispatches `release.yml` on that tag. A push with no
   version change is skipped with a notice in the workflow summary.
4. `release.yml` runs these jobs:
   - `test`: formatting, `go vet`, `mygo vet`, race tests and build.
   - `desktop-prepare`: checks the tag against `mygo.json`, extracts the
     release notes from `CHANGELOG.md` and creates the release if it is
     missing.
   - `desktop-build`: one job per OS on a native runner:
     - macOS: `darwin/arm64,darwin/amd64,darwin/universal`
     - Windows: `windows/amd64`
     - Linux: `linux/amd64` and `linux/arm64` (with
       `gcc-aarch64-linux-gnu`)
     Each job builds with `CGO_ENABLED=1 go tool mygo build` and uploads
     the installers and archives to the release.
   - `desktop-publish`: downloads the assets, writes `checksums.txt`,
     uploads it and publishes the release.

## Manual release

```sh
git tag -a desktop-vX.Y.Z -m "Release desktop-vX.Y.Z"
git push origin desktop-vX.Y.Z
```

The tag push starts `release.yml`. If a run fails, fix the cause and
re-run the workflow on the same tag from Actions → Release → Run workflow.

## Required repository secrets

- `MYGO_UPDATER_PRIVATE_KEY` — the update signing key from
  `go tool mygo keygen`; the matching public key is `updates.publicKey` in
  `mygo.json`, and `updates.github` is this repository. The build jobs fail
  without it, so update archives and `update-<target>.json` manifests are
  always signed. Never commit the private key.

Optional signing (unsigned builds are made when a secret is absent):

- macOS:
  - `MACOS_CERTIFICATE` — base64 of the Developer ID Application `.p12`
  - `MACOS_CERTIFICATE_PASSWORD`
  - `MACOS_SIGNING_IDENTITY` — e.g. `Developer ID Application: Name (TEAMID)`
  - `APPLE_ID`, `APPLE_TEAM_ID`, `APPLE_APP_PASSWORD` — notary credentials
- Windows:
  - `WINDOWS_CERTIFICATE` — base64 of the `.pfx`
  - `WINDOWS_CERTIFICATE_PASSWORD`

No secret values belong in the repository, `mygo.json` or workflow files.
CI writes certificates only to `$RUNNER_TEMP` and patches the runner's
checkout of `mygo.json` from environment variables.

## Before the first release

- Confirm the repository is `mindsgn-studio/amba`; the workflows and
  `origin` remote use that name.
- Build a signed macOS package and a signed Windows package and test them
  on real machines. These have not been run in this workspace.
- The update signing key is configured (`updates` in `mygo.json` plus the
  `MYGO_UPDATER_PRIVATE_KEY` secret); Amba has no in-app updater UI yet. See
  `BUILD.md`.

## GitHub setup

- `main` is protected. The checks `test` and `package linux/amd64` from
  `CI` must pass before a merge. Force pushes and branch deletion are
  blocked.
- `CI` runs on every push to every branch, on every pull request and by
  hand (`workflow_dispatch`). It runs `./scripts/test.sh`, then builds the
  `linux/amd64` package and keeps it as a workflow artifact for 14 days.
- `auto-release.yml` runs on every push to `main` and starts a release
  only when the `mygo.json` version changed and the tag does not exist.
- Required secret: `MYGO_UPDATER_PRIVATE_KEY`. Optional code-signing secrets
  are listed above.

## Local scripts

| Step | Command |
| --- | --- |
| Check the change | `./scripts/test.sh` |
| Build for this OS | `./scripts/build.sh` |
| Build release packages for this OS | `./scripts/build-release.sh` |
| Build from a local tag | `./scripts/release.sh desktop-vX.Y.Z` |
| Create the tag and GitHub release by hand | `./scripts/github-release.sh` |
| Install the macOS build | `./scripts/install-macos.sh` |

`build-release.sh` writes to `dist/release`. The version comes from
`mygo.json`. Because the speech engine uses cgo, each OS builds only its
own packages; use CI for all platforms. `github-release.sh --dry-run`
shows the plan without changing Git or GitHub.
