package readtarget

import (
	"testing"

	"xggit/internal/gitread"
)

func TestMutableNamesTheRevisionsWithoutFixedContent(t *testing.T) {
	for rev, want := range map[string]bool{"WORKTREE": true, "INDEX": true, "STAGE1": true, "STAGE2": true, "STAGE3": true, "HEAD": false, "": false, "0123456789012345678901234567890123456789": false} {
		if Mutable(rev) != want {
			t.Error(rev)
		}
	}
}

func TestMutableComparisonLooksAtEverySide(t *testing.T) {
	for _, c := range []struct {
		comparison gitread.Comparison
		scope      string
		want       bool
	}{
		{gitread.Comparison{Old: "a", New: "b"}, "", false},
		{gitread.Comparison{Old: "a", New: "b"}, "staged", true},
		{gitread.Comparison{Old: "a", New: "b", Scope: "all"}, "", true},
		{gitread.Comparison{Old: "INDEX", New: "b"}, "", true},
		{gitread.Comparison{Old: "a", New: "WORKTREE"}, "", true},
	} {
		if MutableComparison(c.comparison, c.scope) != c.want {
			t.Errorf("%+v %q", c.comparison, c.scope)
		}
	}
}
