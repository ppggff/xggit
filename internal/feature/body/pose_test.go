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

func TestVisitViewportMatchesEachDocumentAndKeepsItsOwnControls(t *testing.T) {
	a := sourceForPlacement(t)
	first := stdreader.ReadingState{Find: "visit", Folds: [][2]int{{1, 2}}, Selections: []editor.Selection{{Head: 1}}}
	saved := Documents{Code: &first}
	if got, moved := saved.AtViewport(a, Viewport{}, "source"); moved || got.Code != &first {
		t.Fatal("an unmounted document reset its checkpoint")
	}
	live := a.Reading()
	live.Code.Find = "current"
	live.Code.X, live.Code.Y, live.Code.AnchorLine, live.Code.AnchorOffset = 3, 22, 1, 1.5
	live.Code.Selections = []editor.Selection{{Head: 2}}
	ready := a.WithReading(live).WithPose("source", live, 0, 0)
	visit, moved := saved.AtViewport(ready, Viewport{}, "source")
	if !moved || visit.Code.Find != "visit" || visit.Code.Y != 22 || visit.Code.AnchorOffset != 1.5 || visit.Code.Selections[0].Head != 2 || !reflect.DeepEqual(visit.Code.Folds, first.Folds) {
		t.Fatal("source visit", visit.Code)
	}
	if _, changed := visit.AtViewport(ready, Viewport{}, "source"); changed || visit.Revisit(ready, Viewport{}, "source").Reposition {
		t.Fatal("unchanged snapshot moved")
	}
	back := saved.Revisit(ready, Viewport{}, "source")
	if !back.Reposition || back.Reveal || back.Reading.Code.Y != 0 || back.Reading.Code.Find != "current" || back.Reading.Code.Selections[0].Head != 1 {
		t.Fatal("return replayed a command or restored a stale draft", back)
	}
	back.Reading.Code.Selections[0].Head = 4
	visit.Code.Selections[0].Head = 4
	if first.Selections[0].Head != 1 || ready.Reading().Code.Selections[0].Head != 2 {
		t.Fatal("reader selection retained a mutable alias")
	}
	stale := saved
	stale.SourceDigest = "another version"
	if _, moved := stale.AtViewport(ready, Viewport{}, "source"); moved || stale.Revisit(ready, Viewport{}, "source").Reposition || saved.Revisit(State{}, Viewport{}, "source").Reposition {
		t.Fatal("stale source changed position")
	}

	patch := editor.FilePatch{Hunks: []editor.PatchHunk{{OldStart: 1, NewStart: 1, OldLines: 1, NewLines: 1, Lines: []string{"-x", "+y"}}}}
	model, err := filereading.New(filebodyview.NewDocument(filebodyview.DocumentValues{HasPatch: true}, patch, nil), false)
	if err != nil {
		t.Fatal(err)
	}
	current := model.Reading()
	current.Diff.Y, current.Diff.OldActive, current.Diff.HasSelection = 76, true, true
	current.Diff.Sides[0].Find = "current"
	current.Diff.Sides[1].Selections = []editor.Selection{{Head: 1}}
	compare := New().WithModel(model).WithReading(current)
	earlier := stdreader.DiffReadingState{Revealed: [][2]int{{2, 4}}}
	earlier.Sides[0].Find = "saved"
	d := Documents{Diff: &earlier}
	changed, ok := d.AtViewport(compare, Viewport{}, "diff")
	if !ok || changed.Diff.Y != 76 || !changed.Diff.OldActive || !changed.Diff.HasSelection || changed.Diff.Sides[0].Find != "saved" || !reflect.DeepEqual(changed.Diff.Revealed, earlier.Revealed) {
		t.Fatal("diff visit", changed.Diff)
	}
	if _, ok = changed.AtViewport(compare, Viewport{}, "diff"); ok || changed.Revisit(compare, Viewport{}, "diff").Reposition {
		t.Fatal("same diff moved")
	}
	restored := d.Revisit(compare, Viewport{}, "diff")
	if !restored.Reposition || restored.Reveal || restored.Reading.Diff.Y != 0 || restored.Reading.Diff.Sides[0].Find != "current" {
		t.Fatal("diff restore", restored)
	}
	changed.Diff.Sides[1].Selections[0].Head = 0
	if compare.Reading().Diff.Sides[1].Selections[0].Head != 1 || earlier.Y != 0 {
		t.Fatal("shared diff viewport")
	}
	d.DiffDigest = "other"
	if _, ok = d.AtViewport(compare, Viewport{}, "diff"); ok || d.Revisit(compare, Viewport{}, "diff").Reposition {
		t.Fatal("changed patch borrowed another visit")
	}
}

