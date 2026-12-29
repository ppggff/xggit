package app

import (
	"testing"
	"xggit/internal/feature/navigator"

	"xggit/internal/feature/history"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/readtarget"
)

func TestNavigationAcrossPages(t *testing.T) {
	main, blame := &page{}, &page{}
	v := func(p *page, id string) visit { return visit{Page: p, Commit: gitread.Commit{OID: id}} }
	n := navigation{}
	n = pushVisit(n, v(main, "a"))
	n = pushVisit(n, v(blame, ""))
	n = pushVisit(n, v(main, "b"))
	if !n.Can(-1) || n.Can(1) {
		t.Fatal("incorrect bounds")
	}
	n = n.AtIndex(n.Index() - 1)
	if n.At(n.Index()).Page != blame {
		t.Fatal("did not return to blame")
	}
	n = pushVisit(n, v(main, "c"))
	if n.Len() != 3 || n.At(2).Commit.OID != "c" || n.Can(1) {
		t.Fatal("forward branch not truncated")
	}
	n = n.WithoutPage(blame)
	if n.Len() != 2 || n.Index() != 1 {
		t.Fatal("closed tab retained")
	}
}
func TestNavigationLoadingAndLimit(t *testing.T) {
	p := &page{}
	n := navigation{}
	n = pushVisit(n, visit{Page: p})
	n = pushVisit(n, visit{Page: p, Commit: gitread.Commit{OID: "loaded"}})
	if n.Len() != 1 {
		t.Fatal("load added empty history stop")
	}
	for i := 0; i < 120; i++ {
		n = pushVisit(n, visit{Page: &page{}})
	}
	if n.Len() != 100 || n.Index() != 99 {
		t.Fatal("unbounded history")
	}
	n = n.WithoutPage(n.At(99).Page)
	if n.Index() != 98 {
		t.Fatal("bad current after close")
	}
}

func TestNavigationKeepsDistinctReadingTargetsOnSamePage(t *testing.T) {
	p := newPage(&gitread.Repo{Path: "/repo"}, "comparison", "compare")
	{
		updatedCommit := p.Commit()
		updatedCommit.OID = "new"
		p.installPageState(p.WithCommit(updatedCommit))
	}
	base := readtarget.ReadingTarget{Comparison: gitread.Comparison{Old: "old", New: "new"}, SinglePath: "a.txt"}
	p.installTarget(base)
	trail := navigation{}
	trail = pushVisit(trail, currentVisit(p))
	targets := []readtarget.ReadingTarget{base}
	otherSide := base
	otherSide.Side = 1
	targets = append(targets, otherSide)
	otherFile := otherSide
	otherFile.SinglePath = "b.txt"
	targets = append(targets, otherFile)
	allFiles := otherFile
	allFiles.SinglePath = ""
	targets = append(targets, allFiles)
	otherScope := allFiles
	otherScope.Scope = "all"
	targets = append(targets, otherScope)
	for i, target := range targets[1:] {
		p.installTarget(target)
		if visitAlreadyObserved(&trail, p) {
			t.Fatalf("change %d reused the previous navigation stop", i+1)
		}
		trail = pushVisit(trail, currentVisit(p))
		if trail.Index() != i+1 || !visitAlreadyObserved(&trail, p) {
			t.Fatalf("change %d did not establish its own navigation stop", i+1)
		}
	}
	for i, want := range targets {
		visit := trail.At(i)
		if got := visit.Saved.target(); got != want || visit.ReadingTarget != want {
			t.Fatalf("stop %d saved %+v, want %+v", i, got, want)
		}
	}
}

func TestNavigationSharesOnlyIdenticalWindowsWithinPage(t *testing.T) {
	p, other := &page{}, &page{}
	window := func() []gitread.Commit {
		return []gitread.Commit{{OID: "a", Parents: []string{"b"}}, {OID: "b"}}
	}
	old, current := window(), window()
	first := &savedPage{CurrentPath: "first.txt"}
	n := navigation{}
	n = pushVisit(n, visit{Page: p, Commits: history.PublishedSeries(old), Commit: old[0], Cursor: "a", Saved: first})
	n = pushVisit(n, visit{Page: p, Commits: history.PublishedSeries(old), Commit: old[1], Cursor: "b"})
	n = pushVisit(n, visit{Page: other, Commits: history.PublishedSeries(old), Commit: old[0]})
	n = pushVisit(n, visit{Page: p, Commits: history.PublishedSeries(current), Commit: current[0]})
	for _, i := range []int{0, 1, 3} {
		if !n.At(i).Commits.Key().Identifies(current) || n.At(i).NeedsRestore {
			t.Fatal("identical window was duplicated or evicted", i)
		}
	}
	if !n.At(2).Commits.Key().Identifies(old) || n.At(0).Saved != first || n.At(1).Cursor != "b" || n.Index() != 3 {
		t.Fatal("another page or visit was changed")
	}
	replaced := window()
	replaced[1].Message = "replaced under the same ID"
	n = pushVisit(n, visit{Page: p, Commits: history.PublishedSeries(replaced), Commit: replaced[1]})
	if n.At(3).Commits.At(1).Message != "" || n.At(4).Commits.At(1).Message == "" {
		t.Fatal("distinct snapshots were merged")
	}
}

