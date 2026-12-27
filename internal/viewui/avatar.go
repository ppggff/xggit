package viewui

import (
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui"
	"xggit/internal/rowset"
)

// Avatars is the immutable presentation of author pictures. Images are keyed
// by lower-case email. A person without a picture falls back to a letter.
type Avatars struct {
	Show, Round bool
	Images      rowset.Lookup[ui.ImageSource]
	// Emails maps an author name to an address for rows that carry only a name.
	Emails rowset.Lookup[string]
	Colors [5]AvatarColor
}

// AvatarColor is one tint of the current theme and a letter readable on it.
type AvatarColor struct{ Text, Background ui.Color }

func avatarLetter(name string) string {
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return string(unicode.ToUpper(r))
		}
	}
	return "?"
}

func (a Avatars) color(name string) AvatarColor {
	hash := uint32(2166136261)
	for _, b := range []byte(strings.TrimSpace(name)) {
		hash = (hash ^ uint32(b)) * 16777619
	}
	return a.Colors[hash%uint32(len(a.Colors))]
}

// Draw adds the avatar as a decoration. The name beside it carries the label.
func (a Avatars) Draw(c *ui.Context, name, email string, size float32) {
	if !a.Show || strings.TrimSpace(name) == "" {
		return
	}
	if email == "" {
		email = a.Emails.Get(name)
	}
	radius := float32(3)
	if size >= 16 {
		radius = 4
	}
	if size >= 24 {
		radius = 6
	}
	if a.Round {
		radius = size / 2
	}
	// Capitals and CJK glyphs sit half a point below the center of their line.
	box := ui.Row(c.Key("avatar")).Size(size, size).Margin(1, 0, 0, 0).Shrink(0).Radius(radius).Clip().AlignItems(ui.Center).Justify(ui.Center).PassThrough()
	if image := a.Images.Get(strings.ToLower(strings.TrimSpace(email))); image != nil {
		box.Children(func() { ui.Image(c, image).Size(size, size).Fit(ui.Cover).Radius(radius).PassThrough() })
		return
	}
	color := a.color(name)
	box.Background(color.Background).Children(func() {
		ui.Text(c, avatarLetter(name)).FontSize(size * .62).Bold().TextColor(color.Text).SingleLine().PassThrough()
	})
}
