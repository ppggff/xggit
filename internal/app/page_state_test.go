package app

import (
	"reflect"
	"slices"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
)

// A change names every field it may touch. The state it starts from and every
// other field stay as they were.
func TestPageStateChangesOnlyWhatItNames(t *testing.T) {
	target := readtarget.ReadingTarget{Comparison: gitread.Comparison{Old: "a", New: "b", Scope: "all"}, Scope: "all", SinglePath: "x", Side: 1}
	repo := &gitread.Repo{Path: "/one"}
	start := pageState{
		id: "1", title: "one", kind: pagekind.History, repo: repo, ReadingTarget: target,
		commit: gitread.Commit{OID: "c", Parents: []string{"p"}}, file: gitread.File{Path: "f"},
		currentPath: "f", sourceRev: "r", sourcePath: "s", mode: 1, preview: 1,
	}
	before := start.detached()
	other := &gitread.Repo{Path: "/two"}
	for name, test := range map[string]struct {
		next pageState
		want func(*pageState)
	}{
		"id":         {start.withID("2"), func(s *pageState) { s.id = "2" }},
		"title":      {start.withTitle("two"), func(s *pageState) { s.title = "two" }},
		"kind":       {start.withKind(pagekind.File), func(s *pageState) { s.kind = pagekind.File }},
		"repo":       {start.withRepo(other), func(s *pageState) { s.repo = other }},
		"only file":  {start.withOnlyFile(true), func(s *pageState) { s.onlyFile = true }},
		"target":     {start.withTarget(readtarget.ReadingTarget{}), func(s *pageState) { s.ReadingTarget = readtarget.ReadingTarget{} }},
		"comparison": {start.withComparison(gitread.Comparison{New: "z"}), func(s *pageState) { s.Comparison = gitread.Comparison{New: "z"} }},
		"scope":      {start.withScope("staged"), func(s *pageState) { s.Scope = "staged" }},
		"side":       {start.withSide(0), func(s *pageState) { s.Side = 0 }},
		"commit":     {start.withCommit(gitread.Commit{OID: "d"}), func(s *pageState) { s.commit = gitread.Commit{OID: "d"} }},
		"file":       {start.withFile(gitread.File{Path: "g"}), func(s *pageState) { s.file = gitread.File{Path: "g"} }},
		"path":       {start.withPath("g"), func(s *pageState) { s.currentPath = "g" }},
		"source":     {start.withSource("v", "g"), func(s *pageState) { s.sourceRev, s.sourcePath = "v", "g" }},
		"revision":   {start.withRevision("v"), func(s *pageState) { s.sourceRev = "v" }},
		"mode":       {start.withMode(0), func(s *pageState) { s.mode = 0 }},
		"preview":    {start.withPreview(2), func(s *pageState) { s.preview = 2 }},
	} {
		want := before.detached()
		test.want(&want)
		if reflect.DeepEqual(want, before) {
			t.Fatalf("%s: the case changes nothing", name)
		}
		if !reflect.DeepEqual(test.next, want) {
			t.Errorf("%s: got %+v, want %+v", name, test.next, want)
		}
	}
	if !reflect.DeepEqual(start, before) {
		t.Errorf("the original changed: %+v", start)
	}
}

// The detail kept on screen while the next one is read must not follow the page.
func TestRememberedDetailKeepsItsState(t *testing.T) {
	p := newPage(&gitread.Repo{Path: t.TempDir()}, "one", pagekind.Commit)
	parents := []string{"first", "second"}
	p.pageState = p.withCommit(gitread.Commit{OID: "c", Parents: parents}).withPath("a.go").withSource("rev", "old.go").withMode(1)
	rememberDetail(p)
	shown := p.detail.shown
	p.readWorkingScope("staged")
	p.pageState = p.withTitle("two").withPath("b.go").withSource("", "").withMode(0)
	parents[0] = "changed"
	if shown.id != p.id || shown.title != "one" || shown.currentPath != "a.go" || shown.sourceRev != "rev" || shown.sourcePath != "old.go" || shown.mode != 1 || shown.Scope != "" || !slices.Equal(shown.commit.Parents, []string{"first", "second"}) {
		t.Errorf("the kept detail follows the page: %+v", shown.pageState)
	}
	if p.Scope != "staged" || p.Comparison.Scope != "staged" {
		t.Errorf("a working page reads one scope in both places: %+v", p.ReadingTarget)
	}
}

