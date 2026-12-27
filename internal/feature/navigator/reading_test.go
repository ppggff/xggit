package navigator

import (
	"strings"
	"testing"

	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
)

func TestReadingLocatorNormalizesOnlyLiveOrSingleFileTargets(t *testing.T) {
	oid := strings.Repeat("a", 40)
	old := gitread.Comparison{Old: oid, New: oid}
	if ComparisonTarget(readtarget.ReadingTarget{}) != nil || ComparisonTarget(readtarget.ForFile(gitread.Comparison{New: oid}, "", "", 1)) != nil || ComparisonTarget(readtarget.ForFile(gitread.Comparison{}, "", "a", 1)) != nil {
		t.Error("incomplete target")
	}
	whole := ComparisonTarget(readtarget.ForFile(old, "all", "", 1))
	if whole == nil || whole.Side != 0 || whole.Scope != "all" || whole.Kind != pagekind.Compare {
		t.Fatal(whole)
	}
	v := ComparisonTarget(readtarget.ForFile(old, "", "file", 1))
	if v == nil || v.Side != 1 || v.Path != "file" {
		t.Fatal(v)
	}
	next := ComparisonTarget(readtarget.ForFile(gitread.Comparison{New: oid}, "", "file", 1))
	want, _ := TargetKey(next)
	if got := ReadingLocator(pagekind.Compare, "original", "file", v); got != want || *v.Comparison != old {
		t.Error(got, want, v)
	}
	live := ComparisonTarget(readtarget.ForFile(gitread.Comparison{Old: oid, New: "WORKTREE", Scope: "all"}, "", "file", 0))
	want, _ = TargetKey(ComparisonTarget(readtarget.ForFile(gitread.Comparison{New: "WORKTREE", Scope: "all"}, "all", "file", 0)))
	if got := ReadingLocator(pagekind.Compare, "orig", "file", live); got != want || live.Scope != "" || live.Comparison.Old != oid {
		t.Error(got, want, live)
	}
	for _, tc := range []struct {
		kind  pagekind.Kind
		path  string
		value *PageTarget
	}{
		{pagekind.Blame, "file", v}, {pagekind.Compare, "", v}, {pagekind.Compare, "file", nil}, {pagekind.Compare, "file", &PageTarget{}}, {pagekind.Compare, "file", next},
		{pagekind.Compare, "file", &PageTarget{Comparison: &gitread.Comparison{Old: "bad", New: "bad"}}},
		{pagekind.Compare, "file", &PageTarget{Comparison: &gitread.Comparison{Old: oid, New: strings.Repeat("b", 40)}}},
	} {
		if got := ReadingLocator(tc.kind, "original", tc.path, tc.value); got != "original" {
			t.Error(tc, got)
		}
	}
}
