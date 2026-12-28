package history

import (
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

func TestDescribePageKeepsAppliedWindowOnCommitLists(t *testing.T) {
	s := State{}.WithCommits([]gitread.Commit{{OID: "a"}}).WithMore(true).WithFollow(true)
	v := DescribePage(pagekind.File, s, nil, true, "a")
	if v.Window == nil || v.Window.Loaded != 1 || !v.Window.HasMore || v.Loaded != 1 || !v.More || !v.Follow || v.Commit != "a" || !v.OnlyFile {
		t.Fatal(v)
	}
	if WindowFor(pagekind.Compare, s, nil) != nil || WindowFor(pagekind.Blame, s, nil) != nil {
		t.Fatal("non-history list acquired a history window")
	}
}
