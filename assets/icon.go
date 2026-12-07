// Package assets embeds application artwork for native runtimes.
package assets

import _ "embed"

//go:embed icon-flat-shadow.png
var IconPNG []byte
