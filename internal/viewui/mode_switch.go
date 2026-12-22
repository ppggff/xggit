package viewui

import "github.com/egoist/mygo/ui"

// ModeOption is one mode. Icon is "filter" or "locate".
type ModeOption struct {
	Key, Icon, Accessible, Tooltip string
	Selected, Disabled             bool
}

var (
	filterModeIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M3 5h18l-7 8v6l-4 2v-8z"/></svg>`))
	locateModeIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="7"/><circle cx="12" cy="12" r="2" fill="currentColor"/><path d="M12 2v3m0 14v3M2 12h3m14 0h3"/></svg>`))
)

// ModeSwitch shows every search mode side by side and returns the one chosen
// in this frame, or -1. The selected mode is not a new choice.
func ModeSwitch(c *ui.Context, label string, options []ModeOption) int {
	chosen := -1
	ui.Row(c).Height(24).Shrink(0).Radius(4).Padding(2).Gap(1).AlignItems(ui.Center).Background(c.Theme().Surface).Label(label).Children(func() {
		for i, option := range options {
			b := ui.ButtonBase(c.Key(option.Key)).Role(ui.RoleButton).Label(option.Accessible).Tooltip(option.Tooltip).Disabled(option.Disabled).Checked(option.Selected).Size(28, 20).Padding(0).Justify(ui.Center).Radius(3).AlignItems(ui.Center)
			ink := c.Theme().TextMuted
			if option.Selected {
				b.Background(c.Theme().SurfaceHover)
			}
			if option.Selected || b.Hovered() {
				ink = c.Theme().Text
			}
			icon := filterModeIcon
			if option.Icon == "locate" {
				icon = locateModeIcon
			}
			if b.FocusVisible() {
				b.Border(1, c.Theme().Focus)
			}
			b.Children(func() { ui.Icon(c, icon).Size(14, 14).Shrink(0).TextColor(ink).PassThrough() })
			if b.Clicked() && !option.Selected {
				chosen = i
			}
		}
	})
	return chosen
}
