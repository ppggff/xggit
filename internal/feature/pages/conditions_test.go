package pages

import (
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

func TestPageOpeningUsesOnlyRelevantSelections(t *testing.T) {
	f := OpeningFacts{Visible: 2, Row: 1, Selected: 2, SearchMarks: 1, RestorePending: true, RestoreUnfinished: true, Reading: true, DetailPending: true, Regexp: true, Covered: true, EmptyTree: "empty"}
	p := NewState("page", "", pagekind.Search).WithPath("p").WithFile(gitread.File{Mode: "160000"}).WithComparison(gitread.Comparison{Old: "a", New: "b"})
	want := Conditions{Search: true, Marked: true, HistoryRow: true, Pair: true, CurrentPath: "p", Module: true, RestorePending: true, RestoreUnfinished: true, Reading: true, DetailPending: true, Regexp: true, Covered: true, EmptyTree: "empty"}
	if v := p.OpeningConditions(f, nil); v != want {
		t.Fatal(v)
	}
	f.Row = 2
	f.Selected = 1
	h := p.WithKind(pagekind.History).WithFile(gitread.File{})
	v := h.OpeningConditions(f, func() bool { return false })
	if v.Marked || v.HistoryRow || v.Pair || v.Search || !v.History || v.Module {
		t.Fatal(v)
	}
	f.Row = -1
	f.ModuleBody = true
	if v = h.OpeningConditions(f, func() bool { return true }); v.HistoryRow || !v.Marked || !v.Module {
		t.Fatal(v)
	}
	f.Selected = 2
	if v = h.WithKind(pagekind.Todo).WithComparison(gitread.Comparison{New: "b"}).OpeningConditions(f, nil); v.Search || v.History || v.Marked || v.Pair {
		t.Fatal(v)
	}
}
func TestNavigationUsesTheDisplayedSideAndDetachedFile(t *testing.T) {
	pair := gitread.Comparison{Old: "a", New: "b"}
	p := NewState("p", "", pagekind.Compare).WithSide(1).WithPath("new").WithSource("rev", "path").WithComparison(pair).WithFile(gitread.File{Path: "chosen"})
	repo := &gitread.Repo{}
	got := p.NavigationFile(repo, true)
	if got.Side != 0 || got.File.Path != "chosen" || got.Comparison != pair || got.Repo != repo || got.Current != "new" || got.Source != "rev" {
		t.Fatal(got)
	}
	if p.FileNavigationSide(false) != 1 || p.WithScope("conflicts").FileNavigationSide(true) != 1 || p.WithPreview(1).FileNavigationSide(true) != 1 {
		t.Fatal("side")
	}
	other := p.LocationFor(repo, gitread.File{Path: "list"}, 1)
	if other.File.Path != "list" || other.Side != 1 || p.File().Path != "chosen" {
		t.Fatal(other)
	}
}
