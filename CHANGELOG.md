# Changelog

All notable changes to Amba are documented here.

## [0.5.0] - 2027-01-02

### Added

- Splash screen at startup: the Amba logo sits in the center with a status
  line for the background work. Startup finds the audiobooks, downloads the
  speech model dependencies when they are missing (with progress), checks an
  update link and then fades out to the library. The update link is a mock
  link for now (`Config.UpdateURL`, default
  `https://updates.amba.example/amba/latest.json`); a failed dependency
  download or update check does not block the library.
- Splash tests with a fake dependency installer, fake update checker and the
  MyGo headless tester, plus tests for the HTTP update checker and version
  comparison.

## [0.4.0] - 2027-01-01

### Added

- Standalone LibriVox scraper (`cmd/librivox-scraper`): it reads the title
  browse pages through the site's JSON results endpoint, follows the on-page
  pagination, parses each book page and saves books, authors, genres,
  keywords, credits, links, chapters and audio URLs to SQLite. It does not
  download audio. Runs are resumable and support page ranges, a request delay,
  a book limit and refresh mode.
- SQLite store (`internal/librivox/store`) with a schema for books, authors,
  genres, keywords, readers, credits, chapters and links, plus parser, client,
  store and scraper tests that use saved fixtures and a local HTTP server.
- Scraper documentation in `docs/librivox-scraper.md`.

## [0.3.0] - 2027-01-01

### Added

- Update signing in releases: `release.yml` passes the
  `MYGO_UPDATER_PRIVATE_KEY` repository secret to every build, so each
  platform ships a signed update archive and an `update-<target>.json`
  manifest. The build fails without the key.
- The release workflows follow the same layout as Intunja: one
  `desktop-build` matrix entry per OS with a single build-and-upload step
  (`go tool mygo build -upload`), and `auto-release.yml` cuts the tag and
  release with `scripts/release-decide.sh`.

### Fixed

- `DEVELOPMENT.md` now tells you to set `CGO_ENABLED=1` for `go run .` and
  `go tool mygo dev`. MyGo uses `CGO_ENABLED=0` when the variable is not
  set, and the speech engine needs cgo.
- Removed the unused `i18n` entry from `mygo.json`. There is no `locales/`
  directory, and `mygo build` failed because it expected one.
- `mygo.json` `updates.github` pointed at `mindsgn-studio/intunja`; it now
  points at `mindsgn-studio/amba`, matching the update public key and the
  release repository.

## [0.2.4] - 2027-01-01

### Added

- Scripts for local checks (`scripts/test.sh`), builds (`scripts/build.sh`),
  release packages (`scripts/build-release.sh`), local tagged builds
  (`scripts/release.sh`), GitHub releases (`scripts/github-release.sh`),
  macOS install (`scripts/install-macos.sh`) and the release decision check
  with its tests.

### Changed

- CI runs `./scripts/test.sh` on every push and pull request, then builds
  the `linux/amd64` package.
- `main` requires the `test` and `package linux/amd64` checks before a
  merge. Force pushes and deletions are blocked.
- Docs describe the scripts and the GitHub checks.

## [0.2.3] - 2027-01-01

### Changed

- Expanded the agent guide with project facts, feature workflow,
  versioning, Go and UI rules, verification steps and repository rules.

## [0.2.2] - 2027-01-01

### Changed

- New app icon and logo from `resources/logo.svg`.

## [0.2.1] - 2027-01-01

### Added

- Project documentation: architecture, build, development, testing,
  release and contributing guides, a NOTICE file and the AGPL-3.0 license.
- CI workflow for formatting, vet, the MyGo native UI check, race tests,
  build and a Linux package artifact.
- Release workflow for `desktop-vX.Y.Z` tags: builds Linux, macOS and
  Windows packages on native runners and attaches them to the GitHub
  release.
- Auto-release workflow: a merge to `main` that bumps the `mygo.json`
  version creates the tag and release and starts the build.

### Changed

- `mygo.json` now records the publisher and the SPDX license.

## [0.2.0] - 2026-11-10

### Added

- Ebook drawer with sync review: each printed word is coloured green when
  it matches the narration and red when it has no reliable match; pages
  turn and open at the chapter being heard.
- EPUB removal from the drawer: an imported EPUB is forgotten, an EPUB
  beside the audiobook is recorded as detached so a new scan leaves it
  out, and importing it again clears the record.
- Reading progress, duration and speed saved per book and restored on
  open.

### Changed

- Fuzzy EPUB alignment with chapter-by-chapter acceptance and transcript
  fallback for rejected chapters.

## [0.1.0] - 2026-11-09

### Added

- First version of Amba, a native MyGo read-along desktop app: library
  scan of `audiobooks/`, loading, library and read-along screens, playback
  with position, seeking, speed and chapter navigation, and a follow
  switch.
- Local transcription with sherpa-onnx Whisper tiny.en, automatic model
  download, pause-based word timing estimates and a transcript cache.
- EPUB support: metadata, cover, chapters, sentences and words, matched
  to the narration by a monotonic alignment engine.
