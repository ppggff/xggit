package app

import (
	"testing"
	"xggit/internal/cmdexec"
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
	n.push(visit{page: p, commits: old, commit: old[0], cursor: "a", saved: first})
	n.push(visit{page: p, commits: old, commit: old[1], cursor: "b"})
	n.push(visit{page: other, commits: old, commit: old[0]})
	n.push(visit{page: p, commits: current, commit: current[0]})
	for _, i := range []int{0, 1, 3} {
		if &n.visits[i].commits[0] != &current[0] || n.visits[i].needsRestore {
			t.Fatal("identical window was duplicated or evicted", i)
		}
	}
	if &n.visits[2].commits[0] != &old[0] || n.visits[0].saved != first || n.visits[1].cursor != "b" || n.index != 3 {
		t.Fatal("another page or visit was changed")
	}
	replaced := window()
	replaced[1].Message = "replaced under the same ID"
	n.push(visit{page: p, commits: replaced, commit: replaced[1]})
	if n.visits[3].commits[1].Message != "" || n.visits[4].commits[1].Message == "" {
		t.Fatal("distinct snapshots were merged")
	}
}

func TestNavigationSharesAlternatingSummaryAndFullHistory(t *testing.T) {
	p := &page{}
	n := navigation{}
	for i := range 150 {
		rows := []gitread.Commit{{OID: "a", SummaryOnly: i%2 == 0}, {OID: "b", SummaryOnly: i%2 == 0}}
		n.push(visit{page: p, commits: rows, commit: rows[i%2]})
	}
	if len(n.visits) != 100 || n.index != 99 {
		t.Fatal("unexpected trail length or cursor")
	}
	for i, v := range n.visits {
		if v.commits[0].SummaryOnly != (i%2 == 0) || &v.commits[0] != &n.visits[i%2].commits[0] {
			t.Fatal("lost sharing or merged distinct metadata sources", i)
		}
	}
}

func TestNavigationReleasesDiscardedWindows(t *testing.T) {
	n := navigation{visits: make([]visit, 0, 101)}
	add := func() {
		n.push(visit{page: &page{}, saved: &savedPage{}, commits: []gitread.Commit{{OID: "window"}}})
	}
	for range 100 {
		add()
	}
	discarded := &n.visits[0]
	add()
	if discarded.page != nil || discarded.commits != nil || discarded.saved != nil {
		t.Fatal("evicted visit still holds its history window")
	}
	n.index = 2
	forward := n.visits[4:]
	add()
	if len(n.visits) != 4 || n.can(1) {
		t.Fatal("unexpected navigation branch")
	}
	for _, v := range forward {
		if v.page != nil || v.commits != nil || v.saved != nil {
			t.Fatal("truncated visit still holds its history window")
		}
	}
}

func TestNavigationReconcileSharesCompletedWindows(t *testing.T) {
	a, s, p := selectionFixture(t, 3, 40)
	p.row = 0
	p.commit = p.commits[0]
	p.currentPath = "original.txt"
	n := &s.navigation
	n.push(currentVisit(p))
	first := n.visits[0].saved
	data := append([]gitread.Commit(nil), p.commits...)
	// Publish a distinct visit using a partial window, then complete it
	// without pushing another navigation stop.
	p.query.Text = "alternate"
	p.commits = p.commits[:1:1]
	p.currentPath = "new.txt"
	n.push(currentVisit(p))
	p.commits = data
	a.reconcileNavigationPage(p, true)
	if len(n.visits) != 2 || n.index != 1 || n.visits[0].saved != first || first.CurrentPath != "original.txt" || n.visits[1].saved.CurrentPath != "new.txt" {
		t.Fatal("window completion lost a visit or its reading")
	}
	for _, stop := range n.visits {
		if &stop.commits[0] != &data[0] {
			t.Fatal("completed window retained an equivalent old array")
		}
	}
	changed := append([]gitread.Commit(nil), data...)
	changed[2].Message = "replacement"
	p.commits = changed
	a.reconcileNavigationPage(p, true)
	if n.visits[0].commits[2].Message == changed[2].Message || &n.visits[1].commits[0] != &changed[0] {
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
	p.commits = []gitread.Commit{{OID: "merge", Parents: []string{"main", "side"}}, {OID: "main", Parents: []string{"root"}}, {OID: "side", Parents: []string{"root"}}, {OID: "root"}}
	p.folds["merge"] = true
	if !revealCommit(p, "side") || p.folds["merge"] || p.row < 0 || p.graph.Rows[p.row].Commit.OID != "side" || !p.selected.Has("side") {
		t.Fatal("folded target was not revealed")
	}
	p.historyStart = 194
	v := capturePage(p)
	fresh := newPage(p.repo, "history", "history")
	applyPageInputs(fresh, v)
	if fresh.historyStart != 194 || fresh.query.Skip != 194 {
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
	p.commits = []gitread.Commit{{OID: "first"}}
	p.more = true
	v := currentVisit(p)
	p.historyStart = 194
	p.more = false
	p.primaryJob.Busy = true
	generation := p.primaryJob.Seq
	restoreHistoryWindow(p, v)
	if !p.more || p.historyStart != 0 || p.primaryJob.Busy || p.primaryJob.Seq == generation {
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
	p.commits = []gitread.Commit{{OID: "merge", Parents: []string{"main", "side"}}, {OID: "main", Parents: []string{"base"}}, {OID: "side", Parents: []string{"base"}}, {OID: "base"}}
	p.graph = graph.Build(p.commits, nil)
	before := &p.graph.Rows[0]
	p.selected.Add("side")
	if !revealCommit(p, "main") || &p.graph.Rows[0] != before || p.row != 1 || p.selected.Len() != 1 || !p.selected.Has("main") {
		t.Fatal("visible jump rebuilt layout or lost identity")
	}
	if revealCommit(p, "missing") || p.row != 1 || !p.selected.Has("main") {
		t.Fatal("unknown jump changed selection")
	}
}
