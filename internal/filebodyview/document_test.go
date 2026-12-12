package filebodyview

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/stdreader"
)

func TestDocumentRetainsOriginalGitChangesWithoutSharedHunks(t *testing.T) {
	patch := editor.FilePatch{OldName: "old.go", NewName: "renamed.go", Hunks: []editor.PatchHunk{{OldStart: 1, OldLines: 1, NewStart: 1, NewLines: 1, Lines: []string{"-original", "+new"}}}}
	headers := []editor.PatchHunk{{OldStart: 1, OldLines: 1, NewStart: 1, NewLines: 1, Section: "original Git section", Lines: []string{"original"}}}
	values := DocumentValues{Source: "new\n", SourcePath: "renamed.go", OldLanguagePath: "old.go", NewLanguagePath: "renamed.go", HasPatch: true, FullPatch: true}
	document := NewDocument(values, patch, headers)
	patch.Hunks[0].Lines[0] = "changed input"
	headers[0].Section = "changed input"
	headers[0].Lines[0] = "changed input"
	got, ok := document.Patch()
	if !ok || got.Hunks[0].Lines[0] != "-original" {
		t.Fatal("input patch escaped")
	}
	got.Hunks[0].Lines[0] = "changed output"
	got.Hunks = nil
	h := document.Headers()
	h[0].Section = "changed output"
	h[0].Lines[0] = "changed output"
	again, _ := document.Patch()
	if again.Hunks[0].Lines[0] != "-original" || document.Headers()[0].Section != "original Git section" || document.Headers()[0].Lines[0] != "original" || document.Values() != values {
		t.Fatal("getter leaked writable Git model")
	}
}

func TestDocumentEOFMarkersFollowOriginalPatch(t *testing.T) {
	patch := editor.FilePatch{Hunks: []editor.PatchHunk{
		{Lines: []string{" kept", "-old", EOFText, "+new", EOFText}},
		{Lines: []string{" shared", EOFText}},
	}}
	doc := NewDocument(DocumentValues{HasPatch: true}, patch, nil)
	clear(patch.Hunks[0].Lines)
	want := []EOFMarker{{Old: true, Line: 1}, {Line: 1}, {Old: true, Line: 2}, {Line: 2}}
	for range 2 {
		got := doc.EOFMarkers()
		if !slices.Equal(got, want) {
			t.Fatalf("file ending changed: %v", got)
		}
		clear(got)
	}
	if len(NewDocument(DocumentValues{}, editor.FilePatch{}, nil).EOFMarkers()) != 0 {
		t.Fatal("a new document retained markers")
	}
}
func TestSnapshotClonesReadingAndPreservesImmutableDocument(t *testing.T) {
	reading := Reading{Code: stdreader.ReadingState{Selections: []editor.Selection{{Head: 3}}, FindScope: []editor.Selection{{Head: 4}}, Folds: [][2]int{{1, 3}}, GoToOrigin: &stdreader.ReadingOrigin{X: 7, Y: 8}}, Diff: stdreader.DiffReadingState{Revealed: [][2]int{{2, 9}}}}
	reading.Diff.Sides[0] = reading.Code
	snapshot := New(Values{Scene: "original"}, Options{}, reading, Document{})
	reading.Code.Selections[0].Head = 99
	reading.Code.GoToOrigin.X = 99
	reading.Diff.Revealed[0][0] = 99
	out := snapshot.Reading()
	if out.Code.Selections[0].Head != 3 || out.Code.GoToOrigin.X != 7 || out.Diff.Sides[0].FindScope[0].Head != 4 || out.Diff.Revealed[0][0] != 2 {
		t.Fatal("snapshot retained caller reading")
	}
	out.Code.Selections[0].Head = 99
	out.Code.GoToOrigin.X = 99
	out.Diff.Sides[0].Folds[0][0] = 99
	again := snapshot.Reading()
	if again.Code.Selections[0].Head != 3 || again.Code.GoToOrigin.X != 7 || again.Diff.Sides[0].Folds[0][0] != 1 {
		t.Fatal("getter leaked mutable reading")
	}
}