func TestNavigationSharesAlternatingSummaryAndFullHistory(t *testing.T) {
	p := &page{}
	n := navigation{}
	for i := range 150 {
		rows := []gitread.Commit{{OID: "a", SummaryOnly: i%2 == 0}, {OID: "b", SummaryOnly: i%2 == 0}}
		n = pushVisit(n, visit{Page: p, Commits: history.PublishedSeries(rows), Commit: rows[i%2]})
	}
	if n.Len() != 100 || n.Index() != 99 {
		t.Fatal("unexpected trail length or cursor")
	}
	for i, v := range n.All() {
		if v.Commits.At(0).SummaryOnly != (i%2 == 0) || v.Commits.Key() != n.At(i%2).Commits.Key() {
			t.Fatal("lost sharing or merged distinct metadata sources", i)
		}
	}
}

func TestNavigationReleasesDiscardedWindows(t *testing.T) {
	n := navigation{}
	add := func() {
		n = pushVisit(n, visit{Page: &page{}, Saved: &savedPage{}, Commits: history.PublishedSeries([]gitread.Commit{{OID: "window"}})})
	}
	for range 100 {
		add()
	}
	discarded := n.At(0)
	prior := n
	add()
	if n.Len() != 100 || prior.At(0).Page != discarded.Page {
		t.Fatal("eviction mutated another snapshot")
	}
	retained := func(old visit) bool {
		for _, v := range n.All() {
			if v.Page == old.Page || v.Saved == old.Saved || v.Commits.Key() == old.Commits.Key() {
				return true
			}
		}
		return false
	}
	if retained(discarded) {
		t.Fatal("evicted visit still holds its history window")
	}
	n = n.AtIndex(2)
	forward := n
	add()
	if n.Len() != 4 || n.Can(1) {
		t.Fatal("unexpected navigation branch")
	}
	for i := 4; i < forward.Len(); i++ {
		if retained(forward.At(i)) {
			t.Fatal("truncated visit still holds its history window")
		}
	}
}

