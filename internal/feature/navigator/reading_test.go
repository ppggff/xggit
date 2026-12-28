package navigator

import (
	"slices"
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

func TestReaderSelectionHonorsForegroundFreshnessAndSavedWorktree(t *testing.T) {
	repo := &gitread.Repo{Common: "common", Path: "tree"}
	k := KeyForReading("common", "tree", pagekind.File, "key", "file", nil)
	r := Record{Common: "common", Worktree: "tree", PageKind: pagekind.File, Target: "key", Path: "file"}
	if !k.Valid() || k != r.ReadingKey() || !k.Matches(repo, pagekind.File, func() string { return "tree" }, r.ReadingKey) {
		t.Fatal(k)
	}
	if (ReadingKey{}).Matches(repo, pagekind.File, nil, nil) || k.Matches(nil, pagekind.File, nil, nil) || k.Matches(repo, pagekind.Blame, nil, nil) || k.Matches(repo, pagekind.File, func() string { return "else" }, nil) {
		t.Fatal("missing, different or parked")
	}
	if k.Matches(&gitread.Repo{Common: "common", Path: "other"}, pagekind.File, nil, nil) || k.Matches(&gitread.Repo{Common: "other", Path: "tree"}, pagekind.File, nil, nil) {
		t.Fatal("foreign repo")
	}
	r.Target = "different"
	if k.Matches(repo, pagekind.File, func() string { return "" }, r.ReadingKey) {
		t.Error("changed target")
	}
	for _, tc := range []struct{ front, want int }{{1, 5}, {2, 5}, {3, 5}, {4, 4}, {5, 5}, {6, 6}} {
		got := ChooseReader(slices.All([]int{1, 2, 3, 4, 5, 6}), func(i int) bool { return i == tc.front }, repo,
			func(i int) *gitread.Repo {
				if i == 1 {
					return &gitread.Repo{Path: "other"}
				}
				return repo
			},
			func(i int) string {
				if i == 2 {
					return "pending"
				}
				return ""
			},
			func(i int) bool {
				if i < 3 {
					t.Fatal("wrong owner")
				}
				return i > 3
			},
			func(i int) bool { return i == 4 })
		if got != tc.want {
			t.Error(tc, got)
		}
	}
	front := func(i int) bool { return i == 1 }
	if PreferReader(1, 2, front, nil) || !PreferReader(2, 1, front, nil) {
		t.Fatal("foreground not preferred")
	}
}
