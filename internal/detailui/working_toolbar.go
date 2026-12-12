package detailui

import (
	"github.com/egoist/mygo/ui"
	"xggit/internal/detailview"
)

// Layout only: scopes and menu items keep their original immutable command frame.
func (r *Runtime) workingToolbar(c *ui.Context, frame detailview.Snapshot, width float32, report *Report) {
	v := frame.Values()
	items := frame.Choices("working")
	theme := c.Theme()
	natural, countsWidth := float32(0), float32(0)
	for _, item := range items {
		w, _ := c.MeasureText(0, ui.Span{Text: item.Label, Size: theme.FontSize, Weight: 600})
		if item.Count != "" {
			nw, _ := c.MeasureText(0, ui.Span{Text: item.Count, Font: "monospace", Size: 11})
			countsWidth += nw + 5
		}
		natural += w + 2*theme.Space(3) + theme.Space(1)
	}
	commentWidth, _ := c.MeasureText(0, ui.Span{Text: v.Comments.Label, Size: theme.FontSize})
	menuWidth, _ := c.MeasureText(0, ui.Span{Text: frame.Text("commit"), Size: theme.FontSize})
	compact := width > 0 && width < natural+commentWidth+menuWidth+100
	showCounts := countsWidth > 0 && width >= natural+countsWidth+commentWidth+menuWidth+100
	overflow := compact && width < 240
	scopes := ui.ScrollHorizontal(c.Key(v.Scene + ":working-scopes")).Grow(1).Basis(0).MinWidth(0).Shrink(1).Label("working-scopes")
	scopes.Children(func() {
		if !compact && !showCounts {
			choices(c, frame, "working", false, report)
			return
		}
		selected := 0
		for i, item := range items {
			if item.Selected {
				selected = i
			}
		}
		before := selected
		tabs := ui.TabsBase(c.Key(v.Scene+":working-tabs"), &selected, len(items))
		tabs.List.Gap(0).Shrink(0)
		tabs.List.Children(func() {
			for i, item := range items {
				on := selected == i
				padding := float32(4)
				if showCounts {
					padding = theme.Space(3)
				}
				tab := tabs.Tab(i).Padding(theme.Space(2), padding).FocusRing(false).Disabled(item.Disabled).Tooltip(item.Label).Shrink(0)
				tab.TextColor(theme.TextMuted)
				if on {
					tab.TextColor(theme.Text).FontWeight(600)
				}
				if tab.Hovered() {
					tab.TextColor(theme.Text)
				}
				tab.DrawOver(func(p *ui.Painter, r ui.Rect) {
					if on {
						h := theme.Space(.5)
						p.Fill(ui.Rect{X: r.X + 3, Y: r.Y + r.H - h, W: max(float32(0), r.W-6), H: h}, theme.Accent, h/2)
					}
					if tab.FocusVisible() {
						p.FocusRing(r, [4]float32{theme.Radius, theme.Radius, theme.Radius, theme.Radius})
					}
				})
				tab.Children(func() {
					ui.Text(c, item.Label).SingleLine()
					if showCounts && item.Count != "" {
						ui.Text(c, item.Count).Font("monospace").FontSize(11).Margin(0, 0, 0, 4).TextColor(theme.TextMuted)
					}
				})
				// Reveal on selection or viewport resize, not on every frame: manual
				// horizontal scrolling must remain possible while the choice is unchanged.
				seen := ui.Local(tab, "reveal", func() [2]float32 { return [2]float32{-1, -1} })
				if on && (seen[0] != float32(selected) || seen[1] != width) {
					tab.ScrollIntoView()
					*seen = [2]float32{float32(selected), width}
				} else if !on {
					seen[0] = -1
				}
			}
		})
		if before != selected && selected >= 0 && selected < len(items) && !items[selected].Disabled {
			emit(report, items[selected].Key, "button")
		}
	})
	if !overflow && v.Comments.Key != "" {
		icon := frame.Icon(v.Comments.Icon)
		if compact {
			icon = frame.Icon("discussion")
		}
		if button(c, v.Comments, icon, v.Token, v.ReadingVersion).Clicked() {
			emit(report, v.Comments.Key, "button")
		}
	}
	if v.OID != "" && v.Info.Key != "" && button(c, v.Info, frame.Icon(v.Info.Icon), v.Token, v.ReadingVersion).Clicked() {
		emit(report, v.Info.Key, "button")
	}
	name := "commit"
	if overflow {
		name = "working-overflow"
	}
	if compact {
		b := ui.ButtonBase(c.Key("working-menu")).Role(ui.RoleButton).Label(frame.Text("commit")).Tooltip(frame.Text("commit")).Size(26, 24).Shrink(0).Radius(3)
		if b.Hovered() || b.FocusVisible() {
			b.Background(theme.SurfaceHover)
		}
		b.Menu(func(m *ui.Menu) { r.menu(c, m, frame, name, report) }).Children(func() { ui.Icon(c, frame.Icon("more")).Size(14, 14) })
	} else {
		ui.MenuButton(c.Key("working-menu"), frame.Text("commit"), func(m *ui.Menu) { r.menu(c, m, frame, name, report) }).Shrink(0)
	}
	if v.Expand.Key != "" && button(c, v.Expand, frame.Icon(v.Expand.Icon), v.Token, v.ReadingVersion).Clicked() {
		emit(report, v.Expand.Key, "button")
	}
}
