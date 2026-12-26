package app

import (
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/history"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/readtarget"
)

func TestNavigationAcrossPages(t *testing.T) {
	main, blame := &page{}, &page{}
	v := func(p *page, id string) visit { return visit{page: p, commit: gitread.Commit{OID: id}} }
	n := navigation{}
	n.push(v(main, "a"))
	n.push(v(blame, ""))
	n.push(v(main, "b"))
	if !n.can(-1) || n.can(1) {
		t.Fatal("incorrect bounds")
	}
	n.index--
	if n.visits[n.index].page != blame {
		t.Fatal("did not return to blame")
	}
	n.push(v(main, "c"))
	if len(n.visits) != 3 || n.visits[2].commit.OID != "c" || n.can(1) {
		t.Fatal("forward branch not truncated")
	}
	n.remove(blame)
	if len(n.visits) != 2 || n.index != 1 {
		t.Fatal("closed tab retained")
	}
}
func TestNavigationLoadingAndLimit(t *testing.T) {
	p := &page{}
	n := navigation{}
	n.push(visit{page: p})
	n.push(visit{page: p, commit: gitread.Commit{OID: "loaded"}})
	if len(n.visits) != 1 {
		t.Fatal("load added empty history stop")
	}
	for i := 0; i < 120; i++ {
		n.push(visit{page: &page{}})
	}
	if len(n.visits) != 100 || n.index != 99 {
		t.Fatal("unbounded history")
	}
	n.remove(n.visits[99].page)
	if n.index != 98 {
		t.Fatal("bad current after close")
	}
}

