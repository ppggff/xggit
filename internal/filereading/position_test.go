package filereading

import (
	"reflect"
	"testing"

	"xggit/internal/filebodyview"

	"github.com/egoist/mygo/ui/editor"
)

func TestPositionPreservesUnspecifiedLineAndMapsBothSides(t *testing.T) {
	m, err := New(fixtureDocument(), true)
	if err != nil {
		t.Fatal(err)
	}
	before := m.Reading()
	before.Diff.OldActive = false
	before.Code.Find = "keep"
	before.Code.Selections = []editor.Selection{{Head: 3}}
	opts := DiffOptions{ContextLines: 3}
	old, err := m.PlanPosition("old", 0, before, opts)
	want := before
	want.Diff.OldActive = true
	if err != nil || !old.Reposition || old.Reveal || !reflect.DeepEqual(old.Reading, want) {
		t.Fatal(old, err)
	}
	for _, side := range []string{"", "source", "old"} {
		if v, err := m.PlanPosition(side, 0, want, opts); err != nil || v.Reposition {
			t.Fatal(side, v, err)
		}
	}
	if v, err := m.PlanPosition("new", 0, want, opts); err != nil || !v.Reposition || v.Reading.Diff.OldActive {
		t.Error(v, err)
	}
	for _, side := range []string{"old", "new", "source"} {
		v, err := m.PlanPosition(side, 10, before, opts)
		if err != nil || !v.Reposition || !v.Reveal {
			t.Fatal(side, v, err)
		}
	}
	source, err := New(filebodyview.NewDocument(filebodyview.DocumentValues{Source: "abc", SourcePath: "file.go"}, editor.FilePatch{}, nil), true)
	if err != nil {
		t.Fatal(err)
	}
	if v, err := source.PlanPosition("source", 1, source.Reading(), opts); err != nil || !v.Reposition || !v.Reveal || v.Missing {
		t.Error(v, err)
	}
	if v, err := source.PlanPosition("old", 0, source.Reading(), opts); err != nil || v.Reposition {
		t.Error(v, err)
	}
	old.Reading.Code.Selections[0].Head = 1234
	if before.Code.Selections[0].Head == 1234 {
		t.Fatal("borrowed pose")
	}
	var absent *Model
	if v, err := absent.PlanPosition("source", 1, before, opts); err != nil || !v.Missing {
		t.Error(err)
	}
	if v, err := absent.PlanPosition("old", 0, before, opts); err != nil || v.Reposition {
		t.Error(v, err)
	}
	if v, err := m.PlanPosition("old", 51, before, opts); err != nil || !v.Missing {
		t.Error(err)
	}
	if v, err := m.PlanPosition("not-a-side", 1, before, opts); err == nil || v.Missing {
		t.Error(err)
	}
	patch := editor.FilePatch{Hunks: []editor.PatchHunk{{OldStart: 11, NewStart: 20, OldLines: 2, NewLines: 2, Lines: []string{" same", "-old", "+new"}}}}
	d := filebodyview.NewDocument(filebodyview.DocumentValues{HasPatch: true}, patch, nil)
	if DiffRow(d, "old", 12) != 2 || DiffRow(d, "new", 20) != 1 || DiffRow(d, "new", 12) != 0 {
		t.Error("compact coordinates")
	}
}
