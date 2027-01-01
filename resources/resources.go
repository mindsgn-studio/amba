// Package resources embeds the app's visual assets.
package resources

import _ "embed"

// Logo is the Amba logo from resources/logo.svg.
//
//go:embed logo.svg
var Logo []byte

// Icon is the app icon from resources/icon.png.
//
//go:embed icon.png
var Icon []byte
