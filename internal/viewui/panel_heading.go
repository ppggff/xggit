package viewui

import "github.com/egoist/mygo/ui"

// PanelHeading aligns a title and its actions above a management pane.
func PanelHeading(c *ui.Context) ui.Element {
	return ui.Row(c.Key("panel-heading")).FillWidth().MinHeight(28).Shrink(0).Gap(8).AlignItems(ui.Center)
}

func PanelTitle(c *ui.Context, title string) ui.Element {
	return ui.Text(c, title).FontSize(18).Bold().Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
}

func PanelDivider(c *ui.Context) {
	ui.Box(c.Key("panel-divider")).Height(1).FillWidth().Shrink(0).Background(c.Theme().Border)
}
