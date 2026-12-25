package readtarget

import (
	"strings"
	"testing"

	"xggit/internal/gitread"
)

func TestSameComparisonAcrossHeads(t *testing.T) {
	id := strings.Repeat("a", 40)
	at := func(common, path, head string) *gitread.Repo {
		return &gitread.Repo{Common: common, Path: path, Head: head}
	}
	original := at("/r/.git", "/r", "1")
	fixed := gitread.Comparison{Old: id, New: id}
	for name, tt := range map[string]struct {
		current    *gitread.Repo
		comparison gitread.Comparison
		scope      string
		want       bool
	}{
		"same head":          {at("/r/.git", "/r", "1"), gitread.Comparison{New: "HEAD"}, "unstaged", true},
		"fixed":              {at("/r/.git", "/r", "2"), fixed, "", true},
		"root commit":        {at("/r/.git", "/r", "2"), gitread.Comparison{New: id}, "", true},
		"moved new":          {at("/r/.git", "/r", "2"), gitread.Comparison{Old: id, New: "HEAD"}, "", false},
		"moved old":          {at("/r/.git", "/r", "2"), gitread.Comparison{Old: "HEAD", New: id}, "", false},
		"scope":              {at("/r/.git", "/r", "2"), fixed, "unstaged", false},
		"comparison scope":   {at("/r/.git", "/r", "2"), gitread.Comparison{Old: id, New: id, Scope: "all"}, "", false},
		"another worktree":   {at("/r/.git", "/w", "1"), fixed, "", false},
		"another repository": {at("/q/.git", "/r", "1"), fixed, "", false},
		"closed":             {nil, fixed, "", false},
	} {
		if got := SameComparison(tt.current, original, tt.comparison, tt.scope); got != tt.want {
			t.Error(name, got)
		}
	}
	if SameRepository(original, nil) {
		t.Error("no original")
	}
}
