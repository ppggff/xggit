package detail

import (
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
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
		v := PageLabel{Kind: pagekind.History, CommitID: c.OID, Parent: tc.parent, Parents: len(c.Parents)}
		if tc.show {
			v.Selected = 2
		}
		if got := v.Text(pair, short); got != tc.want {
			t.Error(tc, got)
		}
	}
}

func TestPageLabelComparisonWhileVisiting(t *testing.T) {
	pair := gitread.Comparison{Old: "o", New: "n"}
	for _, tc := range []struct {
		k        pagekind.Kind
		visiting bool
		want     string
	}{
		{pagekind.Compare, false, "o → n"}, {pagekind.Compare, true, "n"}, {pagekind.Stash, true, "o → n"},
	} {
		v := PageLabel{Kind: tc.k, Visiting: tc.visiting, CommitID: "n"}
		if got := v.Text(pair, func(s string) string { return s }); got != tc.want {
			t.Errorf("%v %s", tc, got)
		}
	}
}
