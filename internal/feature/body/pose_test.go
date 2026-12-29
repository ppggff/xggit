package body

import (
	"math"
	"reflect"
	"testing"

	"xggit/internal/filebodyview"
	"xggit/internal/filereading"
	"xggit/internal/stdreader"

	"github.com/egoist/mygo/ui/editor"
)

func sourceForPlacement(t *testing.T) State {
	t.Helper()
	model, err := filereading.New(filebodyview.NewDocument(filebodyview.DocumentValues{Source: "text", SourcePath: "a.txt"}, editor.FilePatch{}, nil), true)
	if err != nil {
		t.Fatal(err)
	}
	return New().WithModel(model)
}

func TestPoseTextBoundsAndNativeOwnership(t *testing.T) {
	s := sourceForPlacement(t)
	if s.textLength("source") != 4 || s.textLength("old") != -1 || New().textLength("source") != -1 {
		t.Fatal("wrong length")
	}
	var r filebodyview.Reading
	r.Code = stdreader.ReadingState{X: 1, Y: 2, AnchorLine: 2, AnchorOffset: -1, Selections: []editor.Selection{{Anchor: 4, Head: 0}}, Find: "foreign"}
	if !s.AcceptsPose(r, 1, 0) || s.AcceptsPose(r, -1, 0) || s.AcceptsPose(r, 1, float32(math.Inf(1))) {
		t.Fatal("valid text or image bounds")
	}
	bad := []stdreader.ReadingState{{X: -1}, {Y: math.NaN()}, {X: float32(math.Inf(-1))}, {AnchorOffset: math.Inf(1)}, {AnchorOffset: math.NaN()}, {AnchorLine: -1}}
	for _, selection := range []editor.Selection{{Anchor: -1}, {Head: -1}, {Anchor: 5}, {Head: 5}} {
		bad = append(bad, stdreader.ReadingState{Selections: []editor.Selection{selection}})
	}
	for _, v := range bad {
		if s.AcceptsPose(filebodyview.Reading{Code: v}, 0, 0) {
			t.Fatalf("invalid position %#v", v)
		}
	}
	old := s.Reading()
	old.Code.Find, old.Code.Folds = "keep", [][2]int{{1, 2}}
	s = s.WithReading(old)
	next := s.WithPose("source", r, 7, 8)
	r.Code.Selections[0].Head = 3
	got := next.Reading().Code
	if got.Find != "keep" || len(got.Folds) != 1 || got.X != 1 || got.Y != 2 || got.AnchorLine != 2 || got.AnchorOffset != -1 || len(got.Selections) != 1 || got.Selections[0].Head != 0 || next.X() != 7 || next.Y() != 8 || !reflect.DeepEqual(old, s.Reading()) {
		t.Fatal("text placement overwrote a command or aliased a report", got)
	}
	if !reflect.DeepEqual(s.ReadingAt("diff", r), old) {
		t.Fatal("foreign diff changed text")
	}
	if empty := New().WithPose("image", r, 2, 3); empty.X() != 2 || empty.Y() != 3 || !reflect.DeepEqual(empty.Reading(), filebodyview.Reading{}) {
		t.Fatal("image retained native text")
	}
}
func TestPoseDiffChecksBothSidesAndRetainsExpansion(t *testing.T) {
	patch := editor.FilePatch{Hunks: []editor.PatchHunk{{OldStart: 1, NewStart: 1, OldLines: 1, NewLines: 1, Lines: []string{"-x", "+y"}}}}
	model, err := filereading.New(filebodyview.NewDocument(filebodyview.DocumentValues{HasPatch: true}, patch, nil), false)
	if err != nil {
		t.Fatal(err)
	}
	s := New().WithModel(model)
	old := s.Reading()
	old.Diff.Revealed = [][2]int{{1, 4}}
	old.Diff.Sides[0].Find = "kept"
	s = s.WithReading(old)
	r := model.Reading()
	r.Diff.Y, r.Diff.HasSelection, r.Diff.OldActive = 45, true, true
	for i, side := range []string{"old", "new"} {
		r.Diff.Sides[i].X = float32(4 + i)
		r.Diff.Sides[i].Selections = []editor.Selection{{Head: s.textLength(side) + 1}}
		if s.AcceptsPose(r, 0, 0) {
			t.Fatal("accepted overshoot", side)
		}
		r.Diff.Sides[i].Selections[0].Head--
	}
	if !s.AcceptsPose(r, 0, 0) {
		t.Fatal("missed end of side")
	}
	got := s.WithPose("diff", r, 0, 0).Reading().Diff
	r.Diff.Sides[1].Selections[0].Head++
	if got.Y != 45 || !got.OldActive || !got.HasSelection || !reflect.DeepEqual(got.Revealed, old.Diff.Revealed) || got.Sides[0].Find != "kept" || got.Sides[0].X != 4 || got.Sides[1].X != 5 || got.Sides[1].Selections[0].Head != s.textLength("new") {
		t.Fatal("diff placement", got)
	}
	r.Diff.Sides[1].Selections = nil
	r.Diff.Y = math.Inf(1)
	if s.AcceptsPose(r, 0, 0) {
		t.Fatal("nonfinite list position")
	}
}
