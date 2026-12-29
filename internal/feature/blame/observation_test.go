package blame

import (
	"testing"
	"xggit/internal/pagekind"
	"xggit/internal/tablecolumns"
)

func TestNavigationOnlyReadsLiveBlame(t *testing.T) {
	s := New()
	if s.PageNavigation(pagekind.History, nil, nil) != nil || PageColumns(pagekind.History, tablecolumns.Columns{}) != nil || PageColumns(pagekind.Blame, tablecolumns.Columns{}) == nil {
		t.Fatal("wrong page")
	}
	v := s.PageNavigation(pagekind.Blame, func() (string, string) { return "lines", "selection" }, func(yield func(string, string) bool) {
		if yield("abc", "id") {
			t.Fatal("continued after first open")
		}
	})
	if v.ProjectionToken != "lines" || v.SelectionToken != "selection" || v.OpeningCommit != "abc" || v.OpenRequestID != "id" {
		t.Fatal(v)
	}
}
