package viewui

import "github.com/egoist/mygo/ui"

// TreeStep is one level of every tree list: its disclosure, icon and indent
// share this width, so a child disclosure sits under its parent's icon.
const TreeStep float32 = 16

// TreeSlot centers one glyph in a tree column.
func TreeSlot(c *ui.Context) ui.Element {
	return ui.Row(c).Size(TreeStep, TreeStep).Shrink(0).AlignItems(ui.Center).Justify(ui.Center)
}
