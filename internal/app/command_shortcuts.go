package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
)

// Start with an intentionally narrow chord set, separate from editing and
// application shortcuts. OS-wide user overrides cannot be discovered here.
func definitionShortcut(s string) (string, ui.Key, error) {
	if s == "" {
		return "", 0, nil
	}
	parts := strings.Split(strings.ToLower(strings.TrimSpace(s)), "+")
	if len(parts) != 4 {
		return "", 0, fmt.Errorf("快捷键格式为 cmd+alt+shift+字母")
	}
	mods := slices.Clone(parts[:3])
	slices.Sort(mods)
	key := parts[3]
	if strings.Join(mods, "+") != "alt+cmd+shift" || len(key) != 1 || key[0] < 'a' || key[0] > 'z' {
		return "", 0, fmt.Errorf("快捷键格式为 cmd+alt+shift+字母")
	}
	// Logout and paste-style chords are reserved even when our view does not
	// handle them. Never let a definition shadow them.
	if key == "q" || key == "v" {
		return "", 0, fmt.Errorf("此快捷键由系统或编辑器保留")
	}
	keys := map[string]ui.Key{"a": ui.KeyA, "b": ui.KeyB, "c": ui.KeyC, "d": ui.KeyD, "e": ui.KeyE, "f": ui.KeyF, "g": ui.KeyG, "h": ui.KeyH, "i": ui.KeyI, "j": ui.KeyJ, "k": ui.KeyK, "l": ui.KeyL, "m": ui.KeyM, "n": ui.KeyN, "o": ui.KeyO, "p": ui.KeyP, "r": ui.KeyR, "s": ui.KeyS, "t": ui.KeyT, "u": ui.KeyU, "w": ui.KeyW, "x": ui.KeyX, "y": ui.KeyY, "z": ui.KeyZ}
	return "cmd+alt+shift+" + key, keys[key], nil
}
func validateDefinitionShortcut(d *userCommandDefinition, catalog map[string]*userCommandDefinition) []definitionIssue {
	chord, _, err := definitionShortcut(d.Shortcut)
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
		existing, _, err := definitionShortcut(other.Shortcut)
		if err == nil && existing == chord {
			return []definitionIssue{{"shortcut", "快捷键已被其它定义使用"}}
		}
	}
	return nil
}

type UIUserShortcut struct {
	Target  string `json:"target"`
	Name    string `json:"name"`
	Chord   string `json:"chord"`
	Command string `json:"command"`
}

func (a *App) userShortcutState() []UIUserShortcut {
	out := []UIUserShortcut{}
	for _, e := range a.commands.definitions.entries {
		if e.record == nil || e.record.Archived || len(e.issues) > 0 {
			continue
		}
		chord, _, err := definitionShortcut(e.record.Shortcut)
		if err == nil && chord != "" {
			out = append(out, UIUserShortcut{e.id, e.name, chord, "commands.open"})
		}
	}
	slices.SortFunc(out, func(x, y UIUserShortcut) int { return strings.Compare(x.Chord, y.Chord) })
	return out
}
