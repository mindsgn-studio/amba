# Agent Guide — Amba

This file tells coding agents how to work in this repository. Follow it for
every change.

## Core rules

- Always build code cleanly, modularly, and with proper architecture and
  separation of concerns. Never simply bolt on a feature because I asked for
  it. If you cannot find an easy way to build it naturally, and you would
  recommend a refactor to make the whole thing cleanly, stop your work ahead
  of time and say so.
- Always update the app version in `./mygo.json`.
- Follow the color scheme in the "App color scheme" section below.

## Project facts

- Amba is a native desktop app for reading EPUB books while you listen to
  the audiobook. It is pure Go.
- Desktop UI: MyGo (`github.com/egoist/mygo/ui`). No HTML, CSS, JavaScript,
  WebView, Electron, Tauri or React. No frontend build step.
- One Go module: `github.com/mindsgn-studio/amba`, Go 1.27.3 pinned in
  `go.mod`. `main.go` is the composition root and holds no logic.
- Key packages: `internal/app` (screens, reader state, ebook drawer),
  `internal/library` (book scan, metadata, progress), `internal/epub` (EPUB
  parsing), `internal/transcribe` (Whisper through sherpa-onnx, chunking,
  transcript cache), `internal/media` (audio duration through `ffprobe`),
  `internal/player` (playlist timeline), `internal/readalong` (timed content,
  chapter acceptance, drawer layout, transcript fallback), `internal/align`
  (fuzzy monotonic alignment), `internal/textutil` (word normalisation),
  `internal/store` (atomic JSON cache files).
- Keep dependencies one-way: `main → app → library → epub` and
  `app → readalong → align → textutil`. The reader never decodes audio
  itself, and the UI never parses books.
- `github.com/k2-fsa/sherpa-onnx-go/v2` uses cgo. Set `CGO_ENABLED=1` for
  builds and tests. Each platform builds on its own OS.
- Icon source of truth is `resources/logo.svg`. MyGo needs PNG icons, so
  `resources/icon.png` (1024×1024, transparent) is rendered from the SVG.
  Re-render it when the SVG changes.

## Feature workflow (required for every feature)

Do these steps in order:

1. `git checkout main && git pull origin main`
2. Create a feature branch: `git checkout -b feat/<short-name>`
3. Write unit tests first. Make sure they fail for the missing feature.
4. Write tests for the user path (for the desktop UI, drive the headless
   MyGo tester `ui.NewTester`; for packages, use temp directories, fake
   players and small fixtures).
5. Implement the feature.
6. Update `CHANGELOG.md`: add a `## [X.Y.Z] - YYYY-MM-DD` section for the
   version this change will bump to, with `Added` and/or `Fixed` bullets
   describing the change (see Versioning). The release workflow reads
   release notes from this section.
7. Run the tests until they pass.
8. Bump the version in `mygo.json` as described under Versioning.
9. Commit with a clear message, then push the branch.

Never skip or weaken tests to make them pass. Never depend on the internet,
`ffmpeg`, the Whisper model, audio hardware or real user data in tests.

## Versioning (required for every fix and feature)

Update `mygo.json` `version` and `CHANGELOG.md` for every fix or feature
before committing. Use Semantic Versioning (`MAJOR.MINOR.PATCH`):

- Fix, correction or internal maintenance: increment `PATCH` (`1.0.0` →
  `1.0.1`).
- New feature or user-visible capability: increment `MINOR` and reset `PATCH`
  to zero (`1.0.1` → `1.1.0`).
- Breaking change: increment `MAJOR` and reset `MINOR` and `PATCH` to zero
  (`1.1.0` → `2.0.0`).

