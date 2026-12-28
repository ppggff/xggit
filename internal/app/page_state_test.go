package app

import (
	"reflect"
	"slices"
	"testing"
	"xggit/internal/feature/pages"

	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
)

// A change names every field it may touch. The state it starts from and every
// other field stay as they were.
// Compare every changed field against a separately assembled expectation.
// This also verifies that installing the state leaves the repository intact.
type observedPageState struct {
	id, title, notice string
	kind              pagekind.Kind
	repo              *gitread.Repo
	onlyFile          bool // a file history shows only the changes of its file

	readtarget.ReadingTarget
	commit                gitread.Commit
	file                  gitread.File
	currentPath           string
	sourceRev, sourcePath string // the version and name of the file whose text is open
	mode, preview         int
}

func observePageState(p *page) observedPageState {
	return observedPageState{id: p.ID(), title: p.Title(), kind: p.Kind(), repo: p.repo, notice: p.Notice(), onlyFile: p.OnlyFile(), ReadingTarget: p.ReadingTarget(), commit: p.Commit(), file: p.File(), currentPath: p.CurrentPath(), sourceRev: p.SourceRevision(), sourcePath: p.SourcePath(), mode: p.Mode(), preview: p.Preview()}
}

func TestPageStateChangesOnlyWhatItNames(t *testing.T) {
	target := readtarget.ReadingTarget{Comparison: gitread.Comparison{Old: "a", New: "b", Scope: "all"}, Scope: "all", SinglePath: "x", Side: 1}
	repo := &gitread.Repo{Path: "/one"}
	initial := pages.State{}.WithID("1").WithTitle("one").WithKind(pagekind.History).WithTarget(target).
		WithCommit(gitread.Commit{OID: "c", Parents: []string{"p"}}).WithFile(gitread.File{Path: "f"}).
		WithPath("f").WithSource("r", "s").WithMode(1).WithPreview(1)
	start := pageState{repo: repo, State: initial}
	before := observePageState(&page{pageState: start})
	other := &gitread.Repo{Path: "/two"}
	for name, test := range map[string]struct {
		apply func(*page)
		want  func(*observedPageState)
	}{
		"id":         {func(p *page) { p.installPageState(p.WithID("2")) }, func(s *observedPageState) { s.id = "2" }},
		"title":      {func(p *page) { p.installPageState(p.WithTitle("two")) }, func(s *observedPageState) { s.title = "two" }},
		"kind":       {func(p *page) { p.installPageState(p.WithKind(pagekind.File)) }, func(s *observedPageState) { s.kind = pagekind.File }},
		"repo":       {func(p *page) { p.bindPageRepository(other) }, func(s *observedPageState) { s.repo = other }},
		"only file":  {func(p *page) { p.installPageState(p.WithOnlyFile(true)) }, func(s *observedPageState) { s.onlyFile = true }},
		"target":     {func(p *page) { p.installPageState(p.WithTarget(readtarget.ReadingTarget{})) }, func(s *observedPageState) { s.ReadingTarget = readtarget.ReadingTarget{} }},
		"comparison": {func(p *page) { p.installPageState(p.WithComparison(gitread.Comparison{New: "z"})) }, func(s *observedPageState) { s.Comparison = gitread.Comparison{New: "z"} }},
		"scope":      {func(p *page) { p.installPageState(p.WithScope("staged")) }, func(s *observedPageState) { s.Scope = "staged" }},
		"side":       {func(p *page) { p.installPageState(p.WithSide(0)) }, func(s *observedPageState) { s.Side = 0 }},
		"commit":     {func(p *page) { p.installPageState(p.WithCommit(gitread.Commit{OID: "d"})) }, func(s *observedPageState) { s.commit = gitread.Commit{OID: "d"} }},
		"file":       {func(p *page) { p.installPageState(p.WithFile(gitread.File{Path: "g"})) }, func(s *observedPageState) { s.file = gitread.File{Path: "g"} }},
		"path":       {func(p *page) { p.installPageState(p.WithPath("g")) }, func(s *observedPageState) { s.currentPath = "g" }},
		"source":     {func(p *page) { p.installPageState(p.WithSource("v", "g")) }, func(s *observedPageState) { s.sourceRev, s.sourcePath = "v", "g" }},
		"revision":   {func(p *page) { p.installPageState(p.WithRevision("v")) }, func(s *observedPageState) { s.sourceRev = "v" }},
		"mode":       {func(p *page) { p.installPageState(p.WithMode(0)) }, func(s *observedPageState) { s.mode = 0 }},
		"preview":    {func(p *page) { p.installPageState(p.WithPreview(2)) }, func(s *observedPageState) { s.preview = 2 }},
		"notice":     {func(p *page) { p.installPageState(p.WithNotice("notice")) }, func(s *observedPageState) { s.notice = "notice" }},
	} {
		want := observePageState(&page{pageState: start})
		test.want(&want)
		if reflect.DeepEqual(want, before) {
			t.Fatalf("%s: the case changes nothing", name)
		}
		p := &page{pageState: start}
		test.apply(p)
		if got := observePageState(p); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %+v, want %+v", name, got, want)
		}
	}
	if got := observePageState(&page{pageState: start}); !reflect.DeepEqual(got, before) {
		t.Errorf("the original changed: %+v", got)
	}
}

