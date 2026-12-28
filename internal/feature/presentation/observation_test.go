package presentation

import (
	"testing"
	"xggit/internal/pagekind"
)

func TestPaneSizesMatchDisplayedAndDefaultDividers(t *testing.T) {
	v := PaneSizes{Sidebar: 170, History: 410, Files: 90, CommitInfoHeight: 50}
	if v.Size("sidebar") != 170 || v.Size("history") != 410 || v.Size("files") != 90 || v.Size("missing") != 0 {
		t.Fatal(v)
	}
	if got := v.Splits(pagekind.History, 77); got != (PageSplits{Todo: 77, Info: 50, Diff: 50}) {
		t.Fatal(got)
	}
	if got := v.Splits(pagekind.Search, 77); got != (PageSplits{Search: 60, Todo: 77}) {
		t.Fatal(got)
	}
	v.PaneSplit, v.DiffSplit = 100, 40
	if got := v.Splits(pagekind.Todo, 77); got != (PageSplits{Todo: 100}) {
		t.Fatal(got)
	}
	if v.Size("search-results") != 100 || v.Size("diff-sides") != 40 {
		t.Fatal(v)
	}
}
