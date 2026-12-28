package pages

import (
	"testing"
	"xggit/internal/pagekind"
)

func TestRevisionsReadOnlyTheSingleFileTip(t *testing.T) {
	calls := 0
	for _, tc := range []struct {
		k              pagekind.Kind
		n              int
		history, blame string
	}{
		{pagekind.History, 1, "", ""}, {pagekind.Revision, 1, "", ""},
		{pagekind.File, 0, "", ""}, {pagekind.File, 2, "", ""}, {pagekind.File, 1, "tip", ""},
		{pagekind.Blame, 1, "", "source"}, {pagekind.Kind("future"), 1, "", ""},
	} {
		a, b := Revisions(tc.k, "source", tc.n, func(i int) string {
			if i != 0 {
				t.Fatal(i)
			}
			calls++
			return "tip"
		})
		if a != tc.history || b != tc.blame {
			t.Fatal(tc, a, b)
		}
	}
	if calls != 1 {
		t.Fatal("unexpected tip lookup", calls)
	}
}
