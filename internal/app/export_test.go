package app

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"xggit/internal/pagekind"
	"xggit/internal/searchread"
	"xggit/internal/workspacenav"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"

	"github.com/egoist/mygo/ui"
)

func TestSearchExportsPreserveSpecialTextAndAppliedQuery(t *testing.T) {
	hits := []gitread.Match{{Path: "a,\"\tfile.go", Line: 7, Text: "中文,\"quoted\"\t"}}
	data, err := searchExport("/repo", "version", "applied", true, hits, "csv")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(string(data))).ReadAll()
	if err != nil || len(rows) != 2 || rows[1][2] != "applied" || rows[1][4] != hits[0].Path || rows[1][6] != hits[0].Text {
		t.Fatal(rows, err)
	}
	data, err = searchExport("/repo", "version", "applied", true, hits, "json")
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Text    string
		Regexp  bool
		Matches []gitread.Match
	}
	if err = json.Unmarshal(data, &payload); err != nil || payload.Text != "applied" || !payload.Regexp || !reflect.DeepEqual(payload.Matches, hits) {
		t.Fatal(payload, err)
	}
	co := gitread.Commit{OID: "hash", Message: "subject\n\nbody,\"quote\"\n", Author: "中文"}
	data, err = historyExport("/repo", gitread.Query{}, []gitread.Commit{co}, "csv")
	if err != nil {
		t.Fatal(err)
	}
	rows, err = csv.NewReader(strings.NewReader(string(data))).ReadAll()
	if err != nil || rows[1][8] != co.Message {
		t.Fatal(rows, err)
	}
}

// Test-only setup uses the production prepare/install boundary, with explicit
// confirmed overwrite. No former exporter execution chain is retained.
func installPreparedExportFixture(path string, data []byte) error {
	p, err := prepareExport(context.Background(), path, func(_ context.Context, w io.Writer) error { _, err := w.Write(data); return err })
	if err != nil {
		return err
	}
	defer p.discard()
	return p.install(false)
}

