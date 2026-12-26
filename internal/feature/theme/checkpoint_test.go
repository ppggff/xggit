package theme

import (
	"reflect"
	"testing"

	"xggit/internal/themeedit"
)

func TestWorkspaceThemePreservesMissingColorsAndDetachesDraft(t *testing.T) {
	for _, colors := range []map[string]string{nil, {}, {"background": "#000000"}} {
		s := Saved{Editor: themeedit.State{Draft: themeedit.Definition{Colors: colors}}, X: 7, Y: 9}
		v := s.Save()
		restored := RestorePanel(v)
		if !reflect.DeepEqual(s, restored) || !reflect.DeepEqual(v.ThemeEditor.Draft.Colors, colors) {
			t.Fatal("checkpoint changed the saved editor", colors)
		}
		if colors != nil {
			v.ThemeEditor.Draft.Colors["changed"] = "#FFFFFF"
			if len(restored.Editor.Draft.Colors) != len(colors) || colors["changed"] != "" {
				t.Fatal("checkpoint shares editable map")
			}
		}
	}
}
