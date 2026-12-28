package keyboard

import (
	"testing"
)

func TestUserShortcutsSkipInvalidAndSortCanonicalChords(t *testing.T) {
	rows := [][3]string{{"last", "Run later", " Shift+Cmd+alt+P "}, {"empty", "Unbound", ""}, {"invalid", "Not available", "cmd+alt+shift+q"}, {"first", "Run now", "cmd+alt+shift+j"}, {"archived", "Ignore", "cmd+alt+shift+a"}}
	shortcuts := UserShortcuts(len(rows), func(i int) (string, string, string, bool) { r := rows[i]; return r[0], r[1], r[2], r[0] != "archived" })
	if len(shortcuts) != 2 || shortcuts[0] != (UserShortcut{Target: "first", Name: "Run now", Chord: "cmd+alt+shift+j", Command: "commands.open"}) || shortcuts[1].Target != "last" {
		t.Fatal(shortcuts)
	}
	if v := UserShortcuts(0, nil); v == nil || len(v) != 0 {
		t.Fatal(v)
	}
}
