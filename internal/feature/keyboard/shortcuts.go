package keyboard

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdkernel"
	"xggit/internal/pagekind"
)

// Shortcut is a chord that works everywhere in the window, and the command it
// runs. The rest of it tells whether that command still means the same when
// the chord is pressed.
type Shortcut struct {
	Mods              ui.Modifiers
	Key               ui.Key
	Command           string
	Target, Direction string // its arguments

	focus, identity string
	rows            string
	own             string
}

// UserShortcut is a chord that the user gave to a command of their own.
type UserShortcut struct {
	Target  string `json:"target"`
	Name    string `json:"name"`
	Chord   string `json:"chord"`
	Command string `json:"command"`
}

// Window answers what the shortcuts depend on, now.
type Window interface {
	Place() Place
	// Region is the region that has the focus.
	Region() string
	Identity(target, key string) string
	// Step is the command that goes from one result to the next, or "" when
	// there is no other, and Rows identifies the results it goes through.
	Step() string
	Rows() string
	// Exporting reports whether results are being written to a file.
	Exporting() bool
	Own() []UserShortcut
	// LastForm is the command whose form was open last.
	LastForm() string
}

var regionChords = []struct {
	mods   ui.Modifiers
	key    ui.Key
	target string
}{
	{ui.Cmd, ui.Key1, "sidebar"}, {ui.Cmd, ui.Key2, "history"}, {ui.Cmd, ui.Key3, "files"}, {ui.Cmd, ui.Key4, "content"},
	{ui.Cmd, ui.KeyF, "history-search"}, {ui.Cmd | ui.Shift, ui.KeyF, "file-filter"},
}

// chordTarget is what a chord means on a page: those of the history and of the
// text also serve the pages that have a list or a text of another kind.
func chordTarget(target string, kind pagekind.Kind) string {
	switch {
	case kind == pagekind.Blame && target == "history":
		return "blame"
	case kind == pagekind.Search && target == "history":
		return "search-results"
	case kind == pagekind.Search && target == "history-search":
		return "search-input"
	case kind == pagekind.Search && target == "content":
		return "search-context"
	}
	return target
}

// Shortcuts lists the chords that do something now.
func Shortcuts(w Window) []Shortcut {
	place := w.Place()
	out := []Shortcut{
		{Mods: ui.Cmd, Key: ui.KeyO, Command: "repo.open"},
		{Mods: ui.Cmd, Key: ui.KeyK, Command: "navigation.open"},
		{Mods: ui.Cmd | ui.Shift, Key: ui.KeyK, Command: "commands.open"},
		{Mods: ui.Cmd, Key: ui.KeyComma, Command: "settings.open"},
	}
	if place.Page != "" {
		out = append(out, Shortcut{Mods: ui.Cmd, Key: ui.KeyR, Command: "page.refresh"})
	}
	if place.Covered || place.Palette {
		return out
	}
	reading := w.Region() == "content"
	for _, chord := range regionChords {
		target := chordTarget(chord.target, place.Kind)
		if target == "history-search" && reading {
			continue // the text has a search of its own
		}
		if key, err := place.Key(target); err == nil {
			out = append(out, Shortcut{Mods: chord.mods, Key: chord.key, Command: "ui.focus", Target: target, focus: target, identity: w.Identity(target, key)})
		}
	}
	if step := w.Step(); step != "" && !w.Exporting() && !reading {
		rows := w.Rows()
		out = append(out,
			Shortcut{Key: ui.KeyF3, Command: step, Direction: "next", rows: rows},
			Shortcut{Mods: ui.Shift, Key: ui.KeyF3, Command: step, Direction: "previous", rows: rows})
	}
	own := w.Own()
	list := cmdkernel.Key(own)
	for _, v := range own {
		_, key, _ := ParseChord(v.Chord)
		target := v.Target
		if w.LastForm() == target {
			target = "" // open its form as the user left it
		}
		out = append(out, Shortcut{Mods: ui.Cmd | ui.Alt | ui.Shift, Key: key, Command: "commands.open", Target: target, own: list})
	}
	return out
}

// Current reports whether a chord still means what it did when it was listed.
func (s Shortcut) Current(w Window) bool {
	place := w.Place()
	covered := place.Covered || place.Palette
	switch {
	case s.focus != "":
		key, err := place.Key(s.focus)
		return err == nil && s.identity == w.Identity(s.focus, key)
	case s.rows != "":
		return !covered && !w.Exporting() && w.Region() != "content" && s.rows == w.Rows()
	case s.own != "":
		return !covered && s.own == cmdkernel.Key(w.Own())
	}
	return true
}

var letters = map[string]ui.Key{"a": ui.KeyA, "b": ui.KeyB, "c": ui.KeyC, "d": ui.KeyD, "e": ui.KeyE, "f": ui.KeyF, "g": ui.KeyG, "h": ui.KeyH, "i": ui.KeyI, "j": ui.KeyJ, "k": ui.KeyK, "l": ui.KeyL, "m": ui.KeyM, "n": ui.KeyN, "o": ui.KeyO, "p": ui.KeyP, "r": ui.KeyR, "s": ui.KeyS, "t": ui.KeyT, "u": ui.KeyU, "w": ui.KeyW, "x": ui.KeyX, "y": ui.KeyY, "z": ui.KeyZ}

// ParseChord reads the chord of a user's own command, which is ⌘⌥⇧ and a
// letter: chords that neither editing nor the application uses. Whether the
// system gives one another meaning cannot be found out here.
func ParseChord(s string) (chord string, key ui.Key, err error) {
	if s == "" {
		return "", 0, nil
	}
	parts := strings.Split(strings.ToLower(strings.TrimSpace(s)), "+")
	if len(parts) != 4 {
		return "", 0, fmt.Errorf("快捷键格式为 cmd+alt+shift+字母")
	}
	mods, letter := slices.Clone(parts[:3]), parts[3]
	slices.Sort(mods)
	if strings.Join(mods, "+") != "alt+cmd+shift" || len(letter) != 1 || letter[0] < 'a' || letter[0] > 'z' {
		return "", 0, fmt.Errorf("快捷键格式为 cmd+alt+shift+字母")
	}
	key, ok := letters[letter]
	if !ok {
		// The system logs out with Q, and editors paste with V.
		return "", 0, fmt.Errorf("此快捷键由系统或编辑器保留")
	}
	return "cmd+alt+shift+" + letter, key, nil
}
