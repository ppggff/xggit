// Package avatars chooses and finds the pictures shown beside authors.
package avatars

import (
	"path/filepath"
	"slices"

	"github.com/egoist/mygo/ui"

	"xggit/internal/avatar"
	"xggit/internal/settingsview"
	"xggit/internal/viewui"
)

const (
	Rounded = "rounded"
	Circle  = "circle"
)

// Settings are the saved choices, which may come from another version.
type Settings struct{ Source, Directory, Shape string }

// Known replaces choices this version does not know with the defaults.
func (s Settings) Known() Settings {
	if !slices.Contains(avatar.Sources(), s.Source) {
		s.Source = avatar.Letters
	}
	if s.Shape != Circle {
		s.Shape = Rounded
	}
	return s
}

// DirectoryValid reports whether the folder can be used with the source.
func (s Settings) DirectoryValid() bool {
	return s.Source != avatar.Local || s.Directory == "" || filepath.IsAbs(s.Directory)
}

// Pictures reports whether the source has pictures to read.
func (s Settings) Pictures() bool {
	source := s.Known().Source
	return source != avatar.None && source != avatar.Letters
}

// Fields are the rows of the settings form.
func (s Settings) Fields(text func(string) string) []settingsview.Field {
	menu := func(name, label, value string, items ...[2]string) settingsview.Field {
		f := settingsview.Field{Name: name, Label: text(label), Value: value, Kind: settingsview.Menu}
		for _, item := range items {
			f.Options = append(f.Options, settingsview.Choice{Value: item[0], Label: text(item[1])})
			if item[0] == value {
				f.Caption = text(item[1])
			}
		}
		return f
	}
	known := s.Known()
	source := menu("avatarSource", "作者头像", known.Source, [2]string{avatar.None, "不显示"}, [2]string{avatar.Letters, "姓名缩写"}, [2]string{avatar.Local, "本地图片"}, [2]string{avatar.Gravatar, "Gravatar"}, [2]string{avatar.Platform, "代码托管平台"})
	source.Tooltip = text("Gravatar 会收到作者邮箱的哈希；代码托管平台会收到作者邮箱。其他选项不联网")
	shape := menu("avatarShape", "头像形状", known.Shape, [2]string{Rounded, "圆角方形"}, [2]string{Circle, "圆形"})
	for i := range shape.Options {
		shape.Options[i].Disabled = known.Source == avatar.None
	}
	shape.Inline, shape.AccessibleLabel = true, text("头像形状")+" · "+shape.Caption
	directory := settingsview.Field{Name: "avatarDirectory", Label: text("头像文件夹"), Value: s.Directory, Caption: text("头像文件夹"), Kind: settingsview.Text,
		InputKey: "settings/avatar-directory", Placeholder: text("文件夹的绝对路径"), Tooltip: text("图片以作者邮箱或邮箱 @ 前的部分命名，例如 ann@example.com.png"),
		Hidden: known.Source != avatar.Local, Invalid: !s.DirectoryValid()}
	if directory.Invalid {
		directory.Tooltip = text("请填写头像文件夹的绝对路径")
	}
	return []settingsview.Field{source, shape, directory}
}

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