func TestNavigationReconcileSharesCompletedWindows(t *testing.T) {
	a, s, p := selectionFixture(t, 3, 40)
	p.timeline = p.timeline.WithRow(0)
	p.installPageState(p.WithCommit(p.timeline.Commits()[0]))
	p.installPageState(p.WithPath("original.txt"))
	n := &s.navigation
	*n = pushVisit(*n, currentVisit(p))
	first := n.At(0).Saved
	data := append([]gitread.Commit(nil), p.timeline.Commits()...)
	// Publish a distinct visit using a partial window, then complete it
	// without pushing another navigation stop.
	{
		nextQuery := p.timeline.Query()
		nextQuery.Text = "alternate"
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	p.timeline = p.timeline.WithCommits(p.timeline.Commits()[:1:1])
	p.installPageState(p.WithPath("new.txt"))
	*n = pushVisit(*n, currentVisit(p))
	p.timeline = p.timeline.WithSeries(history.PublishedSeries(data))
	a.reconcileNavigationPage(p, true)
	if n.Len() != 2 || n.Index() != 1 || n.At(0).Saved != first || first.CurrentPath != "original.txt" || n.At(1).Saved.CurrentPath != "new.txt" {
		t.Fatal("window completion lost a visit or its reading")
	}
	for _, stop := range n.All() {
		if !stop.Commits.Key().Identifies(data) {
			t.Fatal("completed window retained an equivalent old array")
		}
	}
	changed := append([]gitread.Commit(nil), data...)
	changed[2].Message = "replacement"
	p.timeline = p.timeline.WithSeries(history.PublishedSeries(changed))
	a.reconcileNavigationPage(p, true)
	if n.At(0).Commits.At(2).Message == changed[2].Message || !n.At(1).Commits.Key().Identifies(changed) {
		t.Fatal("window completion rewrote an earlier different snapshot")
	}
}

func TestNavigationComparisonAndClosedForwardPage(t *testing.T) {
	p, other := &page{}, &page{}
	n := navigation{}
	first := visit{Page: p, Commit: gitread.Commit{OID: "new"}, ReadingTarget: readtarget.ReadingTarget{Comparison: gitread.Comparison{Old: "parent", New: "new"}}}
	pair := first
	pair.Comparison.Old = "another"
	n = pushVisit(n, first)
	n = pushVisit(n, pair)
	if n.Len() != 2 {
		t.Fatal("comparison endpoints were lost")
	}
	n = pushVisit(n, visit{Page: other})
	n = n.AtIndex(1)
	n = n.WithoutPage(other)
	if n.Can(1) || n.Index() != 1 || n.At(1).Comparison.Old != "another" {
		t.Fatal("closed forward page was retained or comparison changed")
	}
	n = pushVisit(n, pair)
	if n.Len() != 2 {
		t.Fatal("replaying current location added history")
	}
}

func TestEmptyHistoryDropsPreviousVersionIdentity(t *testing.T) {
	p := newPage(&gitread.Repo{Path: "/repo"}, "history", "history")
	p.installPageState(p.WithCommit(gitread.Commit{OID: "tip"}))
	p.installPageState(p.WithComparison(gitread.Comparison{Old: "base", New: "tip"}))
	p.installPageState(p.WithPath("stale.go"))
	p.installPageState(p.WithFile(gitread.File{Path: "stale.go"}))
	p.files = p.files.WithFiles([]gitread.File{p.File()}, p.Mode() == 1)
	p.clearCommitDetails("empty")
	v := capturePage(p)
	if v.Commit != "" || v.Comparison.New != "" || v.CurrentPath != "" || p.File().Path != "" || p.files.Len() != 0 {
		t.Fatal("empty history retained previous version identity")
	}
}

func TestRevealFoldedCommitAndSaveJumpOffset(t *testing.T) {
	p := newPage(&gitread.Repo{Path: "/repo"}, "history", "history")
	p.timeline = p.timeline.WithCommits([]gitread.Commit{{OID: "merge", Parents: []string{"main", "side"}}, {OID: "main", Parents: []string{"root"}}, {OID: "side", Parents: []string{"root"}}, {OID: "root"}})
	{
		nextFolds := p.timeline.Folds()
		nextFolds["merge"] = true
		p.timeline = p.timeline.WithFolds(nextFolds)
	}
	var ok bool
	p.timeline, ok = p.timeline.Revealed("side")
	if !ok || p.timeline.Folds()["merge"] || p.timeline.Row() < 0 || p.timeline.VisibleID(p.timeline.Row()) != "side" || !p.timeline.Selected().Has("side") {
		t.Fatal("folded target was not revealed")
	}
	p.timeline = p.timeline.WithStart(194)
	v := capturePage(p)
	fresh := newPage(p.repo, "history", "history")
	applyPageInputs(fresh, v)
	if fresh.timeline.Start() != 194 || fresh.timeline.Query().Skip != 194 {
		t.Fatal("located history offset lost on restore")
	}
	a, b := currentVisit(p), currentVisit(p)
	b.Start = 0
	if a.Stop().Same(b.Stop()) {
		t.Fatal("different history windows collapsed into one visit")
	}
}

func TestBackRestoresPaginationAndInvalidatesPendingHistory(t *testing.T) {
	p := newPage(&gitread.Repo{Path: "/repo"}, "history", "history")
	p.timeline = p.timeline.WithCommits([]gitread.Commit{{OID: "first"}})
	p.timeline = p.timeline.WithMore(true)
	v := currentVisit(p)
	p.timeline = p.timeline.WithStart(194)
	p.timeline = p.timeline.WithMore(false)
	p.primaryJob.Busy = true
	generation := p.primaryJob.Seq
	window := restoreHistoryWindow(p, v, navigator.ReturnPlan{BuildWindow: true})
	if p.timeline.Start() != 194 || p.timeline.More() {
		t.Fatal("preview changed live rows before publication")
	}
	p.installTimeline(p.timeline.WithVisitWindow(window))
	if !p.timeline.More() || p.timeline.Start() != 0 || p.primaryJob.Busy || p.primaryJob.Seq == generation {
		t.Fatal("back lost pagination or kept pending completion")
	}
}
func TestNewSelectionInvalidatesPendingLocate(t *testing.T) {
	a, _, p := operationFixture(t)
	p.locationJob.Busy = true
	generation := p.locationJob.Seq
	result := selectHistory(t, a, p, historyChoiceInput{Mode: "clear"})
	if result.Status != "completed" {
		t.Fatal("formal selection failed", result.Status, result.Error)
	}
	if p.locationJob.Busy || p.locationJob.Seq == generation {
		t.Fatal("old locate can override newer selection")
	}
}

func TestRevealVisibleCommitReusesLayout(t *testing.T) {
	p := newPage(&gitread.Repo{}, "历史", "history")
	p.timeline = p.timeline.WithCommits([]gitread.Commit{{OID: "merge", Parents: []string{"main", "side"}}, {OID: "main", Parents: []string{"base"}}, {OID: "side", Parents: []string{"base"}}, {OID: "base"}})
	p.timeline = p.timeline.WithGraph(graph.Build(p.timeline.Commits(), nil))
	before := p.timeline.RowsKey()
	p.timeline = p.timeline.Adding("side")
	var ok bool
	p.timeline, ok = p.timeline.Revealed("main")
	if !ok || p.timeline.RowsKey() != before || p.timeline.Row() != 1 || p.timeline.Selected().Len() != 1 || !p.timeline.Selected().Has("main") {
		t.Fatal("visible jump rebuilt layout or lost identity")
	}
	p.timeline, ok = p.timeline.Revealed("missing")
	if ok || p.timeline.Row() != 1 || !p.timeline.Selected().Has("main") {
		t.Fatal("unknown jump changed selection")
	}
}

func trailFixture(rows []visit, index int) navigation {
	return navigator.RestoreTrail[*page](rows, index, func(v visit) (visit, bool) { return v, true })
}