// The detail kept on screen while the next one is read must not follow the page.
func TestRememberedDetailKeepsItsState(t *testing.T) {
	p := newPage(&gitread.Repo{Path: t.TempDir()}, "one", pagekind.Commit)
	parents := []string{"first", "second"}
	p.installPageState(p.WithCommit(gitread.Commit{OID: "c", Parents: parents}).WithPath("a.go").WithSource("rev", "old.go").WithMode(1))
	rememberDetail(p)
	shown := p.detail.shown
	p.installPageState(p.WithWorkingScope("staged"))
	p.installPageState(p.WithTitle("two").WithPath("b.go").WithSource("", "").WithMode(0))
	parents[0] = "changed"
	if shown.ID() != p.ID() || shown.Title() != "one" || shown.CurrentPath() != "a.go" || shown.SourceRevision() != "rev" || shown.SourcePath() != "old.go" || shown.Mode() != 1 || shown.Scope() != "" || !slices.Equal(shown.Commit().Parents, []string{"first", "second"}) {
		t.Errorf("the kept detail follows the page: %+v", shown.pageState)
	}
	if p.Scope() != "staged" || p.Comparison().Scope != "staged" {
		t.Errorf("a working page reads one scope in both places: %+v", p.ReadingTarget())
	}
}

// What belonged to the file shown before is not read again for the next target.
func TestAnotherTargetDropsTheLastFileReading(t *testing.T) {
	a, p, queue := historyReadFixture(t)
	wait := func(r cmdexec.Result) cmdexec.Result { return finishHistorySelection(t, a, queue, r) }
	first, second := p.timeline.Commits()[0], p.timeline.Commits()[1]
	p.installPageState(p.WithSource("rev", "old.go").WithPreview(2))
	installFileIdentity(p, gitread.File{Path: "next.go"})
	if p.CurrentPath() != "next.go" || p.SourceRevision() != "" || p.SourcePath() != "" || p.Preview() != 0 {
		t.Error("another file keeps the last source", p.pageState)
	}
	p.installPageState(p.WithMode(1).WithSide(1).WithScope("staged"))
	a.applySelectedCommitState(p, second)
	if p.CommitID() != second.OID || p.Mode() != 0 || p.Side() != 0 || p.Scope() != "" || p.Comparison().New != second.OID {
		t.Error("another commit keeps the last target", p.pageState)
	}
	p.installPageState(p.WithMode(1).WithScope("staged"))
	r := selectHistory(t, a, p, historyChoiceInput{Mode: "replace", Commits: []string{second.OID, first.OID}})
	if p.CommitID() != first.OID || p.Mode() != 0 || p.Scope() != "" || p.Comparison().Old != second.OID {
		t.Error("two commits keep the last target", p.pageState)
	}
	wait(r)
	readRun(t, a, wait, "comparison.pin", cmdexec.Empty{})
	p = a.current().current()
	p.installPageState(p.WithMode(1))
	readRun(t, a, wait, "comparison.inspect", compareExample{Target: second.OID})
	if p.CommitID() != second.OID || p.Mode() != 0 {
		t.Error("the inspected commit keeps the comparison's mode", p.pageState)
	}
	readRun(t, a, wait, "comparison.inspect", cmdexec.Empty{})
	if p.Mode() != 1 {
		t.Error("the comparison came back in another mode", p.pageState)
	}
}

// A diff to export has every line, whatever the page it comes from leaves out.
func TestExportedDiffKeepsWhitespaceChanges(t *testing.T) {
	a, p, queue := historyReadFixture(t)
	wait := func(r cmdexec.Result) cmdexec.Result { return finishHistorySelection(t, a, queue, r) }
	comparison := p.Comparison()
	comparison.IgnoreSpace = true
	p.installPageState(p.WithComparison(comparison))
	readRun(t, a, wait, "artifact.open", tabExample{Kind: "diff"})
	if q := a.current().current(); q == p || q.Kind() != pagekind.Artifact || q.Comparison().IgnoreSpace || q.Comparison().New != comparison.New || !p.Comparison().IgnoreSpace {
		t.Error("the exported diff follows the page's whitespace option", q.pageState)
	}
}

// Stopping a read of the working tree keeps what the page compares.
func TestCanceledReadKeepsTheComparison(t *testing.T) {
	p := newPage(&gitread.Repo{Path: t.TempDir()}, "one", pagekind.Compare)
	comparison := gitread.Comparison{Old: "a", New: "b"}
	p.installPageState(p.WithCommit(gitread.Commit{OID: "b"}).WithComparison(comparison))
	cancelPageRead(p)
	if p.CommitID() != "b" || p.Comparison() != comparison {
		t.Error("the comparison was lost", p.pageState)
	}
}
