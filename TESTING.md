# Testing

Tests are hermetic: temporary directories and fakes. No test uses the
network, `ffmpeg` or the Whisper model.

## Run

The full suite is one script:

```sh
./scripts/test.sh
```

It sets `CGO_ENABLED=1` and runs:

```sh
gofmt -l main.go internal   # must print nothing
go vet ./...
go tool mygo vet            # native UI check
./scripts/release-decide_test.sh
go test -race ./...
go build ./...
```

It also checks that the release workflows are in the expected shape and
that `CHANGELOG.md` has a section for the `mygo.json` version.
`scripts/release-decide_test.sh` runs alone with a throwaway git repo and
a local bare remote; it needs no network. CI runs `./scripts/test.sh` on
every push and pull request.

Single packages:

```sh
go test ./internal/align -count=1 -v
go test ./internal/readalong -count=1 -v
go test ./internal/app -count=1 -v
go test ./internal/transcribe -count=1 -v
```

## What is covered

- `internal/align` — anchors, word similarity, local DP alignment and
  confidence scoring.
- `internal/epub` — metadata, table of contents, reading order, sentences,
  words and offsets.
- `internal/readalong` — timed content, chapter acceptance, transcript
  fallback, drawer layout and end-to-end scenarios.
- `internal/library` — book scan, natural ordering, metadata and progress.
- `internal/player` — playlist order, seek, speed and track advance.
- `internal/transcribe` — chunking, VAD estimation and transcript caching.
- `internal/store` — atomic JSON cache files.
- `internal/textutil` — word normalisation.
- `internal/app` — screens, background loading, reader state, ebook drawer,
  EPUB import and removal, and progress saving with a fake player.

## Not covered by automated tests

- Real audio playback through the system audio device.
- Real transcription with `ffmpeg` and the Whisper model.
- Native window, drawing and input behaviour on real desktops.
- Packaged installers for macOS, Windows and Linux.

Check these on a real machine before a release.