func TestPreparedExportReplacesWholeFileAndCleansTemporaryFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "result.patch")
	if err := os.WriteFile(path, []byte("long previous contents"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := installPreparedExportFixture(path, []byte("short")); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "short" {
		t.Fatal(string(data), err)
	}
	if err = installPreparedExportFixture(dir, []byte("cannot replace directory")); err == nil {
		t.Fatal("invalid destination accepted")
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
}
func TestSelectedSearchResultsAndRestoreUseOnlyChosenRows(t *testing.T) {
	p := newPage(&gitread.Repo{Path: "/repo"}, "", "search")
	p.draft = p.draft.WithText("needle")
	p.sourceRev = strings.Repeat("a", 40)
	p.matches = []gitread.Match{{Path: "a", Line: 1, Text: "needle"}, {Path: "a", Line: 3, Text: "needle again"}, {Path: "b", Line: 1, Text: "needle"}}
	p.matchRow = 1
	p.matchSelected.Add(0)
	p.matchSelected.Add(2)
	chosen := selectedMatches(p)
	if len(chosen) != 2 || chosen[1].Path != "b" {
		t.Fatal(chosen)
	}
	p.searchSubset = []searchread.Target{{Path: "a", Line: 3}, {Path: "b", Line: 1}}
	restored := newPage(p.repo, "", "search")
	applyPageInputs(restored, capturePage(p))
	hits := searchread.Filter(p.matches, restored.searchSubset)
	if len(hits) != 2 || hits[0].Line != 3 || hits[1].Path != "b" {
		t.Fatal(hits)
	}
	p.matchSelected.Clear()
	if len(selectedMatches(p)) != 0 {
		t.Fatal("deselection ignored")
	}
}
func TestSearchNextPreviousButtonsAndMultiSelection(t *testing.T) {
	a := &App{prefs: defaults()}
	p := newPage(&gitread.Repo{}, "", "search")
	p.sourceRev = strings.Repeat("a", 40)
	p.draft = p.draft.WithText("hit")
	p.matchRow = 0
	p.matchSelected.Add(0)
	p.matches = []gitread.Match{{Path: "a.go", Line: 1, Text: "hit"}, {Path: "a.go", Line: 2, Text: "hit"}}
	p.searchReading = searchReading{row: 0, text: "hit", path: "a.go", lines: []string{"hit", "hit"}, files: 1}
	a.sessions = workspacenav.Of(&session{repo: p.repo, pages: workspacenav.Of(p)})
	a.uiPost = func(func()) { t.Fatal("cached navigation unexpectedly read Git") }
	tt := ui.NewTester(func(c *ui.Context) { a.matchesView(c, a.sessions.At(0), p) }, 900, 600)
	if err := tt.Click("下一个搜索结果"); err != nil {
		t.Fatal(err)
	}
	if p.matchRow != 1 || p.matchSelected.Len() != 1 || !p.matchSelected.Has(1) {
		t.Fatal("next lost selection", p.matchRow)
	}
	if err := tt.Click("上一个搜索结果"); err != nil {
		t.Fatal(err)
	}
	if p.matchRow != 0 || !p.matchSelected.Has(0) {
		t.Fatal("previous lost selection")
	}
}
func TestArtifactIntentAndExactHistorySelectionPersist(t *testing.T) {
	r := &gitread.Repo{Path: "/repo", EmptyTree: strings.Repeat("e", 40)}
	co := gitread.Commit{OID: strings.Repeat("b", 40), Parents: []string{strings.Repeat("a", 40)}}
	p := newPage(r, "", "artifact")
	p.commit = co
	p.artifactKind = "mail-patch"
	p.Comparison = gitread.Comparison{Old: co.Parents[0], New: co.OID}
	if !artifactMailAvailableForTest(p) {
		t.Fatal("ordinary commit unavailable")
	}
	p.kind = "compare"
	if artifactMailAvailableForTest(p) {
		t.Fatal("pinned comparison treated as mail commit")
	}
	p.kind = "artifact"
	p.selected.Add(co.OID)
	p.selected.Add(co.Parents[0])
	if artifactMailAvailableForTest(p) {
		t.Fatal("two-commit comparison treated as mail commit")
	}
	p.query.Exact = []string{co.OID, co.Parents[0]}
	q := newPage(r, "", "")
	applyPageInputs(q, capturePage(p))
	if q.artifactKind != "mail-patch" || q.Comparison != p.Comparison || !reflect.DeepEqual(q.query.Exact, p.query.Exact) {
		t.Fatal("lost export or selection descriptor")
	}
	p.query.Exact[0] = "changed"
	if q.query.Exact[0] == "changed" {
		t.Fatal("shared mutable exact query")
	}
}

func TestCancelArtifactPreservesRefreshAndRestoreDescriptor(t *testing.T) {
	r := &gitread.Repo{Path: "/repo"}
	p := newPage(r, "", "artifact")
	p.artifactKind = "mail-patch"
	p.commit = gitread.Commit{OID: strings.Repeat("b", 40)}
	p.Comparison = gitread.Comparison{Old: strings.Repeat("a", 40), New: p.commit.OID}
	p.fileJob.Busy = true
	stale := p.fileJob.Seq
	cancelPageRead(p)
	(&App{}).completeTask(&p.fileJob, stale, func() { p.artifactKind = "wrong" }, nil, cmdkernel.DiscardCanceledRead)
	q := newPage(r, "", "artifact")
	saved := capturePage(p)
	applyPageInputs(q, saved)
	if p.fileJob.Busy || q.artifactKind != "mail-patch" || q.Comparison != p.Comparison || saved.Commit != p.commit.OID || saved.Commit == "" {
		t.Fatal("cancel lost descriptor", saved)
	}
	if q.Comparison.Old == "" || q.Comparison.New == "" {
		t.Fatal("refresh cannot regenerate")
	}
}

func TestArtifactTabNamesDistinguishCommitFromEndpointComparison(t *testing.T) {
	a := &App{prefs: defaults()}
	p := newPage(nil, "", "artifact")
	p.Comparison = gitread.Comparison{Old: strings.Repeat("a", 40), New: strings.Repeat("b", 40)}
	p.artifactKind = "patch"
	pair := artifactTitle(a, p)
	p.artifactKind = "mail-patch"
	single := artifactTitle(a, p)
	if pair == single || !strings.Contains(pair, "aaaaaaaaa → bbbbbbbbb") || !strings.Contains(single, "提交 Patch") {
		t.Fatal(pair, single)
	}
}

func TestCancelSingleFileCommandKeepsReadingAndRejectsLateResult(t *testing.T) {
	a, _, p := operationFixture(t)
	p.kind = "working"
	p.Scope = "unstaged"
	p.Comparison = gitread.Comparison{Scope: "unstaged"}
	p.currentPath = "kept.txt"
	p.file = gitread.File{Path: p.currentPath}
	p.files = []gitread.File{p.file}
	p.raw = []byte("kept content")
	p.largeFile = true
	p.fileSize = 16 << 20
	p.draft = p.draft.WithText("unsubmitted cancel draft")
	p.fileJob.Busy = true
	stale := p.fileJob.Seq
	canceled := false
	p.fileJob.Cancel = func() { canceled = true }
	result := a.ExecuteUICommand(a.pageCommandRequest("page.cancel", "{}"))
	if result.Status != "completed" || !canceled || p.fileJob.Busy || len(p.files) != 1 || p.currentPath != "kept.txt" || string(p.raw) != "kept content" || !p.largeFile || p.Comparison.Scope != "unstaged" {
		t.Fatal(result, p.currentPath, p.Comparison)
	}
	a.completeTask(&p.fileJob, stale, func() { p.raw = []byte("late wrong content") }, nil, cmdkernel.DiscardCanceledRead)
	if string(p.raw) != "kept content" {
		t.Fatal("late canceled file applied")
	}
	saved := pageSnapshot(p)
	q := newPage(p.repo, "restore", "working")
	applyPageInputs(q, saved)
	if q.currentPath != p.currentPath || q.Comparison != p.Comparison || q.draft.Text() != p.draft.Text() {
		t.Fatal("cancel lost restore identity", saved)
	}
	if result := a.ExecuteUICommand(a.pageCommandRequest("page.cancel", "{}")); result.Error == nil {
		t.Fatal("idle cancel accepted")
	}
}
func TestCancelWorkingDetailRetainsRefreshScope(t *testing.T) {
	_, _, p := operationFixture(t)
	p.kind = "working"
	p.Scope = "unstaged"
	p.Comparison = gitread.Comparison{Scope: "unstaged"}
	p.detailJob.Busy = true
	cancelPageRead(p)
	if p.Comparison.Scope != "unstaged" || p.Scope != "unstaged" || p.detailJob.Busy {
		t.Fatal("working refresh lost scope", p.Comparison, p.Scope)
	}
}

func TestCancelCompareAndStashRetainRefreshDescriptors(t *testing.T) {
	for _, kind := range []string{"compare", "stash"} {
		t.Run(kind, func(t *testing.T) {
			a, _, p := operationFixture(t)
			p.kind = pagekind.Kind(kind)
			p.commit = gitread.Commit{OID: strings.Repeat("b", 40)}
			p.Comparison = gitread.Comparison{Old: strings.Repeat("a", 40), New: p.commit.OID}
			p.detailJob.Busy = true
			comp, commit := p.Comparison, p.commit.OID
			result := a.ExecuteUICommand(a.pageCommandRequest("page.cancel", "{}"))
			if result.Status != "completed" {
				t.Fatal(result)
			}
			saved := pageSnapshot(p)
			q := newPage(p.repo, "restored", pagekind.Kind(kind))
			applyPageInputs(q, saved)
			if p.Comparison != comp || p.commit.OID != commit || saved.Commit != commit || q.Comparison != comp {
				t.Fatal("cancel lost page descriptor", saved)
			}
		})
	}
}
func TestCancelComparisonThenRefreshReadsSameEndpoints(t *testing.T) {
	a, p, wait := readingFixture(t)
	p.kind = "compare"
	comp := p.Comparison
	p.detailJob.Busy = true
	readRun(t, a, wait, "page.cancel", cmdexec.Args{})
	readRun(t, a, wait, "page.refresh", cmdexec.Args{})
	if p.Comparison != comp || !p.hasDiff() || len(p.files) == 0 {
		t.Fatal("canceled comparison cannot refresh", p.Comparison, p.detailJob.Err, p.fileJob.Err)
	}
}

func artifactMailAvailableForTest(p *page) bool {
	source, err := prepareArtifactSource(p, "")
	return err == nil && source.mail
}
