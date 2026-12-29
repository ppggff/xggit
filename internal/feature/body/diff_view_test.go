package body

import (
	"fmt"
	"strings"
	"testing"

	"xggit/internal/cmdkernel"
	"xggit/internal/diffreading"
	"xggit/internal/gitread"
	"xggit/internal/readtarget"
)

func TestDiffSourcesPreserveBothSidesAndRenameFallback(t *testing.T) {
	old, next := strings.Repeat("a", 40), strings.Repeat("b", 64)
	v := readtarget.ReadingTarget{Comparison: gitread.Comparison{Old: old, New: next}}
	for _, c := range []struct{ status, path, from, empty, left, right string }{
		{"M", "", "", "", "file", "file"}, {"R100", "new", "old", "", "old", "new"}, {"A", "new", "", "", "", "new"}, {"D", "old", "", "", "old", ""}, {"M", "file", "", old, "", "file"},
	} {
		got := DiffSources(v, gitread.File{Status: c.status, Path: c.path, OldPath: c.from}, "file", c.empty)
		if len(got) != 2 || got[0].Side != "old" || got[0].Revision != old || got[1].Revision != next || got[1].Side != "new" || got[0].Path != c.left || got[1].Path != c.right {
			t.Fatal(c, got)
		}
	}
	if DiffSources(v, gitread.File{}, "", "") != nil {
		t.Fatal("missing path")
	}
	v.Scope = "staged"
	if DiffSources(v, gitread.File{}, "a", "") != nil {
		t.Fatal("scoped comparison")
	}
	v.Scope = ""
	v.Comparison.New = "HEAD"
	if DiffSources(v, gitread.File{}, "a", "") != nil {
		t.Fatal("mutable source")
	}
}

func TestDiffDocumentKeysAndPresentationMatchExistingFormats(t *testing.T) {
	s := sourceForPlacement(t)
	k := DocumentKey{Run: "r", Path: "file", Revision: "head", Version: 34, Comparison: gitread.Comparison{Old: "old", New: "new"}, Mode: 2, Side: 1}
	native := cmdkernel.Key([]any{"r", uint64(16), uint64(34), "file", "head", "source", k.Comparison, 2, 1, "staged"})
	diff := cmdkernel.Key([]any{"r", "p", "file", "head", k.Comparison, uint64(34), fmt.Sprintf("%p", s.Model()), uint64(1), uint64(7), 2, 1})
	if k.Native(16, "source", "staged") != native || k.Diff("p", s.Model(), 1, 7) != diff || k.Diff("p", s.Model(), 2, 7) == diff {
		t.Fatal("document version or side identity changed")
	}
	pose := s.Reading()
	pose.Diff.Revealed = [][2]int{{3, 7}}
	page := Page{State: s, DiffID: diff, DefaultContext: "3", Path: "file", Revision: "head"}
	v := diffreading.State{Revealed: pose.Diff.Revealed}
	if page.DiffTokenAt(pose) != "diff:"+cmdkernel.Key(page.DiffSummary(v)) || page.DiffTokenAt(pose) == page.DiffToken() {
		t.Fatal("revealed regions lost")
	}
	text := func(k string) string { return "[" + k + "]" }
	if ContextLabel("full", text) != "[全文]" || ContextLabel("3", text) != "[3 行]" {
		t.Fatal("translation")
	}
	if got := s.DiffOptions(1, "5"); got.Layout != 1 || got.Dynamic || got.ExpansionLines != diffreading.ExpansionLines || got.ContextLines != 5 {
		t.Fatal(got)
	}
	if New().WithFull(true).DiffOptions(0, "5").ContextLines != -1 {
		t.Fatal("full page")
	}
}
