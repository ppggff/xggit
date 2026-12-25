// Package avatars finds the pictures shown beside authors and colors the letters
// that stand in for them.
package avatars

import (
	"github.com/egoist/mygo/ui"

	"xggit/internal/viewui"
)

// Colors tints the theme background with each graph color. The letter moves
// from that color toward black or white until it is readable.
func Colors(theme *ui.Theme, palette [5]ui.Color) (out [5]viewui.AvatarColor) {
	mix := func(from, to ui.Color, share float32) ui.Color {
		part := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*share + .5) }
		return ui.Color{R: part(from.R, to.R), G: part(from.G, to.G), B: part(from.B, to.B), A: 255}
	}
	for i, color := range palette {
		background := mix(theme.Background, color, .24)
		ink := ui.Hex("#000000")
		if white := ui.Hex("#ffffff"); viewui.Contrast(white, background) > viewui.Contrast(ink, background) {
			ink = white
		}
		text := color
		for share := float32(.1); viewui.Contrast(text, background) < 4.5 && share < 1.05; share += .1 {
			text = mix(color, ink, min(share, 1))
		}
		out[i] = viewui.AvatarColor{Text: text, Background: background}
	}
	return out
}
