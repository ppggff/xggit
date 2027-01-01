package filereading

import (
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/filebodyview"
	"xggit/internal/readingcontrol"
	"xggit/internal/stdreader"
)

func spoilDetachedReading(r filebodyview.Reading) {
	for _, side := range []stdreader.ReadingState{r.Code, r.Diff.Sides[0], r.Diff.Sides[1]} {
		if len(side.Selections) != 0 {
			side.Selections[0].Head = 909
		}
		if len(side.FindScope) != 0 {
			side.FindScope[0].Anchor = 909
		}
		if len(side.Folds) != 0 {
			side.Folds[0][0] = 909
		}
		if side.GoToOrigin != nil {
			side.GoToOrigin.Y = 909
		}
	}
	if len(r.Diff.Revealed) != 0 {
		r.Diff.Revealed[0][0] = 909
	}
}

func TestFileReadingCopiesNeverAliasSourceSidesOrInstalledState(t *testing.T) {
	m, err := New(fixtureDocument(), true)
	if err != nil {
		t.Fatal(err)
	}
	pose := readingWithSelections(8)
	m.Install(pose)
	spoilDetachedReading(pose)
	want := readingWithSelections(8)
	if !reflect.DeepEqual(m.Reading(), want) {
		t.Fatal("installation retained caller data")
	}
	pose = m.Reading()
	spoilDetachedReading(m.Reading())
	clone := m.Clone()
	spoilDetachedReading(clone.reading)
	check := func() {
		t.Helper()
		if !reflect.DeepEqual(pose, want) || !reflect.DeepEqual(m.Reading(), want) {
			t.Fatal("shared reading values")
		}
	}
	check()
	if _, err := m.PlanReaderChange("missing", readingcontrol.Request{Mode: "goto.apply", HasLine: true}, pose, DiffOptions{}); err == nil {
		t.Fatal("missing side became a line draft")
	}
	if _, err := m.PlanReaderChange("source", readingcontrol.Request{Mode: "invalid"}, pose, DiffOptions{}); err == nil {
		t.Fatal("unsupported control created a change")
	}
	for _, target := range []string{"source", "old", "new"} {
		view, err := m.ReaderView(target, pose)
		if err != nil {
			t.Fatal(target, err)
		}
		spoilDetachedReading(filebodyview.Reading{Code: view.Reading})
		check()
		for _, line := range []string{"4", "invalid"} {
			req := readingcontrol.Request{Mode: "goto.apply", Line: line, HasLine: true}
			after, err := m.PlanReader(target, req, pose, DiffOptions{})
			if (err == nil) != (line == "4") {
				t.Fatal(target, line, err)
			}
			change, prepareErr := m.PlanReaderChange(target, req, pose, DiffOptions{})
			from, _ := m.ReaderView(target, pose)
			to, _ := m.ReaderView(target, after)
			if prepareErr != nil || (change.ControlError == nil) != (err == nil) || !reflect.DeepEqual(change.Pose, after) || !reflect.DeepEqual(change.Before, from) || !reflect.DeepEqual(change.After, to) {
				t.Fatal("transition differs from separate projections", target, line, prepareErr, change.ControlError)
			}
			spoilDetachedReading(change.Pose)
			spoilDetachedReading(filebodyview.Reading{Code: change.Before.Reading})
			spoilDetachedReading(filebodyview.Reading{Code: change.After.Reading})
			check()
			for _, other := range []string{"source", "old", "new"} {
				if target != other && !reflect.DeepEqual(sideReading(after, other), sideReading(want, other)) {
					t.Fatal("other side changed", target, other)
				}
			}
			spoilDetachedReading(after)
			check()
		}
	}
	for _, index := range []int{-1, 0, 1, 2} {
		after, err := m.PlanHunk(index, pose)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(after.Diff.Sides[1].Folds, want.Diff.Sides[1].Folds) || !reflect.DeepEqual(after.Diff.Sides[1].FindScope, want.Diff.Sides[1].FindScope) {
			t.Fatal("lost active-side data", index)
		}
		spoilDetachedReading(after)
		check()
	}
	empty := filebodyview.Reading{Code: stdreader.ReadingState{Selections: []editor.Selection{}, FindScope: []editor.Selection{}, Folds: [][2]int{}}}
	empty.Diff.Revealed = [][2]int{}
	m.Install(empty)
	if got := m.Reading(); !reflect.DeepEqual(got, filebodyview.Reading{}) {
		t.Fatal("changed empty-value normalization")
	}
}
