package viewui

import (
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui"
)

// Avatars is the immutable presentation of author pictures. Images are keyed
// by lower-case email. A person without a picture falls back to a letter.
type Avatars struct {
	Show, Round bool
	Images      map[string]ui.ImageSource
	// Emails maps an author name to an address for rows that carry only a name.
	Emails map[string]string
}

// White text keeps a contrast of at least 4.5 on every color here.
var avatarColors = []ui.Color{
	ui.RGB(0x2f, 0x5f, 0x8f), ui.RGB(0x7a, 0x4a, 0x86), ui.RGB(0x2f, 0x6b, 0x4a), ui.RGB(0x8a, 0x53, 0x20),
	ui.RGB(0x8a, 0x3f, 0x4a), ui.RGB(0x3f, 0x65, 0x70), ui.RGB(0x5a, 0x54, 0x9a), ui.RGB(0x66, 0x62, 0x2a),
}

func avatarLetter(name string) string {
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return string(unicode.ToUpper(r))
		}
	}
	return "?"
}

func avatarColor(name string) ui.Color {
	hash := uint32(2166136261)
	for _, b := range []byte(strings.TrimSpace(name)) {
		hash = (hash ^ uint32(b)) * 16777619
	}
	return avatarColors[hash%uint32(len(avatarColors))]
}

// Draw adds the avatar as a decoration. The name beside it carries the label.
func (a Avatars) Draw(c *ui.Context, name, email string, size float32) {
	if !a.Show || strings.TrimSpace(name) == "" {
		return
	}
	if email == "" {
		email = a.Emails[name]
	}
	radius := float32(3)
	if size >= 16 {
		radius = 4
	}
	if a.Round {
		radius = size / 2
	}
	box := ui.Row(c.Key("avatar")).Size(size, size).Shrink(0).Radius(radius).Clip().AlignItems(ui.Center).Justify(ui.Center).PassThrough()
	if image := a.Images[strings.ToLower(strings.TrimSpace(email))]; image != nil {
		box.Children(func() { ui.Image(c, image).Size(size, size).Fit(ui.Cover).Radius(radius).PassThrough() })
		return
	}
	box.Background(avatarColor(name)).Children(func() {
		ui.Text(c, avatarLetter(name)).FontSize(size * .62).Bold().TextColor(ui.RGB(255, 255, 255)).SingleLine().PassThrough()
	})
}
