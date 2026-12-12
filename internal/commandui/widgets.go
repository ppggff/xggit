package commandui

import (
	"github.com/egoist/mygo/ui"
	"xggit/internal/commandview"
)

func (r *pane) action(base Action, kind commandview.ActionKind, name, value, target, mode, source string, enabled bool) {
	base.Kind, base.Name, base.Value, base.Target, base.Mode, base.Source, base.Enabled = kind, name, value, target, mode, source, enabled
	r.report.Actions = append(r.report.Actions, base)
}
func (r *pane) iconButton(c *ui.Context, key, name, label string) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Role(ui.RoleButton).Label(label).Tooltip(label).Size(26, 24).Shrink(0).Radius(3)
	if b.Hovered() || b.FocusVisible() {
		b.Background(c.Theme().SurfaceHover)
	}
	return b.Children(func() { r.icon(c, name).Size(14, 14) })
}
func (r *pane) primary(c *ui.Context, key, label string, style commandview.Style) ui.Element {
	b := ui.PrimaryButton(c.Key(key), label)
	if style.PrimaryDecorated {
		color := style.PrimaryBackground
		if b.Hovered() {
			color = style.PrimaryHover
		}
		if b.Pressed() {
			color = style.PrimaryPressed
		}
		b.Background(color).TextColor(style.PrimaryText)
	}
	return b
}
func (r *pane) menu(c *ui.Context, key, label, accessible, selected string, choices []commandview.Choice, base Action) ui.Element {
	v := r.frame.Values()
	b := ui.MenuButton(c.Key(key), label, func(menu *ui.Menu) {
		for _, choice := range choices {
			if menu.Item(choice.Label).Checked(choice.ID == selected).Chosen() {
				action := base
				action.Value, action.Source = choice.ID, "menu"
				r.report.Actions = append(r.report.Actions, action)
			}
		}
	}).Height(24).Padding(2, 7).Gap(4).AlignItems(ui.Center).Label(accessible)
	if v.Style.MenuDecorated {
		b.Border(1, v.Style.MenuBorder)
	}
	return b
}
func choiceLabel(choices []commandview.Choice, value string) string {
	for _, choice := range choices {
		if choice.ID == value {
			return choice.Label
		}
	}
	return value
}
func (r *pane) information(c *ui.Context, lines []commandview.Line) {
	width, _ := c.Size()
	for _, line := range lines {
		if line.Parameter != "" {
			indent := float32(line.Depth) * 10
			attrs := func() {
				ui.Text(c, line.Parameter).Font("monospace").FontSize(11).TextColor(c.Theme().TextMuted).FillWidth()
				if line.Options != "" {
					ui.Text(c, line.Options).Font("monospace").FontSize(11).FillWidth()
				}
			}
			title := func() ui.Element {
				e := ui.Text(c, line.Text).FontSize(12)
				if line.Bold {
					e.Bold()
				}
				return e
			}
			if width >= 760+indent {
				ui.Row(c).FillWidth().MinWidth(0).AlignItems(ui.Start).Gap(10).Padding(3, 0, 3, indent).Children(func() {
					title().Width(138).Shrink(0)
					ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(attrs)
				})
			} else {
				ui.Column(c).FillWidth().MinWidth(0).Gap(3).Padding(2, 0, 2, indent).Children(func() { title().FillWidth(); attrs() })
			}
			continue
		}
		if line.Text == "" {
			continue
		}
		text := ui.Text(c, line.Text).FillWidth().MinWidth(0).Padding(0, 0, 0, float32(line.Depth)*10)
		if line.Font != "" {
			text.Font(line.Font)
		}
		size := line.Size
		if size == 0 {
			size = 11
		}
		text.FontSize(size)
		if line.Bold {
			text.Bold()
		}
		if line.Warning {
			text.TextColor(c.Theme().Warning)
		} else if line.Muted {
			text.TextColor(c.Theme().TextMuted)
		}
	}
}
