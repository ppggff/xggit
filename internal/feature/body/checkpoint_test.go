package body

import (
	"github.com/egoist/mygo/ui/editor"
	"reflect"
	"testing"
	"xggit/internal/stdreader"
)

func TestSavedDocumentCoordinatesRequireIndependentDigestMatches(t *testing.T) {
	pose := stdreader.ReadingState{X: 3, Y: 4, AnchorLine: 7, AnchorOffset: 11, FindOpen: true, Find: "find", Replace: "replace", InSelection: true, Selections: []editor.Selection{{Head: 3}}, FindScope: []editor.Selection{{Head: 4}}, GoToOrigin: &stdreader.ReadingOrigin{X: 14}, Folds: [][2]int{{1, 6}}}
	diff := stdreader.DiffReadingState{Y: 15, OldActive: true, ExpandUnchanged: true, Revealed: [][2]int{{3, 8}}, HasSelection: true, Sides: [2]stdreader.ReadingState{pose, pose}}
	base := New().WithModel(textModel(t))
	start := base.Reading()
	if got := New().WithSavedDocument(SavedDocument{Code: &pose, Diff: &diff}); !reflect.DeepEqual(got, New()) {
		t.Fatal("installed before a model arrived")
	}
	if got := base.WithSavedDocument(SavedDocument{}).Reading(); !reflect.DeepEqual(got, start) {
		t.Fatal("missing saved readers overwrote defaults")
	}
	for _, live := range []bool{true, false} {
		for _, src := range []bool{true, false} {
			for _, patch := range []bool{true, false} {
				trimmed := stdreader.ReadingState{FindOpen: true, Find: "find", Replace: "replace"}
				want := stdreader.DiffReadingState{OldActive: true, ExpandUnchanged: true}
				if live {
					trimmed.X, trimmed.Y, trimmed.AnchorLine, trimmed.AnchorOffset = 3, 4, 7, 11
					want.Y = 15
				}
				want.Sides = [2]stdreader.ReadingState{trimmed, trimmed}
				if !patch {
					want = diff
				}
				code := pose
				if src {
					code = trimmed
				}
				v := SavedDocument{Code: &pose, Diff: &diff, StaleSource: src, StaleDiff: patch, LiveViewport: live}
				got := base.WithSavedDocument(v).Reading()
				if !reflect.DeepEqual(got.Code, code) || !reflect.DeepEqual(got.Diff, want) {
					t.Fatal(live, src, patch, got)
				}
			}
		}
	}
	next := base.WithSavedDocument(SavedDocument{Code: &pose, Diff: &diff})
	pose.Folds[0][0] = 99
	diff.Revealed[0][0] = 100
	if next.Reading().Code.Folds[0][0] != 1 || next.Reading().Diff.Revealed[0][0] != 3 || !reflect.DeepEqual(base.Reading(), start) {
		t.Fatal("saved document aliases another reading")
	}
}
