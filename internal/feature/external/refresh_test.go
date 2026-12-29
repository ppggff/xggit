package external

import (
	"slices"
	"testing"
	"time"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
)

func TestRefreshFollowsDisplayAndReadiness(t *testing.T) {
	w := NewWindow(true)
	if w.MayMaintain(false, false, false, false, nil) || w.MayMaintain(false, true, true, false, nil) || w.MayMaintain(true, true, false, false, nil) || w.MayMaintain(false, true, false, false, func() bool { return true }) || !w.MayMaintain(false, true, false, false, func() bool { return false }) {
		t.Fatal("foreground admission")
	}
	d := w.Display(1, 2)
	if d.NeedsRestart(d, true, false, "", "a") || !d.NeedsRestart(d, true, true, "b", "a") || !d.NeedsRestart(d, false, false, "", "") {
		t.Fatal("watch changed")
	}
	if (Activity{Tree: true}).Ready() || !(Activity{}).Ready() {
		t.Fatal("pending tree")
	}
	r := Repository{}
	if r.NeedsRead(true, true, false, false) || !r.NeedsRead(true, false, false, false) || !InputBlocked(false, false, false, true) {
		t.Fatal("dirty page")
	}
	repo := &gitread.Repo{Path: "dir"}
	now := time.Unix(55, 0)
	for _, tc := range []struct {
		f      gitread.File
		module bool
		want   string
	}{
		{gitread.File{}, false, "path"}, {gitread.File{Mode: "160000"}, false, ""}, {gitread.File{Status: "submodule"}, false, ""}, {gitread.File{}, true, ""},
	} {
		next, q := r.Poll(now, repo, true, false, "path", tc.f, tc.module)
		if !next.Next().Equal(now.Add(Interval(repo))) || q.path != tc.want || !q.full || !q.working || q.repo != repo {
			t.Fatal(tc, next, q)
		}
	}
}
func TestRefreshHistoryIdentityAndWorktreeTarget(t *testing.T) {
	type saved struct{ Selected, Open []string }
	x := saved{[]string{"2", "1"}, []string{"b", "a"}}
	y := saved{[]string{"1", "2"}, []string{"a", "b"}}
	if PageKey(x, x.Selected, x.Open, nil, nil) != PageKey(y, y.Selected, y.Open, nil, nil) {
		t.Fatal("unordered sets changed key")
	}
	ids := []string{"first", "unused", "last"}
	v := HistoryWindow(gitread.Query{}, 0, 17, 36, nil, "top", "commit", x.Selected, len(ids), func(i int) string { return ids[i] })
	if !v.All || v.RestoreCount != 17 || v.AutoLimit != 36 || !slices.Equal(v.Anchors, []string{"top", "commit", "1", "2", "first", "last"}) {
		t.Fatal(v)
	}
	if empty := HistoryWindow(gitread.Query{}, 10, 0, 0, nil, "", "", nil, 0, nil); empty.All || len(empty.Anchors) != 2 {
		t.Fatal(empty)
	}
	var target readtarget.ReadingTarget
	if Refresh(false, pagekind.Compare, target, "a") != NoRead || Refresh(false, pagekind.Working, target, "a") != ReadChanges {
		t.Fatal("unexpected refresh")
	}
	target.Comparison.New = "WORKTREE"
	if Refresh(true, pagekind.Compare, target, "a") != ReadHistory || Refresh(false, pagekind.Compare, target, "a") != ReadFile || Refresh(false, pagekind.Compare, target, "") != ReadChanges {
		t.Fatal("unexpected worktree read")
	}
}

func TestWatchRetargetFollowsOwnerAndLastVisiblePath(t *testing.T) {
	d := Display{Window: 1, Page: 2}
	w := Watching(d, "file")
	if got, ok := w.Retarget(d, true, true, "file"); ok || got != w {
		t.Fatal(got, ok)
	}
	if got, ok := w.Retarget(d, true, false, ""); ok || got != w {
		t.Fatal(got, ok)
	}
	if got, ok := w.Retarget(d, false, false, ""); !ok || got != w {
		t.Fatal(got, ok)
	}
	d.Page++
	if got, ok := w.Retarget(d, true, false, ""); !ok || got != Watching(d, "file") {
		t.Fatal(got, ok)
	}
	if got, ok := w.Retarget(d, true, true, "next"); !ok || got != Watching(d, "next") {
		t.Fatal(got, ok)
	}
}
func TestFollowKeepsBusyWorktreeAndResetsChangedObservations(t *testing.T) {
	r := Repository{location: "a", ready: true, next: time.Unix(1, 0)}
	if got, ok := r.Follow("b", true); ok || got != r {
		t.Fatal(got, ok)
	}
	if got, ok := r.Follow("a", true); !ok || got != r {
		t.Fatal(got, ok)
	}
	if got, ok := r.Follow("b", false); !ok || got.Location() != "b" || got.ready || !got.Next().IsZero() || !r.ready {
		t.Fatal(got, ok)
	}
}
