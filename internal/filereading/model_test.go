package filereading

import "xggit/internal/stdreader"

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/filebodyview"
	"xggit/internal/readingcontrol"
)

func fixtureDocument() filebodyview.Document {
	lines := []string{}
	source := []string{}
	for i := 1; i <= 50; i++ {
		text := fmt.Sprintf("line %02d cat", i)
		if i == 10 || i == 40 {
			lines = append(lines, "-old "+text, "+new "+text)
			source = append(source, "new "+text)
		} else {
			lines = append(lines, " "+text)
			source = append(source, text)
		}
	}
	patch := editor.FilePatch{OldName: "a.go", NewName: "a.go", Hunks: []editor.PatchHunk{{OldStart: 1, OldLines: 50, NewStart: 1, NewLines: 50, Lines: lines}}}
	headers := []editor.PatchHunk{{OldStart: 10, OldLines: 1, NewStart: 10, NewLines: 1, Section: "original first"}, {OldStart: 40, OldLines: 1, NewStart: 40, NewLines: 1, Section: "original second"}}
	return filebodyview.NewDocument(filebodyview.DocumentValues{Source: strings.Join(source, "\n"), SourcePath: "a.go", HasPatch: true, FullPatch: true}, patch, headers)
}
func TestCanonicalPlanKeepsBusinessValuesDetachedAndQueriesPure(t *testing.T) {
	model, err := New(fixtureDocument(), true)
	if err != nil {
		t.Fatal(err)
	}
	query := "cat"
	on := true
	before := model.Reading()
	after, err := model.PlanReader("source", readingcontrol.Request{Mode: "find.edit", Query: &query, CaseSensitive: &on}, before, DiffOptions{ContextLines: 3})
	if err != nil || after.Code.Find != "cat" || !after.Code.CaseSensitive || !reflect.DeepEqual(model.Reading(), before) {
		t.Fatal("preparation changed canonical state", err)
	}
	model.Install(after)
	installed := model.Reading()
	installed.Code.Selections[0].Head = 9999
	if model.Reading().Code.Selections[0].Head == 9999 {
		t.Fatal("reading leaked a mutable selection")
	}
	before = model.Reading()
	for i := 0; i < 2; i++ {
		view, err := model.ReaderView("source", before)
		if err != nil || view.Matches != 50 || view.FindError != "" {
			t.Fatal("actual matches", view, err)
		}
	}
	if !reflect.DeepEqual(before, model.Reading()) {
		t.Fatal("query changed business scope or selection")
	}
	clone := model.Clone()
	changed := clone.Reading()
	changed.Code.Find = "clone only"
	clone.Install(changed)
	if model.Reading().Code.Find != "cat" {
		t.Fatal("page snapshot shares writable reading")
	}
}
func TestCanonicalDiffNavigationPreservesOriginalGitRangesAndNativeSemantics(t *testing.T) {
	for _, side := range []editor.DiffSide{editor.DiffOld, editor.DiffNew} {
		t.Run(fmt.Sprint(side), func(t *testing.T) {
			document := fixtureDocument()
			model, err := New(document, true)
			if err != nil {
				t.Fatal(err)
			}
			patch, _ := document.Patch()
			expected := &stdreader.DiffState{DynamicHunks: true, DiffState: editor.DiffState{ContextLines: 3}}
			expected.SetFullPatch(patch)
			expected.SetFullPatchHeaders(document.Headers())
			control := expected.ReadingControl(side)
			line := "25:3"
			control.ConfigureGoTo(&line)
			if !control.ApplyGoTo() {
				t.Fatal("oracle")
			}
			target := "new"
			if side == editor.DiffOld {
				target = "old"
			}
			after, err := model.PlanReader(target, readingcontrol.Request{Mode: "goto.apply", Line: line, HasLine: true}, model.Reading(), DiffOptions{ContextLines: 3, Dynamic: true})
			if err != nil {
				t.Fatal(err)
			}
			oracle := expected.SnapshotReading()
			if !reflect.DeepEqual(after.Diff.Revealed, oracle.Revealed) || !reflect.DeepEqual(after.Diff.Sides[int(side)].Selections, oracle.Sides[int(side)].Selections) || after.Diff.OldActive != (side == editor.DiffOld) {
				t.Fatal("domain navigation differs from original SDK selection/ranges", after.Diff, oracle)
			}
			derived, err := model.DiffView(after, DiffOptions{ContextLines: 3, Dynamic: true})
			if err != nil || len(derived.Headers) != 2 || !strings.Contains(derived.Headers[0], "original first") {
				t.Fatal("original Git metadata was recomputed", derived.Headers, err)
			}
		})
	}
}
func TestCanonicalInvalidGoToRetainsOnlyExplicitDraftPrefix(t *testing.T) {
	model, err := New(fixtureDocument(), true)
	if err != nil {
		t.Fatal(err)
	}
	before := model.Reading()
	after, err := model.PlanReader("source", readingcontrol.Request{Mode: "goto.apply", Line: "invalid draft", HasLine: true}, before, DiffOptions{})
	if err == nil || after.Code.GoToText != "invalid draft" || !after.Code.GoToOpen || !reflect.DeepEqual(after.Code.Selections, []editor.Selection{{}}) || !reflect.DeepEqual(model.Reading(), before) {
		t.Fatal("failed trailing action lost prepared draft or mutated model", after.Code, err)
	}
	model.Install(after)
	saved := model.Reading()
	model.Install(saved)
	if !reflect.DeepEqual(model.Reading(), saved) {
		t.Fatal("snapshot installation replayed a navigation")
	}
}

