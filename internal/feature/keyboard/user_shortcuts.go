package keyboard

import (
	"slices"
	"strings"
)

// UserShortcuts keeps valid chords in the same order as the keyboard menu.
func UserShortcuts(count int, read func(int) (id, name, chord string, ok bool)) []UserShortcut {
	out := []UserShortcut{}
	for i := range count {
		id, name, shortcut, ok := read(i)
		if !ok {
			continue
		}
		if chord, _, err := ParseChord(shortcut); err == nil && chord != "" {
			out = append(out, UserShortcut{Target: id, Name: name, Chord: chord, Command: "commands.open"})
		}
	}
	slices.SortFunc(out, func(x, y UserShortcut) int { return strings.Compare(x.Chord, y.Chord) })
	return out
}