func TestPendingRevealBelongsToTheAcceptedCaret(t *testing.T) {
	s := New().WithModel(textModel(t))
	reading := s.Reading()
	reading.Code.Selections = []editor.Selection{{Anchor: 4, Head: 3}}
	for i := range reading.Diff.Sides {
		reading.Diff.Sides[i].Selections = []editor.Selection{{Head: i + 2}}
	}
	first := (Viewport{}).Place(true)
	second := first.Place(true)
	for _, pair := range [][2]uint64{{1, 1}, {2, 1}, {1, 2}, {2, 0}} {
		if got := second.Acknowledge(pair[0], Feedback{Delivery: pair[1]}); got != second {
			t.Fatal("stale or missing feedback consumed the newer request", pair)
		}
	}
	done := second.Acknowledge(2, Feedback{Delivery: 2})
	if done.Version() != 2 || done.Delivery().Kind != "" {
		t.Fatal("current acknowledgement lost or version reused", done)
	}
	if aged, move := second.ReadingDelivery(filereading.Position{}); move || aged != second {
		t.Fatal("no movement invalidated the current delivery")
	}
	for _, target := range []string{"source", "old", "new"} {
		surface := "diff"
		if target == "source" {
			surface = "source"
		}
		reading.Diff.OldActive = target == "old"
		live := s.WithReading(reading)
		d := Documents{}.Capture(live, &reading, second, surface)
		if d.PendingReveal != target {
			t.Fatalf("pending %q, want %q", d.PendingReveal, target)
		}
		pending := SavedReading{}.WithPending(SavedReading{Documents: d})
		if pending.PendingReveal != target || pending.Code == d.Code || pending.Diff == d.Diff {
			t.Fatal("waiting state did not own its target")
		}
		closed, moved := d.AtViewport(live, done, surface)
		if !moved || closed.PendingReveal != "" || d.PendingReveal != target {
			t.Fatal("confirmation at zero is a transition", target)
		}
		if _, again := closed.AtViewport(live, done, surface); again {
			t.Fatal("confirmed viewport changed twice")
		}
		next, updated := closed.AtViewport(live, second, surface)
		if !updated || next.PendingReveal != target {
			t.Fatal("new request for same caret missing")
		}
		if pos := d.Revisit(live, done, surface); !pos.Reposition || !pos.Reveal {
			t.Fatal("warm return forgot request", target)
		}
		if pos := closed.Revisit(live, second, surface); !pos.Reposition || pos.Reveal {
			t.Fatal("warm return retained a superseded request", target)
		}
		if d.Revisit(live, done, "preview").Reveal {
			t.Fatal("non-text preview consumed a reveal")
		}
		view := RestoreView{Surface: surface}
		_, restored := s.RestoredReading(pending, CheckpointTarget{}, CheckpointTarget{}, view, done)
		if restored.Version() != 3 || restored.Delivery().Kind != "reveal" {
			t.Fatal("cold return lost request", target)
		}
		view.SourceDigest, view.DiffDigest = "different", "different"
		if _, stale := s.RestoredReading(pending, CheckpointTarget{}, CheckpointTarget{}, view, second); stale.Delivery().Kind != "" {
			t.Fatal("content changed", target)
		}
		stale := d
		stale.SourceDigest, stale.DiffDigest = "other", "other"
		if stale.Revisit(live, done, surface).Reveal {
			t.Fatal("foreign placement accepted")
		}
		if target != "source" {
			other := *d.Diff
			other.OldActive = !other.OldActive
			d.Diff = &other
			if d.pending(live, surface) {
				t.Fatal("request followed the opposite side")
			}
		}
	}
	for _, pose := range []stdreader.ReadingState{{}, {Selections: []editor.Selection{{Head: 1000000}}}, {Selections: []editor.Selection{{Head: -1}}}} {
		if (Documents{Code: &pose, PendingReveal: "source"}).pending(s, "source") {
			t.Fatal("bad saved caret", pose)
		}
	}
	unknown := Documents{Code: &reading.Code, PendingReveal: "other"}
	if unknown.pending(s, "source") {
		t.Fatal("unrecognized request")
	}
	if d := (Documents{}).Capture(s, &reading, (Update{Configure: true, Edge: "after"}).Delivery(first), "source"); d.PendingReveal != "" {
		t.Fatal("one-shot expansion stored")
	}
}

func TestPendingRevealDoesNotFollowMutableContent(t *testing.T) {
	doc := textModel(t).Document().WithMutableReading(true, []byte("diff"), nil)
	m, err := filereading.New(doc, true)
	if err != nil {
		t.Fatal(err)
	}
	s := New().WithModel(m)
	r := s.Reading()
	r.Code.Selections = []editor.Selection{{Head: 2}}
	r.Diff.Sides[1].Selections = []editor.Selection{{Head: 2}}
	source, patch := doc.ReadingDigests()
	target := CheckpointTarget{Revision: "WORKTREE"}
	target.Target.Scope = "unstaged"
	for _, surface := range []string{"source", "diff"} {
		active := (Viewport{}).Place(true)
		frozen := SavedReading{Documents: Documents{}.Capture(s, &r, active, surface)}
		for _, pair := range [][2]string{{source, patch}, {"changed", patch}, {source, "changed"}, {"", ""}} {
			view := RestoreView{SourceDigest: pair[0], DiffDigest: pair[1], Surface: surface, LiveViewport: true}
			_, result := s.RestoredReading(frozen, target, target, view, active)
			want := surface == "source" && pair[0] == source || surface == "diff" && pair[1] == patch
			if (result.Delivery().Kind == "reveal") != want {
				t.Fatalf("surface=%q digests=%v reveal=%v want=%v", surface, pair, result.Delivery(), want)
			}
		}
	}
}
