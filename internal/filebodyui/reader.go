package filebodyui

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/filebodyview"
)

func readerKeys() []editor.Binding {
	return []editor.Binding{
		{Mods: ui.Cmd | ui.Alt, Key: ui.KeyF, Command: editor.NoCommand}, {Mods: ui.Cmd | ui.Shift, Key: ui.KeyH, Command: editor.NoCommand}, {Mods: ui.Cmd, Key: ui.KeyE, Command: editor.NoCommand}, {Mods: ui.Cmd | ui.Alt, Key: ui.KeyL, Command: editor.NoCommand}, {Mods: ui.Cmd, Key: ui.KeyF, Command: editor.NoCommand}, {Mods: ui.Cmd, Key: ui.KeyG, Command: editor.NoCommand}, {Mods: ui.Cmd | ui.Shift, Key: ui.KeyG, Command: editor.NoCommand}, {Mods: ui.Ctrl, Key: ui.KeyG, Command: editor.NoCommand}}
}

// A shortcut is a finite semantic intention. It never runs native Find/GoTo
// state changes as a substitute for the original formal reader command.
func (n *native) shortcut(values filebodyview.Values, target string, event ui.InputEvent) bool {
	if event.Kind != ui.InputKeyDown {
		return false
	}
	action := ReaderAction{Scene: values.Scene, Token: values.Token, DocumentID: values.DocumentID, Target: target, Source: "shortcut"}
	switch {
	case (event.Mods == ui.Cmd || event.Mods == ui.Cmd|ui.Alt) && event.Key == ui.KeyF || event.Mods == ui.Cmd|ui.Shift && event.Key == ui.KeyH:
		action.Mode = "find.open"
	case event.Mods == ui.Cmd && event.Key == ui.KeyE:
		action.Mode = "find.seed"
	case event.Mods == ui.Cmd|ui.Alt && event.Key == ui.KeyL:
		action.Mode = "find.selection"
	case event.Mods == ui.Cmd && event.Key == ui.KeyG:
		action.Mode, action.Direction = "find.move", "next"
	case event.Mods == ui.Cmd|ui.Shift && event.Key == ui.KeyG:
		action.Mode, action.Direction = "find.move", "previous"
	case event.Mods == ui.Ctrl && event.Key == ui.KeyG:
		action.Mode = "goto"
	case event.Mods == 0 && event.Key == ui.KeyEscape:
		reading := n.reading().Code
		if target == "old" {
			reading = n.reading().Diff.Sides[0]
		} else if target == "new" {
			reading = n.reading().Diff.Sides[1]
		}
		if reading.GoToOpen {
			action.Mode = "goto.close"
		} else if reading.FindOpen {
			action.Mode = "find.close"
		}
	}
	if action.Mode == "" {
		return false
	}
	if values.Disabled || n.scene != values.Scene || n.document != values.DocumentID || n.frame.Values().Token != values.Token {
		return true
	}
	n.actions = append(n.actions, action)
	return true
}
func (n *native) diffShortcuts(c *ui.Context, root ui.Element, values filebodyview.Values) {
	keys := readerKeys()
	active := n.diff.ReadingControl(n.diff.ActiveSide()).SnapshotReading()
	if active.FindOpen || active.GoToOpen {
		keys = append(keys, editor.Binding{Key: ui.KeyEscape, Command: editor.NoCommand})
	}
	n.diff.Bindings = keys
	for _, key := range keys {
		mods, code := key.Mods, key.Key
		root.OnShortcut(mods, code, func() {
			target := "new"
			if n.diff.ActiveSide() == editor.DiffOld {
				target = "old"
			}
			n.shortcut(values, target, ui.InputEvent{Kind: ui.InputKeyDown, Mods: mods, Key: code})
		})
	}
}
