package navigator

import (
	"reflect"
	"slices"
	"testing"

	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

type sampleRows []int

func (w sampleRows) Len() int     { return len(w) }
func (w sampleRows) Loaded() bool { return w != nil }
func (w sampleRows) SharesStart(b sampleRows) bool {
	return len(w) != 0 && len(b) != 0 && &w[0] == &b[0]
}
func (w sampleRows) SameStorage(b sampleRows) bool { return len(w) == len(b) && w.SharesStart(b) }
func (w sampleRows) SameEndpoints(b sampleRows) bool {
	return w[0] == b[0] && w[len(w)-1] == b[len(b)-1]
}
func (w sampleRows) Same(b sampleRows) bool { return slices.Equal(w, b) }

type sampleVisit = ReadingStop[int, FrozenTips, sampleRows]
type sampleTrail = Trail[int, sampleVisit]

func TestReadingWindowReleaseAndSharingPreservePriorTrail(t *testing.T) {
	w := make(sampleRows, largeVisitCommits)
	v := sampleVisit{Page: 1, Saved: &FrozenTips{}, Commits: w, Commit: gitread.Commit{OID: "a", Message: "body"}}
	a := sampleTrail{}.Push(v)
	target := InstalledWindow[int, sampleRows]{Page: 1, PageID: "id", Location: "repo", History: true}
	saved := SavedWindow{PageID: "id", Path: "repo", Count: len(w), Commit: "a"}
	run := func(at InstalledWindow[int, sampleRows], s SavedWindow, changed bool) sampleVisit {
		return ReleaseWindows(a, at, func(*FrozenTips) SavedWindow { return s }, func(sampleVisit) bool { return changed }).At(0)
	}
	for _, alter := range []func(*InstalledWindow[int, sampleRows], *SavedWindow){
		func(c *InstalledWindow[int, sampleRows], _ *SavedWindow) { c.Remote = true },
		func(c *InstalledWindow[int, sampleRows], _ *SavedWindow) { c.Page++ },
		func(c *InstalledWindow[int, sampleRows], _ *SavedWindow) { c.Window = w[:2] },
		func(_ *InstalledWindow[int, sampleRows], s *SavedWindow) { s.Count-- },
		func(_ *InstalledWindow[int, sampleRows], s *SavedWindow) { s.Path = "other" },
	} {
		c, s := target, saved
		alter(&c, &s)
		if x := run(c, s, true); x.NeedsRestore || !x.Commits.SameStorage(w) {
			t.Fatal("released unrelated visit")
		}
	}
	if run(target, saved, false).NeedsRestore {
		t.Fatal("same traversal")
	}
	if x := run(target, saved, true); x.Commits != nil || !x.NeedsRestore || x.Commit.Message != "" || x.Commit.OID != "a" || a.At(0).Commit.Message != "body" {
		t.Fatal("cold window")
	}
	newer := v
	newer.Commits = slices.Clone(w)
	var releases int
	share := func(n sampleTrail, v sampleVisit) sampleTrail {
		return ShareWindow(n, v, v.Commits, len(w), func(n sampleTrail, _ int) sampleTrail { releases++; return n })
	}
	if !share(a, newer).At(0).Commits.SameStorage(newer.Commits) || !a.At(0).Commits.SameStorage(w) || releases != 1 {
		t.Fatal("equivalent window")
	}
	for _, i := range []int{0, 1} {
		other := v
		other.Commits = slices.Clone(w)
		other.Commits[i]++
		if !share(a, other).At(0).Commits.SameStorage(w) {
			t.Fatal("unequal window shared")
		}
	}
	if !share(a, v).At(0).Commits.SameStorage(w) {
		t.Fatal("same window")
	}
}
func TestFreezeAndReturnUseTheChosenCheckpoint(t *testing.T) {
	tips := []string{"a", "b"}
	f := FrozenTips{Path: "repo", Tips: tips}
	desc := func(x *FrozenTips) FrozenTips { return *x }
	v := sampleVisit{Page: 1}.Captured(f, SavedReading{Commit: "a", Selected: tips, Query: gitread.Query{Tips: tips, Skip: 4}})
	if v.Start != 4 || v.Cursor != "a" || !v.Observed(v.Stop(), true, false, 0, 0, "a") || &tips[0] == &v.Selected[0] {
		t.Fatal("captured reading")
	}
	a := sampleTrail{}.Push(v)
	// Neither an unrelated page nor a not-yet-frozen visit supplies a
	// backing array for this already saved stop.
	foreign := v
	foreign.Page = 2
	unmatched := sampleTrail{}.Push(foreign).Push(sampleVisit{Page: v.Page})
	if kept := v.Freeze(unmatched, false, 2, nil, desc, nil); kept.Saved != v.Saved {
		t.Fatal("foreign window replaced a cold checkpoint")
	}
	w := v.WithComparison(gitread.Commit{OID: "b"}, 1, tips)
	w.Query.Tips = slices.Clone(tips)
	w.Saved = nil
	freeze := func(n sampleTrail, x sampleVisit) sampleVisit {
		return x.Freeze(n, false, 2, func(int) *FrozenTips { return &FrozenTips{Path: "repo", Tips: slices.Clone(tips)} }, desc, func(s *FrozenTips, old []string, cold bool) *FrozenTips {
			if cold || !slices.Equal(old, tips) {
				t.Fatal("wrong frozen prefix")
			}
			return &FrozenTips{Path: s.Path, Tips: old}
		})
	}
	if PushReading(a, sampleVisit{}, nil, nil).Len() != 1 {
		t.Fatal("empty destination")
	}
	b := PushReading(a, w, freeze, func(n sampleTrail, _ sampleVisit) sampleTrail { return n })
	got := b.At(1)
	if !got.NeedsRestore || &got.Query.Tips[0] != &tips[0] || got.Saved == nil || !v.CurrentStep(b, 1, -1, 1) || v.CurrentStep(b, 1, 1, 1) {
		t.Fatal("back destination")
	}
	got = got.InPage(2, v.Saved)
	plan := got.Return(v.Stop(), pagekind.History, 0, "", true, nil)
	if !plan.CancelDetails() || plan.BuildWindow || plan.ReadDetail || VisitKind(pagekind.History) != pagekind.Revision || VisitKind(pagekind.File) != pagekind.File {
		t.Fatal(plan)
	}
	after := got.Outcome(feature.LifecycleSummary{}, plan, func(*FrozenTips) SavedLocation { return SavedLocation{Comparison: "old", Path: "path"} })
	if after.Path != "path" || after.Revision != "old" {
		t.Fatal(after)
	}
	if p := v.Return(w.Stop(), pagekind.History, 0, "", true, nil); !p.BuildWindow || !p.ReadDetail {
		t.Fatal(p)
	}
	if p := v.Return(v.Stop(), pagekind.Compare, 1, "a", false, func(*FrozenTips) SavedView { return SavedView{Kind: pagekind.Compare, Mode: 1, Path: "b"} }); p.Same || !p.Comparison {
		t.Fatal(p)
	}
	r := sampleVisit{}.Restored(SavedReading{Query: gitread.Query{Tips: tips}, Selected: tips})
	if &r.Selected[0] == &tips[0] || &r.Query.Tips[0] == &tips[0] {
		t.Fatal("saved data aliased")
	}
}
func TestReturnVerifiesOnlyParkedWorktree(t *testing.T) {
	yes := func(int) bool { return true }
	no := func(int) bool { return false }
	if _, err := (sampleVisit{}).Worktree(nil, nil, nil, nil); err == nil {
		t.Fatal("missing page")
	}
	v := sampleVisit{Page: 1}
	if _, err := v.Worktree(no, no, nil, nil); err == nil {
		t.Fatal("closed page")
	}
	if c, err := v.Worktree(yes, nil, nil, nil); err != nil || c.Verify {
		t.Fatal(c, err)
	}
	if c, err := v.Worktree(no, yes, no, nil); err != nil || c.Verify {
		t.Fatal(c, err)
	}
	for _, location := range []string{"old", "new"} {
		c, err := v.Worktree(no, yes, yes, func(int) (string, string, string) { return "old", location, "repository" })
		if err != nil || c.Verify != (location != "old") || c.Verify && (c.Location != "old" || c.Identity != "repository") {
			t.Fatal(c, err)
		}
	}
	for id, want := range map[string]VisitRequest{"navigation.back": VisitBack, "navigation.forward": VisitForward, "navigation.recent.open": VisitRecent} {
		if got, err := RequestVisit(id); err != nil || got != want {
			t.Fatal(id, got, err)
		}
	}
	if _, err := RequestVisit("unknown"); err == nil {
		t.Fatal("accepted unknown command")
	}
}

func TestHeaderVisitPreservesSnapshotShapeWithoutRetainingRows(t *testing.T) {
	v := sampleVisit{Page: 4, Commit: gitread.Commit{OID: "commit"}, Selected: []string{"a", "b"}, Cursor: "row", Start: 9, HistoryGeneration: 8, SelectionRevision: 7,
		Query: gitread.Query{Text: "term", Kind: "author", Path: "file", Since: "begin", Until: "end", Order: "date", Regexp: true, Tips: []string{"a"}, Exact: []string{"a", "b"}, Filters: []gitread.HistoryFilter{{}}}}
	got := v.HeaderIdentity(func(p int) string {
		if p != 4 {
			t.Fatal(p)
		}
		return "page"
	})
	expected := []any{"page", "commit", v.Comparison, []any{"term", "author", "file", "begin", "end", v.Query.Order, true, 1, 2, 1}, 2, "row", 9, uint64(8), uint64(7)}
	if !reflect.DeepEqual(got, expected) {
		t.Fatal(got)
	}
	v.Page = 0
	if v.HeaderIdentity(nil)[0] != "" {
		t.Fatal("a saved visit acquired a page")
	}
}

func TestLeavingOnlyChangesTheCurrentFrozenStop(t *testing.T) {
	first := sampleVisit{Page: 1, Saved: &FrozenTips{Path: "one"}}
	second := sampleVisit{Page: 2, Saved: &FrozenTips{Path: "two"}, NeedsRestore: true}
	trail := sampleTrail{}.Push(first).Push(second).Push(first).AtIndex(1)
	if Leaving(sampleTrail{}, 1, 2, nil).Len() != 0 || Leaving(trail, 0, 1, nil).Len() != 3 ||
		Leaving(trail, 2, 2, nil).Index() != 1 || Leaving(trail, 1, 3, nil).Index() != 1 ||
		Leaving(sampleTrail{}.Push(sampleVisit{Page: 2}), 2, 3, nil).At(0).Saved != nil {
		t.Fatal("foreign, absent or unrecorded departure")
	}
	unchanged := Leaving(trail, 2, 3, func(_ int, v *FrozenTips) *FrozenTips { return v })
	if unchanged.At(1).Saved != second.Saved {
		t.Fatal("unchanged departure replaced the visit identity")
	}
	replaced := Leaving(trail, 2, 1, func(from int, v *FrozenTips) *FrozenTips {
		if from != 2 || v != second.Saved {
			t.Fatal("wrong departure")
		}
		return &FrozenTips{Path: "placed"}
	})
	if replaced.Index() != 1 || replaced.Len() != 3 || replaced.At(0).Saved != first.Saved || replaced.At(2).Saved != first.Saved ||
		replaced.At(1).Saved.Path != "placed" || !replaced.At(1).NeedsRestore || trail.At(1).Saved != second.Saved {
		t.Fatal("damaged prior trail, forward stop or restore status")
	}
}

func TestCaptureTrailOnlyChecksTheActiveVisit(t *testing.T) {
	old := sampleVisit{Page: 2, Saved: &FrozenTips{Path: "previous"}}
	mid := sampleVisit{Page: 1, Start: 3}
	now := sampleVisit{Page: 2, Saved: &FrozenTips{Path: "current"}}
	trail := sampleTrail{}.Push(old).Push(mid).Push(now)
	calls := 0
	capture := func(page int, saved *FrozenTips) *FrozenTips {
		calls++
		if page != 2 || saved != now.Saved {
			t.Fatal("overwrote another visit", page, saved)
		}
		return &FrozenTips{Path: "placed"}
	}
	live := func(v sampleVisit, s Stop[int]) FrozenTips {
		if v.Page != 1 || s.Query.Skip != 3 {
			t.Fatal("lost live stop", v)
		}
		return FrozenTips{Path: "live"}
	}
	for _, page := range []int{2, 3, 0} {
		out := CaptureTrail(trail, page, capture, live)
		want := "current"
		if page == 2 {
			want = "placed"
		}
		if len(out.Visits) != 3 || out.Index != 2 || out.Visits[0].Path != "previous" || out.Visits[1].Path != "live" || out.Visits[2].Path != want || trail.At(2).Saved != now.Saved {
			t.Fatal("wrong active visit or mutated original", out)
		}
	}
	if calls != 1 || CaptureTrail(sampleTrail{}, 2, capture, live).Visits != nil {
		t.Fatal("unexpected capture", calls)
	}
}
