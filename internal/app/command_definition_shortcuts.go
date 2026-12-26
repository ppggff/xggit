// Cross-feature coordination. Offer the current catalogue to the keyboard without running its commands.
package app

import (
	"slices"
	"strings"
	"xggit/internal/feature/keyboard"
)

func (a *App) userShortcutState() []keyboard.UserShortcut {
	out := []keyboard.UserShortcut{}
	for _, e := range a.commands.definitions.Entries() {
		if e.Record == nil || e.Record.Archived || len(e.Issues) > 0 {
			continue
		}
		chord, _, err := keyboard.ParseChord(e.Record.Shortcut)
		if err == nil && chord != "" {
			out = append(out, keyboard.UserShortcut{Target: e.ID, Name: e.Name, Chord: chord, Command: "commands.open"})
		}
	}
	slices.SortFunc(out, func(x, y keyboard.UserShortcut) int { return strings.Compare(x.Chord, y.Chord) })
	return out
}
