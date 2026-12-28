package cli

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"xggit/internal/automation"
	"xggit/internal/collaboration"
	"xggit/internal/filebodyview"
	"xggit/internal/filereading"
	"xggit/internal/sourceread"

	"github.com/egoist/mygo/ui/editor"
)

func TestSelectionUsesTheInstalledIndexAndOriginalLineNumbers(t *testing.T) {
	patch := editor.FilePatch{OldName: "file", NewName: "file", Hunks: []editor.PatchHunk{
		{OldStart: 2, NewStart: 5, OldLines: 2, NewLines: 2, Lines: []string{"-旧", "+新", " body"}},
		{OldStart: 9, NewStart: 12, OldLines: 1, NewLines: 1, Lines: []string{" tail"}},
	}}
	doc := filebodyview.NewDocument(filebodyview.DocumentValues{Source: "文\r\nsecond\rthird\n", SourcePath: "file", HasPatch: true}, patch, nil).WithMutableReading(true, nil, nil)
	model, err := filereading.New(doc, true)
	if err != nil {
		t.Fatal(err)
	}
	r := Reading{Model: model, Preview: 1, Path: "file", Revision: strings.Repeat("a", 40)}
	for kind, side := range map[string]string{"file": "source", "diff-old": "old", "diff-new": "new"} {
		got, ok := r.Snapshot(kind)
		before, err := model.Text(side)
		want := editor.NewBuffer(before).Snapshot()
		if !ok || err != nil || got.String() != want.String() || got.LineCount() != want.LineCount() {
			t.Fatal(kind, err)
		}
		for offset := 0; offset <= want.Len(); offset++ {
			if got.LineOf(offset) != want.LineOf(offset) {
				t.Fatal(kind, offset)
			}
		}
	}
	if _, ok := r.Snapshot("unknown"); ok {
		t.Fatal("unknown side")
	}
	if _, ok := (Reading{}).Snapshot("file"); ok {
		t.Fatal("nil model")
	}
	if _, ok := model.TextSnapshot("missing"); ok {
		t.Fatal("invalid buffer")
	}
	var v filebodyview.Reading
	if got := r.Selections(v); len(got) != 0 {
		t.Fatal(got)
	}
	v.Code.Selections = []editor.Selection{{Anchor: 4, Head: 0}, {Anchor: 4, Head: 4}}
	spans := r.Selections(v)
	if !slices.Equal(spans, []Span{{"source", 1, 1}}) {
		t.Fatal(spans)
	}
	ref, view, ok := r.SelectionReference(spans[0], ViewTarget{Kind: "source"}, nil, nil)
	if !ok || view.Side != "source" || ref.Anchor.OID != r.Revision || ref.Anchor.Context == "" {
		t.Fatal(view, ok)
	}
	for _, rev := range []string{"INDEX", "WORKTREE", "invalid"} {
		r.Revision = rev
		ref, _, ok := r.SelectionReference(spans[0], ViewTarget{}, func() string { return "/repo" }, nil)
		if rev == "invalid" {
			if ok {
				t.Fatal("unpinned source")
			}
			continue
		}
		if !ok || ref.Target.Worktree != "/repo" || ref.Target.SourceDigest == "" || ref.Target.Version != strings.ToLower(rev) {
			t.Fatal(ref, ok)
		}
	}
	r.Path = "../escape"
	if _, _, ok := r.SelectionReference(spans[0], ViewTarget{}, nil, nil); ok {
		t.Fatal("unexpected path")
	}
	for range 20 {
		v.Code.Selections = append(v.Code.Selections, editor.Selection{Head: 1})
	}
	if len(r.Selections(v)) != 16 {
		t.Fatal("selection cap")
	}
	r.Blocked = true
	if r.Selections(v) != nil {
		t.Fatal("read hidden file")
	}
	r.Preview = 0
	v.Diff.Sides[0].Selections = []editor.Selection{{Head: 1}}
	if r.Selections(v) != nil {
		t.Fatal("read hidden patch text")
	}
	r.Blocked = false
	if got := r.Selections(v); !slices.Equal(got, []Span{{"old", 2, 2}}) {
		t.Fatal(got)
	}
	if got := (Reading{}).Selections(v); len(got) != 0 {
		t.Fatal("missing model", got)
	}
	v.Diff.Sides[1].Selections = slices.Repeat([]editor.Selection{{Head: 1}}, 18)
	if got := r.Selections(v); len(got) != 16 || got[0].Side != "old" || got[15].Side != "new" {
		t.Fatal(got)
	}
	v.Diff.HasSelection = true
	v.Diff.Selected = editor.DiffLineRange{Side: editor.DiffNew, Start: 0, End: 1}
	if got := r.Selections(v); !slices.Equal(got, []Span{{"new", 5, 6}}) {
		t.Fatal(got)
	}
	if _, ok := r.diffSpan(true, 0, 2); ok {
		t.Fatal("crossed a hunk gap")
	}
	if _, ok := r.diffSpan(false, 0, 8); ok {
		t.Fatal("outside reader")
	}
	oid := strings.Repeat("c", 40)
	anchor := collaboration.Anchor{Kind: "line", Path: "f", Side: "new", Line: 5, EndLine: 6, OID: oid, Old: oid, New: oid, Context: "line"}
	for _, mutable := range []bool{false, true} {
		if mutable {
			anchor.Worktree = "/repo"
		}
		ref, target, ok := r.SelectionReference(Span{"new", 5, 6}, ViewTarget{Kind: "diff"}, nil, func() (collaboration.Anchor, error) { return anchor, nil })
		if !ok || target.Side != "new" || !ref.Target.PinLine || ref.Target.Anchor != anchor || (ref.Anchor == anchor) == mutable {
			t.Fatal(mutable, ref, target)
		}
	}
	bad := func() (collaboration.Anchor, error) { return collaboration.Anchor{}, errors.New("expired") }
	if _, _, ok := r.SelectionReference(Span{Side: "old"}, ViewTarget{}, nil, bad); ok {
		t.Fatal("failed anchor")
	}
}
func TestSelectedTargetsShareTheRangeBudget(t *testing.T) {
	var refs ReferenceBook
	identities, requests := 0, 0
	targets := refs.SelectedTargets("i", "r", SourceBinding{}, 1, []Span{{"old", 1, 1}, {"new", 2, 18 * automation.CLISourceLines}}, func() string { identities++; return "doc" }, func(s Span) (sourceread.Reference, ViewTarget, bool) {
		requests++
		return sourceread.Reference{}, ViewTarget{Side: s.Side, Start: s.Start, End: s.End}, s.Side == "new"
	})
	if identities != 1 || requests != 16 || len(targets) != 15 || targets[14].End != 1+15*automation.CLISourceLines {
		t.Fatal(identities, requests, len(targets))
	}
}
