package keyboardview

import (
	"github.com/egoist/mygo/ui"
	"slices"
)

type Shortcut struct {
	ID   string
	Mods ui.Modifiers
	Key  ui.Key
}
type Shortcuts struct{ entries []Shortcut }

func NewShortcuts(entries []Shortcut) Shortcuts { return Shortcuts{entries: slices.Clone(entries)} }
func (s Shortcuts) Entries() []Shortcut         { return slices.Clone(s.entries) }
