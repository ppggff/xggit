package keyboardui

import (
	"github.com/egoist/mygo/ui"
	"xggit/internal/keyboardcommand"
	"xggit/internal/keyboardview"
)

func RegisterShortcuts(c *ui.Context, model keyboardview.Shortcuts, client keyboardcommand.Client) {
	for _, binding := range model.Entries() {
		c.OnShortcut(binding.Mods, binding.Key, func() { client.Press(binding.ID) })
	}
}