func TestNavigationKeepsDistinctReadingTargetsOnSamePage(t *testing.T) {
	p := newPage(&gitread.Repo{Path: "/repo"}, "comparison", "compare")
	p.commit.OID = "new"
	base := readtarget.ReadingTarget{Comparison: gitread.Comparison{Old: "old", New: "new"}, SinglePath: "a.txt"}
	p.installTarget(base)
	trail := navigation{}
	trail.push(currentVisit(p))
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
		trail.push(currentVisit(p))
		if trail.index != i+1 || !visitAlreadyObserved(&trail, p) {
			t.Fatalf("change %d did not establish its own navigation stop", i+1)
		}
	}
	for i, want := range targets {
		visit := trail.visits[i]
		if got := visit.saved.target(); got != want || visit.ReadingTarget != want {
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
	n.push(visit{page: p, commits: history.PublishedSeries(old), commit: old[0], cursor: "a", saved: first})
	n.push(visit{page: p, commits: history.PublishedSeries(old), commit: old[1], cursor: "b"})
	n.push(visit{page: other, commits: history.PublishedSeries(old), commit: old[0]})
	n.push(visit{page: p, commits: history.PublishedSeries(current), commit: current[0]})
	for _, i := range []int{0, 1, 3} {
		if !n.visits[i].commits.Key().Identifies(current) || n.visits[i].needsRestore {
			t.Fatal("identical window was duplicated or evicted", i)
		}
	}
	if !n.visits[2].commits.Key().Identifies(old) || n.visits[0].saved != first || n.visits[1].cursor != "b" || n.index != 3 {
		t.Fatal("another page or visit was changed")
	}
	replaced := window()
	replaced[1].Message = "replaced under the same ID"
	n.push(visit{page: p, commits: history.PublishedSeries(replaced), commit: replaced[1]})
	if n.visits[3].commits.At(1).Message != "" || n.visits[4].commits.At(1).Message == "" {
		t.Fatal("distinct snapshots were merged")
	}
}

func TestNavigationSharesAlternatingSummaryAndFullHistory(t *testing.T) {
	p := &page{}
	n := navigation{}
	for i := range 150 {
		rows := []gitread.Commit{{OID: "a", SummaryOnly: i%2 == 0}, {OID: "b", SummaryOnly: i%2 == 0}}
		n.push(visit{page: p, commits: history.PublishedSeries(rows), commit: rows[i%2]})
	}
	if len(n.visits) != 100 || n.index != 99 {
		t.Fatal("unexpected trail length or cursor")
	}
	for i, v := range n.visits {
		if v.commits.At(0).SummaryOnly != (i%2 == 0) || v.commits.Key() != n.visits[i%2].commits.Key() {
			t.Fatal("lost sharing or merged distinct metadata sources", i)
		}
	}
}

func TestNavigationReleasesDiscardedWindows(t *testing.T) {
	n := navigation{visits: make([]visit, 0, 101)}
	add := func() {
		n.push(visit{page: &page{}, saved: &savedPage{}, commits: history.PublishedSeries([]gitread.Commit{{OID: "window"}})})
	}
	for range 100 {
		add()
	}
	discarded := &n.visits[0]
	add()
	if discarded.page != nil || discarded.commits.Loaded() || discarded.saved != nil {
		t.Fatal("evicted visit still holds its history window")
	}
	n.index = 2
	forward := n.visits[4:]
	add()
	if len(n.visits) != 4 || n.can(1) {
		t.Fatal("unexpected navigation branch")
	}
	for _, v := range forward {
		if v.page != nil || v.commits.Loaded() || v.saved != nil {
			t.Fatal("truncated visit still holds its history window")
		}
	}
}

func TestNavigationReconcileSharesCompletedWindows(t *testing.T) {
	a, s, p := selectionFixture(t, 3, 40)
	p.timeline = p.timeline.WithRow(0)
	p.commit = p.timeline.Commits()[0]
	p.currentPath = "original.txt"
	n := &s.navigation
	n.push(currentVisit(p))
	first := n.visits[0].saved
	data := append([]gitread.Commit(nil), p.timeline.Commits()...)
	// Publish a distinct visit using a partial window, then complete it
	// without pushing another navigation stop.
	{
		nextQuery := p.timeline.Query()
		nextQuery.Text = "alternate"
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	p.timeline = p.timeline.WithCommits(p.timeline.Commits()[:1:1])
	p.currentPath = "new.txt"
	n.push(currentVisit(p))
	p.timeline = p.timeline.WithSeries(history.PublishedSeries(data))
	a.reconcileNavigationPage(p, true)
	if len(n.visits) != 2 || n.index != 1 || n.visits[0].saved != first || first.CurrentPath != "original.txt" || n.visits[1].saved.CurrentPath != "new.txt" {
		t.Fatal("window completion lost a visit or its reading")
	}
	for _, stop := range n.visits {
		if !stop.commits.Key().Identifies(data) {
			t.Fatal("completed window retained an equivalent old array")
		}
	}
	changed := append([]gitread.Commit(nil), data...)
	changed[2].Message = "replacement"
	p.timeline = p.timeline.WithSeries(history.PublishedSeries(changed))
	a.reconcileNavigationPage(p, true)
	if n.visits[0].commits.At(2).Message == changed[2].Message || !n.visits[1].commits.Key().Identifies(changed) {
		t.Fatal("window completion rewrote an earlier different snapshot")
	}
}

func TestNavigationComparisonAndClosedForwardPage(t *testing.T) {
	p, other := &page{}, &page{}
	n := navigation{}
	first := visit{page: p, commit: gitread.Commit{OID: "new"}, ReadingTarget: readtarget.ReadingTarget{Comparison: gitread.Comparison{Old: "parent", New: "new"}}}
	pair := first
	pair.Comparison.Old = "another"
	n.push(first)
	n.push(pair)
	if len(n.visits) != 2 {
		t.Fatal("comparison endpoints were lost")
	}
	n.push(visit{page: other})
	n.index = 1
	n.remove(other)
	if n.can(1) || n.index != 1 || n.visits[1].Comparison.Old != "another" {
		t.Fatal("closed forward page was retained or comparison changed")
	}
	n.push(pair)
	if len(n.visits) != 2 {
		t.Fatal("replaying current location added history")
	}
}

func TestEmptyHistoryDropsPreviousVersionIdentity(t *testing.T) {
	p := newPage(&gitread.Repo{Path: "/repo"}, "history", "history")
	p.commit = gitread.Commit{OID: "tip"}
	p.Comparison = gitread.Comparison{Old: "base", New: "tip"}
	p.currentPath = "stale.go"
	p.file = gitread.File{Path: "stale.go"}
	p.files = p.files.WithFiles([]gitread.File{p.file}, p.mode == 1)
	p.clearCommitDetails("empty")
	v := capturePage(p)
	if v.Commit != "" || v.Comparison.New != "" || v.CurrentPath != "" || p.file.Path != "" || p.files.Len() != 0 {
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
	if !revealCommit(p, "side") || p.timeline.Folds()["merge"] || p.timeline.Row() < 0 || p.timeline.VisibleID(p.timeline.Row()) != "side" || !p.timeline.Selected().Has("side") {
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
	b.start = 0
	if sameVisit(a, b) {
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
	restoreHistoryWindow(p, v)
	if !p.timeline.More() || p.timeline.Start() != 0 || p.primaryJob.Busy || p.primaryJob.Seq == generation {
		t.Fatal("back lost pagination or kept pending completion")
	}
}
func TestNewSelectionInvalidatesPendingLocate(t *testing.T) {
	a, _, p := operationFixture(t)
	p.locationJob.Busy = true
	generation := p.locationJob.Seq
	result := selectHistory(t, a, p, cmdexec.Args{Mode: "clear"})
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
	if !revealCommit(p, "main") || p.timeline.RowsKey() != before || p.timeline.Row() != 1 || p.timeline.Selected().Len() != 1 || !p.timeline.Selected().Has("main") {
		t.Fatal("visible jump rebuilt layout or lost identity")
	}
	if revealCommit(p, "missing") || p.timeline.Row() != 1 || !p.timeline.Selected().Has("main") {
		t.Fatal("unknown jump changed selection")
	}
}
