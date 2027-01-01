# Development

## Requirements

- Go 1.27.3. `go.mod` pins it and `GOTOOLCHAIN=auto` (the default)
  downloads it if your installed Go is older. CI uses `actions/setup-go`
  with `go-version-file: go.mod`.
- `ffmpeg` and `ffprobe` on `PATH` to run transcription.
- A C compiler: the speech engine (`sherpa-onnx-go`) uses cgo.
- For packaging: standard Linux archive tools on Ubuntu, NSIS for Windows
  installers, Xcode command line tools for macOS bundles and DMGs.
- No Node, Bun, npm, browser or JavaScript toolchain: the UI is MyGo
  native UI.

## First steps

```sh
go mod download
go tool mygo doctor     # checks the environment for packaging support
CGO_ENABLED=1 go run .  # run the app
```

The speech engine uses cgo. Set `CGO_ENABLED=1` for every run, because
`mygo dev` and `mygo build` use `CGO_ENABLED=0` when the variable is not set.

Run with live reload:

```sh
CGO_ENABLED=1 go tool mygo dev
```

## Code map

- `main.go`: composition root. Creates the app, attaches the window.
- `internal/app`: screens, routing, background preparation, reader state,
  ebook drawer, EPUB import and removal, progress saving.
- `internal/library`: scan, metadata and progress.
- `internal/epub`: EPUB parsing.
- `internal/transcribe`: speech recognition and transcript cache.
- `internal/media`: audio durations.
- `internal/player`: audio playback.
- `internal/readalong`: timed content, chapter acceptance, fallback.
- `internal/align`: word alignment engine.
- `internal/textutil`: word normalisation.
- `internal/store`: atomic JSON cache files.

## Scripts

| Script | Task |
| --- | --- |
| `scripts/test.sh` | Format, vet, MyGo vet, script tests, workflow checks, changelog check, race tests and build. |
| `scripts/build.sh` | Build the app for this OS with `mygo build`. Extra flags pass through. |
| `scripts/build-release.sh` | Run the tests, then build the release packages for this OS into `dist/release`. |
| `scripts/release.sh` | Check a `desktop-vX.Y.Z` tag against `mygo.json`, run the tests and build for this OS. |
| `scripts/github-release.sh` | Create the tag and GitHub release for the `mygo.json` version. |
| `scripts/install-macos.sh` | Install and open the built `Amba.app` on macOS. |
| `scripts/release-decide.sh` | Decide if a push to `main` should release. Used by the workflow. |
| `scripts/release-decide_test.sh` | Hermetic tests for `release-decide.sh`. |

`scripts/test.sh` uses bash, git and python3. Run the scripts from the
repository root, or from any folder: they find the root themselves.

## Conventions

- Format with `gofmt`; `go vet` and `go tool mygo vet` must pass.
- Keep tests hermetic: temporary directories and fakes. Never depend on
  the network, `ffmpeg` or the model.
- Keep the UI native to MyGo. Do not read a signal once in a view body;
  pass the signal or a function, or use `Show`/`For`.
- Bump `version` in `mygo.json` and add the matching `CHANGELOG.md`
  section for every change.
- Do not commit `build/`, `models/`, `audiobooks/`, `.mygo/`, keys or
  generated files.

## Alignment details

See [`docs/alignment.md`](docs/alignment.md) for the algorithm, confidence
formula and limits.
