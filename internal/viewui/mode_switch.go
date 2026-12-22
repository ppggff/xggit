package viewui

import "github.com/egoist/mygo/ui"

type ModeOption struct {
	Key, Label, Accessible string
	Selected, Disabled     bool
}

// ModeSwitch shows every search mode side by side and returns the one chosen
// in this frame, or -1. The selected mode is not a new choice.
func ModeSwitch(c *ui.Context, label string, options []ModeOption) int {
	chosen := -1
	ui.Row(c).Height(24).Shrink(0).Radius(4).Padding(2).Gap(1).AlignItems(ui.Center).Background(c.Theme().Surface).Label(label).Children(func() {
		for i, option := range options {
			// The bold label and the focus ring must not move what follows.
			width, _ := c.MeasureText(0, ui.Span{Text: option.Label, Size: 12, Weight: 700})
			b := ui.ButtonBase(c.Key(option.Key)).Role(ui.RoleButton).Label(option.Accessible).Disabled(option.Disabled).Checked(option.Selected).Height(20).Width(width + 16).Padding(0).Justify(ui.Center).Radius(3).AlignItems(ui.Center)
			if option.Selected {
				b.Background(c.Theme().SurfaceHover)
			}
			if b.FocusVisible() {
				b.Border(1, c.Theme().Focus)
			}
			b.Children(func() {
				text := ui.Text(c, option.Label).FontSize(12).SingleLine().PassThrough()
				if option.Selected {
					text.Bold()
				} else {
					text.TextColor(c.Theme().TextMuted)
				}
			})
			if b.Clicked() && !option.Selected {
				chosen = i
			}
		}
	})
	return chosen
}