Every version bump must ship with a matching `CHANGELOG.md` section headed
`## [X.Y.Z] - YYYY-MM-DD` (the new version, today's date) containing
`Added` and/or `Fixed` bullets for the change, in the same commit as the
bump. The release workflow takes the release notes from this section.

`main.go` holds no version string. MyGo supplies the packaged version from
`mygo.json` or the release tag. Release tags must be `desktop-vX.Y.Z` and
match `mygo.json` `version` exactly. Include the version bump in the same
commit as the change.

## Go best practices

- Format with `gofmt`; `go vet ./...` and `go tool mygo vet` must pass.
- Prefer small, focused packages and functions. Keep dependencies one-way
  (see Project facts).
- Return errors to the caller; wrap them with context
  (`fmt.Errorf("...: %w", err)`). Do not panic on user input or I/O errors.
- Handle every error. Log or show user-facing messages where appropriate.
- Use `context` for cancellation and timeouts on long operations.
- Make concurrency explicit. Share state only with mutexes, channels or
  atomics. Avoid holding locks across I/O or UI updates. Run long work in
  goroutines and post UI updates back to the UI thread (`App.Update`).
- Keep tests hermetic: `t.TempDir()`, fake players, fake fixtures, no
  network. Run tests with `-race`.
- Use meaningful names. Add doc comments on exported identifiers.
- Avoid unnecessary allocations in hot paths. Reuse slices and buffers where
  it helps.
- Keep functions testable: put audio and file access behind interfaces and
  keep pure logic in helpers.
- Do not add a dependency unless the project already uses it or the feature
  clearly needs it.

## UI/UX best practices

### Visual hierarchy

- Make the primary action obvious. Use one primary button per area.
- Group related controls. Use clear headings, spacing and dividers.
- Use the color tokens below. Do not hard-code colors in views.
- Keep text readable: body text 13–15 px, headings 17–20 px, muted text only
  for secondary information.

### Desktop layout

- Use a persistent sidebar for navigation (library and reader).
- Use a top toolbar for contextual actions.
- Use tables and split views when appropriate.
- Support keyboard shortcuts.
- Support drag-and-drop where it makes sense.
- Avoid excessively large buttons and unnecessary whitespace.
- Make good use of available screen space.

### Window sizes

Support these sizes:

| Size | Layout |
|---|---|
| 1280 × 720 | minimum practical working layout |
| 1440 × 900 | comfortable desktop layout |
| 1920 × 1080 | expanded layout |
| Ultrawide | additional columns and workspace |

### Navigation and interaction

Support both mouse and keyboard.

| Feature | Best practice |
|---|---|
| Navigation | Persistent sidebar |
| Search | Global search shortcut |
| Save | Cmd/Ctrl + S |
| Close dialog | Esc |
| New item | Cmd/Ctrl + N |
| Delete | Confirmation for destructive actions |
| Context menu | Right-click support |
| Selection | Keyboard and mouse |
| Forms | Logical tab order |

On macOS use Cmd. On Windows and Linux use Ctrl.

Also consider:

- Resizable panes.
- Remembering window dimensions.
- Remembering the last opened book.
- Native file pickers (EPUB import).
- Native notifications.

### Native desktop experience

| Feature | Current rule |
|---|---|
| Window controls | Native minimize, maximize, close |
| File access | Native file dialogs |
| Clipboard | System clipboard integration |
| Notifications | Native OS notifications |
| Updates | No in-app updater. Releases are made from tags (`desktop-vX.Y.Z`). |
| Menus | Keep actions reachable from the UI and keyboard |
| System tray | Not used. Keep one window. |
| Startup | User-controlled launch at login, if added |
| Multi-monitor | Remember window placement |

Add an updater, tray or deep links only as an explicit, tested feature.

### Performance

- Fast initial startup.
- Avoid blocking the main or UI thread.
- Lazy-load expensive features. Transcription and alignment run off the
  main thread.
- Paginate large datasets.
- Use virtualized lists for large tables and long books.
- Process large files in background workers.
- Avoid unnecessary polling.
- Monitor memory leaks.
- Cache expensive computations appropriately. Transcripts and alignments
  stay in the cache.

### Accessibility

- Keyboard navigation throughout the application.
- Visible focus indicators.
- Screen-reader labels on controls, images and lists.
- Proper text contrast.
- Scalable typography.
- Reduced-motion support.
- Meaningful error messages.
- Never rely on color alone.

### Application states

Every screen and feature must handle more than the success state:

| State | When | Example message |
|---|---|---|
| Loading | Work is in progress | Loading your books... |
| Empty | There is nothing yet | No books found. Add a folder to `audiobooks/`. |
| Error | Work failed | Something went wrong. Try again. |
| Success | Work completed | Your progress has been saved. |

Also handle:

- Unsaved changes.
- Offline mode.
- Permission denied.
- Partial failure (for example, a chapter that falls back to the transcript).
- Background processing.
- Interrupted operations (for example, a closed app during transcription).

## App color scheme

Use these tokens for all app UI in light and dark mode. Do not add other
colors without updating this table.

| Token | Light | Dark |
| --- | --- | --- |
| Background | #F7F5F0 | #17171D |
| Surface | #FFFFFF | #22222B |
| Text | #25272D | #F1EFEA |
| Muted | #777780 | #9998A5 |
| Primary | #8172C5 | #A394ED |
| Highlight | #E9B65C | #DDAE55 |
| Border | #E5E0D7 | #373641 |

Keep the logo readable on the surface behind it.

## Verification

Run the smallest check that covers the change, then the full local check
before a commit when the change is not trivial:

```sh
./scripts/test.sh
```

It sets `CGO_ENABLED=1` and runs `gofmt`, `go vet ./...`, `go tool mygo
vet`, `./scripts/release-decide_test.sh`, workflow checks, the changelog
check, `go test -race ./...` and `go build ./...`. CI runs the same script
on every push and pull request. `main` requires the `test` and
`package linux/amd64` checks before a merge.

For UI changes, verify layout with headless MyGo tester tests
(`ui.NewTester`) in `internal/app`. Native window, playback, transcription,
packaging and installer behavior need a real machine and a packaged build.
State clearly what you could not verify.

## Git and repository rules

- Never commit keys, certificates, passwords, `audiobooks/`, `models/`,
  `.mygo/`, `build/`, `.mygo-keys/`, `/dist/` or user data.
- Keep commits focused on one feature or fix.
- Do not push to `main` directly during feature work; push the feature
  branch.
- Do not add generated build output.
- Keep the desktop UI native to MyGo and keep package boundaries clean.
