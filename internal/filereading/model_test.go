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