// What belonged to the file shown before is not read again for the next target.
func TestAnotherTargetDropsTheLastFileReading(t *testing.T) {
	a, p, queue := historyReadFixture(t)
	wait := func(r cmdexec.Result) cmdexec.Result { return finishHistorySelection(t, a, queue, r) }
	first, second := p.timeline.Commits()[0], p.timeline.Commits()[1]
	p.pageState = p.withSource("rev", "old.go").withPreview(2)
	installFileIdentity(p, gitread.File{Path: "next.go"})
	if p.currentPath != "next.go" || p.sourceRev != "" || p.sourcePath != "" || p.preview != 0 {
		t.Error("another file keeps the last source", p.pageState)
	}
	p.pageState = p.withMode(1).withSide(1).withScope("staged")
	a.applySelectedCommitState(p, second)
	if p.commit.OID != second.OID || p.mode != 0 || p.Side != 0 || p.Scope != "" || p.Comparison.New != second.OID {
		t.Error("another commit keeps the last target", p.pageState)
	}
	p.pageState = p.withMode(1).withScope("staged")
	r := selectHistory(t, a, p, historyChoiceInput{Mode: "replace", Commits: []string{second.OID, first.OID}})
	if p.commit.OID != first.OID || p.mode != 0 || p.Scope != "" || p.Comparison.Old != second.OID {
		t.Error("two commits keep the last target", p.pageState)
	}
	wait(r)
	readRun(t, a, wait, "comparison.pin", cmdexec.Empty{})
	p = a.current().current()
	p.pageState = p.withMode(1)
	readRun(t, a, wait, "comparison.inspect", compareExample{Target: second.OID})
	if p.commit.OID != second.OID || p.mode != 0 {
		t.Error("the inspected commit keeps the comparison's mode", p.pageState)
	}
	readRun(t, a, wait, "comparison.inspect", cmdexec.Empty{})
	if p.mode != 1 {
		t.Error("the comparison came back in another mode", p.pageState)
	}
}

// A diff to export has every line, whatever the page it comes from leaves out.
func TestExportedDiffKeepsWhitespaceChanges(t *testing.T) {
	a, p, queue := historyReadFixture(t)
	wait := func(r cmdexec.Result) cmdexec.Result { return finishHistorySelection(t, a, queue, r) }
	comparison := p.Comparison
	comparison.IgnoreSpace = true
	p.pageState = p.withComparison(comparison)
	readRun(t, a, wait, "artifact.open", tabExample{Kind: "diff"})
	if q := a.current().current(); q == p || q.kind != pagekind.Artifact || q.Comparison.IgnoreSpace || q.Comparison.New != comparison.New || !p.Comparison.IgnoreSpace {
		t.Error("the exported diff follows the page's whitespace option", q.pageState)
	}
}

// Stopping a read of the working tree keeps what the page compares.
func TestCanceledReadKeepsTheComparison(t *testing.T) {
	p := newPage(&gitread.Repo{Path: t.TempDir()}, "one", pagekind.Compare)
	comparison := gitread.Comparison{Old: "a", New: "b"}
	p.pageState = p.withCommit(gitread.Commit{OID: "b"}).withComparison(comparison)
	cancelPageRead(p)
	if p.commit.OID != "b" || p.Comparison != comparison {
		t.Error("the comparison was lost", p.pageState)
	}
}
