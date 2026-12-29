package history

import (
	"strconv"
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

func TestFixedFileWindowSelectsOnlyAnExistingFirstCommit(t *testing.T) {
	s := State{}.FixedWindow(historyread.FixedFileResult{})
	if s.Len() != 0 || s.Selected().Len() != 0 {
		t.Fatal("invented selection")
	}
	q := historyread.FixedFileResult{Commits: []gitread.Commit{{OID: "first"}, {OID: "other"}}, More: true}
	s = s.FixedWindow(q)
	if s.Len() != 2 || !s.More() || s.Row() != 0 || s.Selected().Len() != 1 || !s.Selected().Has("first") {
		t.Fatal("missing first commit")
	}
}

func TestDisplayedDetailRebuildsDetachedSelection(t *testing.T) {
	for _, n := range []int{0, 1, 17, 1024} {
		ids := make([]string, n)
		for i := range ids {
			ids[i] = strconv.Itoa(i)
		}
		source := State{}.WithQuery(gitread.Query{Path: "a", Text: "hidden", Tips: []string{"main"}}).WithFollow(true).Selecting(ids).WithRow(9)
		shown := source.DisplayedDetail()
		if shown.Selected().Len() != n || shown.Selected().Revision() != uint64(n) || !shown.Follow() || shown.query.Text != "" || shown.query.Path != "a" || shown.Row() != 0 {
			t.Fatal(n, shown.query)
		}
		for _, id := range ids {
			if !shown.Selected().Has(id) {
				t.Fatal(n, id)
			}
		}
		source.selected.Clear()
		source.query.Tips[0] = "other"
		if shown.Selected().Len() != n || shown.query.Tips[0] != "main" {
			t.Fatal("shared live page", n)
		}
	}
}
