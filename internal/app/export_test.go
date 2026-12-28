package app

import (
	"reflect"
	"strings"
	"testing"
	"xggit/internal/feature/export"
	"xggit/internal/feature/search"
	"xggit/internal/pagekind"
	"xggit/internal/searchread"
	"xggit/internal/workspacenav"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"

	"github.com/egoist/mygo/ui"
)

func TestSelectedSearchResultsAndRestoreUseOnlyChosenRows(t *testing.T) {
	p := newPage(&gitread.Repo{Path: "/repo"}, "", "search")
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("needle"))
	p.installPageState(p.WithRevision(strings.Repeat("a", 40)))
	showMatches(p, search.Query{Text: "needle"}, gitread.Match{Path: "a", Line: 1, Text: "needle"}, gitread.Match{Path: "a", Line: 3, Text: "needle again"}, gitread.Match{Path: "b", Line: 1, Text: "needle"})
	selectRows(p, 1, 0, 2)
	chosen := p.search.MarkedMatches()
	if len(chosen) != 2 || chosen[1].Path != "b" {
		t.Fatal(chosen)
	}
	p.search = p.search.Within([]searchread.Target{{Path: "a", Line: 3}, {Path: "b", Line: 1}})
	restored := newPage(p.repo, "", "search")
	applyPageInputs(restored, capturePage(p))
	hits := searchread.Filter(p.search.Matches(), restored.search.Subset())
	if len(hits) != 2 || hits[0].Line != 3 || hits[1].Path != "b" {
		t.Fatal(hits)
	}
	selectRows(p, 1)
	if len(p.search.MarkedMatches()) != 0 {
		t.Fatal("deselection ignored")
	}
}
func TestSearchNextPreviousButtonsAndMultiSelection(t *testing.T) {
	a := &App{prefs: defaults()}
	p := newPage(&gitread.Repo{}, "", "search")
	p.installPageState(p.WithRevision(strings.Repeat("a", 40)))
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("hit"))
	showMatches(p, search.Query{Text: "hit"}, gitread.Match{Path: "a.go", Line: 1, Text: "hit"}, gitread.Match{Path: "a.go", Line: 2, Text: "hit"})
	showNearby(p, "hit", "hit")
	a.sessions = workspacenav.Of(&session{repo: p.repo, pages: workspacenav.Of(p)})
	a.uiPost = func(func()) { t.Fatal("cached navigation unexpectedly read Git") }
	tt := ui.NewTester(func(c *ui.Context) { a.matchesView(c, a.sessions.At(0), p) }, 900, 600)
	if err := tt.Click("下一个搜索结果"); err != nil {
		t.Fatal(err)
	}
	if p.search.Row() != 1 || p.search.Marked().Len() != 1 || !p.search.Marked().Has(1) {
		t.Fatal("next lost selection", p.search.Row())
	}
	if err := tt.Click("上一个搜索结果"); err != nil {
		t.Fatal(err)
	}
	if p.search.Row() != 0 || !p.search.Marked().Has(0) {
		t.Fatal("previous lost selection")
	}
}
func TestArtifactIntentAndExactHistorySelectionPersist(t *testing.T) {
	r := &gitread.Repo{Path: "/repo", EmptyTree: strings.Repeat("e", 40)}
	co := gitread.Commit{OID: strings.Repeat("b", 40), Parents: []string{strings.Repeat("a", 40)}}
	p := newPage(r, "", "artifact")
	p.installPageState(p.WithCommit(co))
	p.fileBody = p.fileBody.WithArtifact("mail-patch", p.fileBody.ArtifactName())
	p.installPageState(p.WithComparison(gitread.Comparison{Old: co.Parents[0], New: co.OID}))
	if !artifactMailAvailableForTest(p) {
		t.Fatal("ordinary commit unavailable")
	}
	p.installPageState(p.WithKind("compare"))
	if artifactMailAvailableForTest(p) {
		t.Fatal("pinned comparison treated as mail commit")
	}
	p.installPageState(p.WithKind("artifact"))
	p.timeline = p.timeline.Adding(co.OID)
	p.timeline = p.timeline.Adding(co.Parents[0])
	if artifactMailAvailableForTest(p) {
		t.Fatal("two-commit comparison treated as mail commit")
	}
	{
		nextQuery := p.timeline.Query()
		nextQuery.Exact = []string{co.OID, co.Parents[0]}
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	q := newPage(r, "", "")
	applyPageInputs(q, capturePage(p))
	if q.fileBody.ArtifactKind() != "mail-patch" || q.Comparison() != p.Comparison() || !reflect.DeepEqual(q.timeline.Query().Exact, p.timeline.Query().Exact) {
		t.Fatal("lost export or selection descriptor")
	}
	{
		nextQuery := p.timeline.Query()
		nextQuery.Exact[0] = "changed"
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	if q.timeline.Query().Exact[0] == "changed" {
		t.Fatal("shared mutable exact query")
	}
}

func TestCancelArtifactPreservesRefreshAndRestoreDescriptor(t *testing.T) {
	r := &gitread.Repo{Path: "/repo"}
	p := newPage(r, "", "artifact")
	p.fileBody = p.fileBody.WithArtifact("mail-patch", p.fileBody.ArtifactName())
	p.installPageState(p.WithCommit(gitread.Commit{OID: strings.Repeat("b", 40)}))
	p.installPageState(p.WithComparison(gitread.Comparison{Old: strings.Repeat("a", 40), New: p.CommitID()}))
	p.fileJob.Busy = true
	stale := p.fileJob.Seq
	cancelPageRead(p)
	(&App{}).completeTask(&p.fileJob, stale, func() { p.fileBody = p.fileBody.WithArtifact("wrong", p.fileBody.ArtifactName()) }, nil, cmdkernel.DiscardCanceledRead)
	q := newPage(r, "", "artifact")
	saved := capturePage(p)
	applyPageInputs(q, saved)
	if p.fileJob.Busy || q.fileBody.ArtifactKind() != "mail-patch" || q.Comparison() != p.Comparison() || saved.Commit != p.CommitID() || saved.Commit == "" {
		t.Fatal("cancel lost descriptor", saved)
	}
	if q.Comparison().Old == "" || q.Comparison().New == "" {
		t.Fatal("refresh cannot regenerate")
	}
}

func TestArtifactTabNamesDistinguishCommitFromEndpointComparison(t *testing.T) {
	a := &App{prefs: defaults()}
	p := newPage(nil, "", "artifact")
	p.installPageState(p.WithComparison(gitread.Comparison{Old: strings.Repeat("a", 40), New: strings.Repeat("b", 40)}))
	p.fileBody = p.fileBody.WithArtifact("patch", p.fileBody.ArtifactName())
	pair := artifactTitle(a, p)
	p.fileBody = p.fileBody.WithArtifact("mail-patch", p.fileBody.ArtifactName())
	single := artifactTitle(a, p)
	if pair == single || !strings.Contains(pair, "aaaaaaaaa → bbbbbbbbb") || !strings.Contains(single, "提交 Patch") {
		t.Fatal(pair, single)
	}
}

func TestCancelSingleFileCommandKeepsReadingAndRejectsLateResult(t *testing.T) {
	a, _, p := operationFixture(t)
	p.installPageState(p.WithKind("working"))
	p.installPageState(p.WithScope("unstaged"))
	p.installPageState(p.WithComparison(gitread.Comparison{Scope: "unstaged"}))
	p.installPageState(p.WithPath("kept.txt"))
	p.installPageState(p.WithFile(gitread.File{Path: p.CurrentPath()}))
	p.files = p.files.WithFiles([]gitread.File{p.File()}, p.Mode() == 1)
	p.fileBody = p.fileBody.WithRaw([]byte("kept content"))
	p.fileBody = p.fileBody.WithNotice(p.fileBody.Module(), true, p.fileBody.Size(), p.fileBody.DiffSize())
	p.fileBody = p.fileBody.WithNotice(p.fileBody.Module(), p.fileBody.Large(), 16<<20, p.fileBody.DiffSize())
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted cancel draft"))
	p.fileJob.Busy = true
	stale := p.fileJob.Seq
	canceled := false
	p.fileJob.Cancel = func() { canceled = true }
	result := a.ExecuteUICommand(a.pageCommandRequest("page.cancel", "{}"))
	if result.Status != "completed" || !canceled || p.fileJob.Busy || p.files.Len() != 1 || p.CurrentPath() != "kept.txt" || p.fileBody.Text() != "kept content" || !p.fileBody.Large() || p.Comparison().Scope != "unstaged" {
		t.Fatal(result, p.CurrentPath(), p.Comparison())
	}
	a.completeTask(&p.fileJob, stale, func() { p.fileBody = p.fileBody.WithRaw([]byte("late wrong content")) }, nil, cmdkernel.DiscardCanceledRead)
	if p.fileBody.Text() != "kept content" {
		t.Fatal("late canceled file applied")
	}
	saved := pageSnapshot(p)
	q := newPage(p.repo, "restore", "working")
	applyPageInputs(q, saved)
	if q.CurrentPath() != p.CurrentPath() || q.Comparison() != p.Comparison() || q.timeline.Draft().Text() != p.timeline.Draft().Text() {
		t.Fatal("cancel lost restore identity", saved)
	}
	if result := a.ExecuteUICommand(a.pageCommandRequest("page.cancel", "{}")); result.Error == nil {
		t.Fatal("idle cancel accepted")
	}
}
func TestCancelWorkingDetailRetainsRefreshScope(t *testing.T) {
	_, _, p := operationFixture(t)
	p.installPageState(p.WithKind("working"))
	p.installPageState(p.WithScope("unstaged"))
	p.installPageState(p.WithComparison(gitread.Comparison{Scope: "unstaged"}))
	p.detailJob.Busy = true
	cancelPageRead(p)
	if p.Comparison().Scope != "unstaged" || p.Scope() != "unstaged" || p.detailJob.Busy {
		t.Fatal("working refresh lost scope", p.Comparison(), p.Scope())
	}
}

func TestCancelCompareAndStashRetainRefreshDescriptors(t *testing.T) {
	for _, kind := range []string{"compare", "stash"} {
		t.Run(kind, func(t *testing.T) {
			a, _, p := operationFixture(t)
			p.installPageState(p.WithKind(pagekind.Kind(kind)))
			p.installPageState(p.WithCommit(gitread.Commit{OID: strings.Repeat("b", 40)}))
			p.installPageState(p.WithComparison(gitread.Comparison{Old: strings.Repeat("a", 40), New: p.CommitID()}))
			p.detailJob.Busy = true
			comp, commit := p.Comparison(), p.CommitID()
			result := a.ExecuteUICommand(a.pageCommandRequest("page.cancel", "{}"))
			if result.Status != "completed" {
				t.Fatal(result)
			}
			saved := pageSnapshot(p)
			q := newPage(p.repo, "restored", pagekind.Kind(kind))
			applyPageInputs(q, saved)
			if p.Comparison() != comp || p.CommitID() != commit || saved.Commit != commit || q.Comparison() != comp {
				t.Fatal("cancel lost page descriptor", saved)
			}
		})
	}
}
func TestCancelComparisonThenRefreshReadsSameEndpoints(t *testing.T) {
	a, p, wait := readingFixture(t)
	p.installPageState(p.WithKind("compare"))
	comp := p.Comparison()
	p.detailJob.Busy = true
	readRun(t, a, wait, "page.cancel", cmdexec.Empty{})
	readRun(t, a, wait, "page.refresh", cmdexec.Empty{})
	if p.Comparison() != comp || !p.hasDiff() || p.files.Len() == 0 {
		t.Fatal("canceled comparison cannot refresh", p.Comparison(), p.detailJob.Err, p.fileJob.Err)
	}
}

func artifactMailAvailableForTest(p *page) bool {
	v, err := export.NewArtifact(artifactOrigin(p, ""), "")
	return err == nil && v.Kind("patch") == "mail-patch"
}

func TestArtifactIsNotMadeFromAPageBeingRead(t *testing.T) {
	co := gitread.Commit{OID: strings.Repeat("b", 40), Parents: []string{strings.Repeat("a", 40)}}
	for name, read := range map[string]func(p *page){
		"snapshot": func(p *page) { p.loadingSnapshot = true },
		"file":     func(p *page) { p.fileJob.Busy = true },
		"detail":   func(p *page) { p.detailJob.Busy = true },
	} {
		p := newPage(&gitread.Repo{Path: "/repo", EmptyTree: strings.Repeat("e", 40)}, "", "file")
		p.installPageState(p.WithCommit(co).WithComparison(gitread.Comparison{Old: co.Parents[0], New: co.OID}))
		if artifactOrigin(p, "").Reading {
			t.Fatal("an idle page is being read")
		}
		read(p)
		if !artifactOrigin(p, "").Reading {
			t.Error(name, "is taken for finished")
		}
	}
}

func TestArtifactPageHasItsNameAndForgetsAnOldMessage(t *testing.T) {
	a, _, wait := readingFixture(t)
	readRun(t, a, wait, "artifact.open", tabExample{Kind: "diff"})
	p := a.current().current()
	if p.fileBody.ArtifactName() != export.ArtifactName("diff", a.short(p.Comparison().Old), a.short(p.Comparison().New)) || p.Title() != artifactTitle(a, p) || p.Title() == "" {
		t.Fatal(p.fileBody.ArtifactName(), p.Title())
	}
	p.info = p.info.WithNotice("old")
	a.loadArtifact(p)
	if p.info.Notice() != "" {
		t.Fatal("keeps", p.info.Notice())
	}
	a.cancelUICommands()
}