func TestFindSummaryCacheSeparatesSidesAndQueries(t *testing.T) {
	m, err := New(fixtureDocument(), true)
	if err != nil {
		t.Fatal(err)
	}
	pose := m.Reading()
	for _, target := range []string{"source", "new", "old"} {
		r := stdreader.ReadingState{Find: "new line", FindOpen: true}
		putSide(&pose, target, r)
		v, err := m.ReaderView(target, pose)
		want := 2
		if target == "old" {
			want = 0
		}
		if err != nil || v.Matches != want {
			t.Fatal(target, v.Matches, err)
		}
		r.Regex, r.Find = true, "["
		putSide(&pose, target, r)
		v, err = m.ReaderView(target, pose)
		if err != nil || v.FindError == "" || v.Matches != 0 {
			t.Fatal("old result reused for invalid regex", target, v, err)
		}
	}
}

func TestDiffRangeCacheFollowsValuesAndDetachesBoundaries(t *testing.T) {
	m, err := New(fixtureDocument(), false)
	if err != nil {
		t.Fatal(err)
	}
	pose := m.Reading()
	pose.Diff.Revealed = [][2]int{{0, 1}}
	opts := DiffOptions{ContextLines: 3, Dynamic: true}
	view := func() DiffView {
		v, err := m.DiffView(pose, opts)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	first := view()
	if len(first.Regions) != 3 || first.Regions[0].HiddenStart != 2 || len(first.Visible) != 2 ||
		first.Visible[0].After == nil || first.Visible[1].Before == nil || first.Added != 2 || first.Deleted != 2 {
		t.Fatal(first)
	}
	want := view()
	first.Regions[0].HiddenStart = -9
	first.Visible[0].After.HiddenLines = -1
	first.Headers[0] = "edited"
	if first.Visible[1].Before.HiddenLines < 0 || first.Regions[1].HiddenLines < 0 || !reflect.DeepEqual(want, view()) {
		t.Fatal("snapshot shares a writable gap, header or cache")
	}
	clone := m.Clone()
	clone.rangeOptions.Revealed[0][1] = 9
	clone.cache.Visible[0].After.HiddenLines = -5
	clone.cache.Headers[0] = ""
	clone.hunks[0].NewStart = -1
	if m.rangeOptions.Revealed[0][1] != 1 || m.Hunks()[0].NewStart != 9 || !reflect.DeepEqual(want, view()) {
		t.Fatal("clone shares model cache")
	}

	pose.Diff.Revealed[0][1] = 4 // same slice and length, new contents
	if v := view(); len(v.Regions) != 3 || v.Regions[0].HiddenStart != 5 || v.Regions[0].HiddenLines != 1 {
		t.Fatal("reveal contents", v)
	}
	opts.Dynamic = false
	if v := view(); len(v.Regions) != 2 || v.Regions[0].First {
		t.Fatal("static one-line gap", v)
	}
	opts.ContextLines = 14
	if v := view(); len(v.Regions) != 0 || len(v.Visible) != 1 {
		t.Fatal("context", v)
	}
	opts.ContextLines = 3
	pose.Diff.ExpandUnchanged = true
	if v := view(); len(v.Regions) != 0 || len(v.Visible) != 1 || v.Visible[0].NewEnd != 50 || v.Visible[0].OldStart != 0 {
		t.Fatal("expanded", v)
	}
	pose.Diff.ExpandUnchanged = false
	pose.Diff.Revealed[0][1] = 1
	opts.Dynamic = true
	if !reflect.DeepEqual(want, view()) || !reflect.DeepEqual(m.Reading(), filebodyview.Reading{}) {
		t.Fatal("query affected canonical reading")
	}
}

func TestDiffCurrentAndPlannedHunkUseOriginalSide(t *testing.T) {
	for _, tc := range []struct {
		name string
		h    editor.PatchHunk
	}{
		{"add", editor.PatchHunk{NewStart: 1, NewLines: 1, Lines: []string{"+"}}},
		{"delete", editor.PatchHunk{OldStart: 1, OldLines: 1, Lines: []string{"-"}}},
		{"last deletion", editor.PatchHunk{OldStart: 1, NewStart: 1, OldLines: 3, NewLines: 2, Lines: []string{" a", " b", "-c"}}},
		{"last insertion", editor.PatchHunk{OldStart: 1, NewStart: 1, OldLines: 2, NewLines: 3, Lines: []string{" a", " b", "+c"}}},
		{"separated", editor.PatchHunk{OldStart: 1, NewStart: 1, OldLines: 6, NewLines: 6, Lines: []string{" a", "-b", "+B", " c", " d", "-e", "+E", " f"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			patch := editor.FilePatch{Hunks: []editor.PatchHunk{tc.h}}
			for _, full := range []bool{false, true} {
				doc := filebodyview.NewDocument(filebodyview.DocumentValues{HasPatch: true, FullPatch: full}, patch, patch.Hunks)
				m, err := New(doc, false)
				if err != nil {
					t.Fatal(err)
				}
				for _, old := range []bool{false, true} {
					side, buf := editor.DiffNew, m.next
					if old {
						side, buf = editor.DiffOld, m.old
					}
					pose := m.Reading()
					pose.Diff.OldActive = old
					pose.Diff.Revealed = [][2]int{{0, 0}}
					pose.Diff.Sides[1-side].Selections = []editor.Selection{{Head: 1}}
					before := copyReading(pose)
					for index := -1; index <= len(m.hunks); index++ {
						got, err := m.PlanHunk(index, pose)
						if err != nil {
							t.Fatal(err)
						}
						want := copyReading(pose)
						if index >= 0 && index < len(m.hunks) {
							h := m.hunks[index]
							line := h.NewStart
							if old {
								line = h.OldStart
							}
							offset := buf.Offset(editor.Pos{Line: line})
							want.Diff.Sides[side].Selections = []editor.Selection{{Anchor: offset, Head: offset}}
							if i, inside := m.CurrentHunk(got, 0); !inside || i != index {
								t.Fatalf("full=%t old=%t index=%d got %d %t", full, old, index, i, inside)
							}
						}
						if !reflect.DeepEqual(want, got) {
							t.Fatal("changed non-target reading", got, want)
						}
						got.Diff.Revealed[0][0] = 3
						got.Diff.Sides[1-side].Selections[0].Head = 7
						if !reflect.DeepEqual(before, pose) {
							t.Fatal("planned reading leaked into input")
						}
					}
					v, err := m.DiffView(pose, DiffOptions{})
					if err != nil || len(v.Headers) != 1 || !full && (v.Regions != nil || v.Visible != nil) {
						t.Fatal("full/compact metadata", full, v, err)
					}
				}
			}
		})
	}
}

func TestDiffCurrentHunkTracksCursorEvenOnCacheHit(t *testing.T) {
	m, err := New(fixtureDocument(), false)
	if err != nil {
		t.Fatal(err)
	}
	pose := m.Reading()
	pose.Diff.OldActive = true
	pose.Diff.Sides[1].Selections = []editor.Selection{{Head: m.next.Offset(editor.Pos{Line: 9})}}
	for _, tc := range []struct {
		line, index int
		inside      bool
	}{{0, -1, false}, {9, 0, true}, {10, 0, false}, {38, 0, false}, {39, 1, true}, {49, 1, false}} {
		pose.Diff.Sides[0].Selections = []editor.Selection{{Head: 0}, {Head: m.old.Offset(editor.Pos{Line: tc.line})}}
		v, err := m.DiffView(pose, DiffOptions{})
		if err != nil || v.Current != tc.index || v.Inside != tc.inside {
			t.Fatal(tc, v.Current, v.Inside, err)
		}
		if i, ok := m.CurrentHunk(pose, 1); i != 0 || !ok {
			t.Fatal("unified layout must use new side", i, ok)
		}
	}
	m, err = New(filebodyview.Document{}, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.DiffView(pose, DiffOptions{}); err == nil {
		t.Fatal("missing patch view")
	}
	if _, err := m.PlanHunk(0, pose); err == nil {
		t.Fatal("missing patch plan")
	}
	if i, ok := m.CurrentHunk(pose, 0); i != -1 || ok {
		t.Fatal("missing patch position", i, ok)
	}
}

// Test-only mutation for checking independence between documents.
func (m *Model) Install(value filebodyview.Reading) { m.reading = copyReading(value) }
