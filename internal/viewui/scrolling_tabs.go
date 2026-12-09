package viewui

import "github.com/egoist/mygo/ui"

const WideTabBarMinWidth = 800

// ScrollingTabs fits the existing SDK tabs into a horizontal viewport. Changes
// to the active tab, roster or viewport size may reveal the current tab.
// Scrolling by itself never changes the selection.
func ScrollingTabs(c *ui.Context, slot ui.Element, roster string, active int, names []string, reportDoubleClick bool, decorate ...func(ui.Element, int)) (ui.Element, int, int) {
	type tabState struct {
		scroll ui.ScrollState
		width  float32
		roster string
		active int
	}
	active = max(0, min(active, len(names)-1))
	var tabs ui.Element
	doubleClick := -1
	slot.Clip().Children(func() {
		// MyGo has no hidden-indicator option. Place the track and its hit
		// area entirely outside the clipped slot without changing the viewport.
		scrollbarInset := max(float32(6), c.Theme().ScrollbarWidth) + 6
		viewport := ui.ScrollHorizontal(c.Key("viewport")).FillWidth().Grow(1).MinWidth(0).
			ScrollbarInsets(0, 0, -scrollbarInset, 0)
		state := ui.Local(viewport, "tabs", func() tabState { return tabState{} })
		width := viewport.Bounds().W
		if len(names) > 0 && width > 0 && (state.width != width || state.roster != roster || state.active != active) {
			left := float32(0)
			padding, gap := 2*c.Theme().Space(3), c.Theme().Space(1)
			for i, name := range names[:active+1] {
				span := ui.Span{Text: name}
				if i == active {
					span.Weight = 600
				}
				labelWidth, _ := c.MeasureText(0, span)
				right := left + labelWidth + padding
				if i == active {
					state.scroll.X = min(left, max(state.scroll.X, right-width))
				}
				left = right + gap
			}
			state.width, state.roster, state.active = width, roster, active
		}
		viewport.TrackScroll(&state.scroll).Draw(func(_ *ui.Painter, rect ui.Rect) {
			if width != rect.W {
				c.Invalidate()
			}
		}).Children(func() {
			if !reportDoubleClick {
				tabs = ui.Tabs(c.Key(roster), &active, names...)
				return
			}
			// TabsBase exposes each hit target and retains the native tab keyboard handling.
			t := c.Theme()
			parts := ui.TabsBase(c.Key(roster), &active, len(names))
			tabs = parts.List.Gap(t.Space(1))
			tabs.Children(func() {
				for i, name := range names {
					tab := parts.Tab(i).Padding(t.Space(2), t.Space(3)).TextColor(t.TextMuted)
					if len(decorate) != 0 {
						decorate[0](tab, i)
					}
					if i == active {
						if !tabs.Changed() && tab.DoubleClicked() {
							doubleClick = i
						}
						tab.TextColor(t.Text).FontWeight(600).DrawOver(func(p *ui.Painter, r ui.Rect) {
							inset, height := t.Space(1.5), t.Space(0.5)
							p.Fill(ui.Rect{X: r.X + inset, Y: r.Y + r.H - height, W: r.W - 2*inset, H: height}, t.Accent, height/2)
						})
					} else if tab.Hovered() {
						tab.TextColor(t.Text)
					}
					tab.Children(func() { ui.Text(c, name).SingleLine() })
				}
			})
		})
	})
	return tabs, active, doubleClick
}
