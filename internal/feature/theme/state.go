package theme

import (
	"fmt"
	"maps"
	"strings"

	"xggit/internal/colors"
	"xggit/internal/themeedit"
	"xggit/internal/themeview"
)

// Reading is how far the list of colors has been scrolled.
type Reading = themeview.Reading

// State is the editor. It is a value: a change makes another one, and what it
// holds is never written to.
type State struct {
	editor   themeedit.State
	revision uint64 // of what is edited
	session  uint64 // of the text fields; a new one drops their undo history
	role     uint64 // of the color field, which each role starts anew
	focus    uint64 // counts the requests to put the cursor into the color field
	reading  Reading
	refusal  refusal
}

// refusal is why the last control did nothing. It is shown until something else
// is edited.
type refusal struct{ reason, token string }

// Saved is the editor in the workspace file.
type Saved struct {
	Editor themeedit.State
	X, Y   float32
}

func (s State) Open() bool { return s.editor.Open }

// Previewing reports whether the draft is to be shown while it is edited.
func (s State) Previewing() bool { return s.editor.Open && s.editor.Preview }

// Previews gives the draft while the application is painted with it.
func (s State) Previews() (themeedit.Definition, bool) {
	d := s.editor.Draft
	return d, s.Previewing() && d.Version == 1 && colors.Known(d.Base)
}

// Palette is what the application is painted with: the draft while it is
// previewed, or the chosen theme. What a chosen theme has no usable color for
// keeps the color of its base.
func (s State) Palette(settings Settings) colors.Palette {
	if draft, ok := s.Previews(); ok {
		return colors.New("", &draft)
	}
	chosen := settings.Applied()
	if t, ok := settings.Own()[chosen]; ok && strings.HasPrefix(chosen, "custom:") && t.ID == chosen && t.Version == 1 && colors.Known(t.Base) {
		return colors.New("", &t)
	}
	if chosen == "system" {
		chosen = settings.System()
	}
	return colors.New(chosen, nil)
}

// Returns reports whether the settings window comes back once the editor closes.
func (s State) Returns() bool { return s.editor.Open && s.editor.ReturnSettings }

// Edited is what the window edits now: the theme, which has no ID before it has
// been saved, the role, and its color as typed.
func (s State) Edited() (id, name, role, hex string) {
	return s.editor.Draft.ID, s.editor.Draft.Name, s.editor.Role, s.editor.Hex
}

// Field identifies the text of a field for as long as typing continues it.
func (s State) Field(run, key string) string {
	role := ""
	if key == "theme/hex" {
		role = fmt.Sprintf("%d:%s", s.role, s.editor.Role)
	}
	return fmt.Sprintf("%s:theme:%d:%s:%s:%s", run, s.session, s.editor.Draft.ID, s.editor.Draft.Base, role)
}

// restored is the editor as it was saved. Roles that are newer than the draft
// get the colors that they had.
func (s State) restored(v Saved) State {
	s.editor = v.Editor
	s.editor.Draft = colors.Complete(v.Editor.Draft)
	s.session++
	s.reading = Reading{X: v.X, Y: v.Y, Version: s.reading.Version + 1}
	s.focus, s.refusal = 0, refusal{}
	return s
}

// with edits another draft. Text fields start anew when it is of another theme.
func (s State) with(e themeedit.State, fresh bool) State {
	if fresh || e.Draft.ID != s.editor.Draft.ID {
		s.session++
		s.focus, s.refusal = 0, refusal{}
	}
	if e.Role != s.editor.Role {
		s.role++
	}
	s.editor = e
	s.revision++
	return s
}

func (s State) scrolledUp() State {
	s.reading = Reading{Version: s.reading.Version + 1}
	return s
}

// SavedPanel uses the original panel field names. The editable theme owns
// a map of colors, so neither side borrows the other one's draft.
type SavedPanel struct {
	ThemeEditor                themeedit.State
	ThemeEditorX, ThemeEditorY float32
}

func (v Saved) Save() SavedPanel { return SavedPanel{checkpointEditor(v.Editor), v.X, v.Y} }
func RestorePanel(v SavedPanel) Saved {
	return Saved{checkpointEditor(v.ThemeEditor), v.ThemeEditorX, v.ThemeEditorY}
}

// Unlike a freshly opened editor, a checkpoint distinguishes an absent
// palette from an empty editable one.
func checkpointEditor(v themeedit.State) themeedit.State {
	v.Draft.Colors = maps.Clone(v.Draft.Colors)
	return v
}

func CommandDefaults(v map[string]string, s State, installed string, useDraft bool) {
	v["target"], v["path"] = installed, ""
	if s.Open() {
		var draft string
		draft, v["name"], v["role"], v["color"] = s.Edited()
		if useDraft && draft != "" {
			v["target"] = draft
		}
	}
}
