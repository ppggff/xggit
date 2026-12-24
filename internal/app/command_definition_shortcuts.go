package app

import (
	"slices"
	"strings"
	"xggit/internal/feature/keyboard"
)

func validateDefinitionShortcut(d *userCommandDefinition, catalog map[string]*userCommandDefinition) []definitionIssue {
	chord, _, err := keyboard.ParseChord(d.Shortcut)
	if err != nil {
		return []definitionIssue{{"shortcut", err.Error()}}
	}
	if chord == "" || d.Archived {
		return nil
	}
	for id, other := range catalog {
		if id == d.ID || other.Archived {
			continue
		}
		existing, _, err := keyboard.ParseChord(other.Shortcut)
		if err == nil && existing == chord {
			return []definitionIssue{{"shortcut", "快捷键已被其它定义使用"}}
		}
	}
	return nil
}

func (a *App) userShortcutState() []keyboard.UserShortcut {
	out := []keyboard.UserShortcut{}
	for _, e := range a.commands.definitions.entries {
		if e.record == nil || e.record.Archived || len(e.issues) > 0 {
			continue
		}
		chord, _, err := keyboard.ParseChord(e.record.Shortcut)
		if err == nil && chord != "" {
			out = append(out, keyboard.UserShortcut{Target: e.id, Name: e.name, Chord: chord, Command: "commands.open"})
		}
	}
	slices.SortFunc(out, func(x, y keyboard.UserShortcut) int { return strings.Compare(x.Chord, y.Chord) })
	return out
}
