# Building Amba

Amba is one Go module with a native MyGo desktop app. The speech engine
(`sherpa-onnx-go`) uses cgo, so set `CGO_ENABLED=1` and build each platform
on its own OS.

## Requirements

- Go 1.27.3 (from `go.mod`).
- A C compiler (gcc, clang or MSVC).
- For installers: NSIS and `osslsigncode` for Windows, Xcode command line
  tools for macOS bundles and DMGs.
- `ffmpeg` and `ffprobe` on `PATH` only to run transcription, not to build.

## Plain binary

```sh
CGO_ENABLED=1 go build -trimpath -o amba .
```

## Desktop packages

`mygo.json` defines the app: name `Amba`, slug `amba`, identifier
`phumzile.studio.amba`, version `0.2.4`, copyright and publisher
`Phumzile Studio`, license `AGPL-3.0-or-later`, and output folder `build`.
`resources/icon.png` is the icon, rendered from `resources/logo.svg`.
To change it, render `logo.svg` on a 1024x1024 transparent square and
overwrite `resources/icon.png`.

```sh
# Build linux/amd64 into ./build/linux-amd64
CGO_ENABLED=1 go tool mygo build -platform linux/amd64

# Build several targets of the current OS into ./build
CGO_ENABLED=1 go tool mygo build -platform "linux/amd64,linux/arm64"

# Write to another folder
CGO_ENABLED=1 go tool mygo build -platform linux/amd64 -o dist
```

The scripts wrap these commands. They set `CGO_ENABLED=1` and choose the
targets for the current OS:

```sh
./scripts/build.sh                          # build for this OS into ./build
./scripts/build-release.sh                 # test, then build into dist/release
./scripts/build-release.sh linux           # Linux packages only
```

`mygo build` writes each target to `<out>/<goos>-<goarch>/` and produces:

- macOS: `.app` bundle and `.dmg`.
- Windows: app files and `<slug>-setup-<version>-<arch>.exe` (NSIS).
- Linux: binary, `.desktop`, icons, `.deb`, tar.gz archive, `PKGBUILD`
  and `install.sh`.

## Cross-compilation

Because of cgo, build per OS:

- macOS: `darwin/arm64`, `darwin/amd64` and `darwin/universal` on a Mac.
- Windows: `windows/amd64` with MinGW gcc on Windows.
- Linux: `linux/amd64` natively; `linux/arm64` with
  `gcc-aarch64-linux-gnu` and `CC=aarch64-linux-gnu-gcc`.

`linux/armv7`, `windows/arm64` and macOS targets built on Linux are not
supported by the current speech engine setup.

## Updates

`mygo.json` has an `updates` section pointing at `mindsgn-studio/amba`
releases (`desktop-v` tags) and holding the update public key. When
`MYGO_UPDATER_PRIVATE_KEY` holds the matching private key from
`go tool mygo keygen` (in CI, the repository secret of the same name), each
build also produces a signed update archive and an `update-<target>.json`
manifest; a key that does not match `updates.publicKey` fails the build.
Amba has no in-app updater UI yet, so the signing and feed plumbing is in
place ahead of the updater itself.

## Local verification performed

`CGO_ENABLED=1 go tool mygo build -platform linux/amd64 -o /tmp/amba-build-check`
completed on linux/amd64 and produced the binary, `.deb`, tar.gz archive,
`install.sh`, `PKGBUILD`, icons and `.desktop` entry. macOS and Windows
packaging was not run locally.
