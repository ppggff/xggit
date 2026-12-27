package detail

import (
	"testing"
	"xggit/internal/gitread"
)

func TestLabelsDistinguishParentsAndKeepImplicitComparisonShort(t *testing.T) {
	parents := []string{"aaa1", "aaa2", "aa3"}
	if ParentID("aaa1", parents, 2) != "aaa1" || ParentID("aa3", parents, 2) != "aa3" || ParentID("a", parents, 7) != "a" || ParentID("aaa1", parents[:1], 2) != "aa" {
		t.Error("ambiguous parent")
	}
	short := func(s string) string { return "[" + s + "]" }
	for _, tc := range []struct {
		old, new        string
		show            bool
		parent, parents int
		want            string
	}{
		{"", "n", true, 1, 2, "[n]"}, {"o", "n", false, 0, 1, "[n]"}, {"o", "n", true, 0, 1, "[o] → [n]"}, {"o", "m", false, 0, 1, "[o] → [m]"},
		{"o", "n", false, 1, 1, "[o] → [n]"}, {"o", "n", false, 0, 2, "[o] → [n]"},
	} {
		pair := gitread.Comparison{Old: tc.old, New: tc.new}
		c := gitread.Commit{OID: "n", Parents: make([]string, tc.parents)}
		if got := ComparisonLabel(pair, c, tc.parent, tc.show, short); got != tc.want {
			t.Error(tc, got)
		}
	}
}
