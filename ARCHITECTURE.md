# Architecture

Amba is one Go module, `github.com/mindsgn-studio/amba`, with a single
native desktop app. There is no browser, WebView, JavaScript frontend or
frontend build step.

```
main.go ──▶ internal/app ──▶ internal/library ──▶ internal/epub
                 │                    └──────────▶ internal/store
                 ├──▶ internal/transcribe ──▶ internal/media
                 ├──▶ internal/readalong ────▶ internal/align
                 │                                    └──▶ internal/textutil
                 └──▶ internal/player
```

## Entry point

`main.go` is a composition root. It creates `app.App`, attaches the window
and starts it. It holds no logic of its own.

## Packages

| Package | Responsibility |
| --- | --- |
| `app` | Screens, routing, background preparation, reader state, the ebook drawer and progress saving. Playback sits behind an interface, so the reader is tested without audio hardware. |
| `library` | Finds books on disk, reads EPUB metadata and stores per-book progress. |
| `epub` | Reads EPUB metadata, cover, table of contents, reading order, sentences, words, offsets and plain text with the standard library and `x/net/html`. |
| `transcribe` | Whisper transcription through sherpa-onnx, model installation, audio conversion into chunks and the transcript cache. |
| `media` | Audio durations through `ffprobe`. |
| `player` | Plays a list of files as one timeline, with position, seeking, speed and track advance. |
| `readalong` | Builds timed content, evaluates chapter acceptance, persists alignment results, lays the printed book out for the drawer and falls back to the transcript. |
| `align` | Fuzzy monotonic alignment with multi-size anchors, word similarity, confidence scoring and local alignment. |
| `textutil` | Word normalisation shared by alignment and display. |
| `store` | Atomic JSON cache files. |

## Data flow

1. **Scan.** `library` finds each folder under `audiobooks/` as one book and
   orders its audio files naturally. An EPUB in the folder supplies the title,
   author, cover and text.
2. **Transcribe.** On first open, `transcribe` cuts the audio into 28-second
   mono 16 kHz WAV chunks with `ffmpeg`, recognises words with the Whisper
   tiny.en model and caches the timed words as JSON keyed by the audio files.
   When the model has no cross-attention outputs, a pause detector estimates
   word times.
3. **Align.** When an EPUB exists, `align` matches the printed words to the
   narration words monotonically. `readalong` accepts a chapter only when its
   confidence, coverage and quality pass the thresholds, and falls back to the
   transcript for rejected chapters.
4. **Display and play.** `app` keeps the active word, chapter and paragraph
   in sync with `player`. Playback is an interface, so the UI can be tested
   without audio hardware.
5. **Persist.** Progress, transcripts, alignments and EPUB records are
   written through `store` into the user cache directory.

Long work (scanning, transcription, alignment) runs off the main thread and
publishes results through `App.Update`. The reader never decodes audio
itself and the UI never parses books.

## Native UI only

The UI is built with MyGo's `ui` package. `resources/logo.svg` is the logo
source, and `resources/icon.png` (1024x1024, transparent) is the app icon
rendered from it. `mygo.json` describes the app for `mygo build`: name, slug, bundle
identifier, version, copyright, license and output folder.

## Dependencies

- `github.com/egoist/mygo` — window, native UI and packaging.
- `github.com/k2-fsa/sherpa-onnx-go/v2` — local speech recognition. This
  dependency uses cgo, so each platform builds on its own OS.
- `golang.org/x/net` — HTML parsing for EPUB.
