package stdreader

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestSourceOffsetEndsWithTheReading(t *testing.T) {
	for _, change := range []string{"replace", "scroll", "shorter", "reveal"} {
		t.Run(change, func(t *testing.T) {
			s := &State{State: editor.State{Buffer: editor.NewBuffer(strings.Repeat("text\n", 300)), ReadOnly: true}}
			r := ReadingState{Y: 502, AnchorLine: 20, AnchorOffset: 22}
			s.RestoreSource(r, false)
			s.finishSourceOffset()
			if !s.awaitSourceOffset {
				t.Fatal("lost the unmeasured offset")
			}
			// Paint the SDK editor once without the adapter's next-frame step.
			ui.NewTester(func(c *ui.Context) { editor.View(c, &s.State).Fill() }, 720, 400)
			if pos := s.SnapshotReading(); pos.AnchorOffset != r.AnchorOffset || pos.AnchorLine != r.AnchorLine || pos.Y != r.Y {
				t.Fatal("transient position escaped", pos)
			}
			switch change {
			case "replace":
				s.RestoreReading(ReadingState{Y: 42})
			case "scroll":
				s.ScrollTo(70)
			case "shorter": // The new row height is less than the saved offset.
			case "reveal":
				s.RestoreSource(ReadingState{Y: 60, Selections: []editor.Selection{{Anchor: 900, Head: 900}}}, true)
			}
			y := s.ScrollY()
			s.finishSourceOffset()
			if s.ScrollY() != y || s.awaitSourceOffset {
				t.Fatal("applied stale position", y, s.ScrollY())
			}
		})
	}
}

func TestHiddenSourceAnchorDoesNotMoveTheFold(t *testing.T) {
	s := &State{State: editor.State{Buffer: editor.NewBuffer("if ok {\n    a\n    b\n    c\n}\n" + strings.Repeat("more\n", 30)), ReadOnly: true}}
	s.Buffer.SetLanguage(editor.LanguageFor("a.go"))
	r := ReadingState{Y: 80, AnchorLine: 2, Folds: [][2]int{{0, 4}}}
	s.RestoreSource(r, false)
	if len(s.Folded()) != 1 || s.Folded()[0] != 0 || s.ScrollY() != r.Y {
		t.Fatalf("hidden line or fallback incorrect: %v %v %v", s.Folded(), s.LineTop(2), s.ScrollY())
	}
}
