package app

import (
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/search"
	"xggit/internal/gitread"

	"github.com/egoist/mygo/ui"
)

func TestDetailSnapshotRetainsOnlyDisplayState(t *testing.T) {
	_, p, _ := historyReadFixture(t)
	{
		nextQuery := p.timeline.Query()
		nextQuery.Tips = []string{"tip"}
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	{
		nextQuery := p.timeline.Query()
		nextQuery.Exact = []string{"other"}
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	p.files = p.files.Opening("dir")
	p.readingOptions = &pageReadingOptions{Wrap: true}
	p.fileBody = p.fileBody.WithDiagrams(map[string]string{"diagram": "source"})
	showMatches(p, search.Query{}, gitread.Match{Text: "background"})
	p.searchJob.Busy, p.metadataJob.Busy = true, true
	p.awaitList(&savedPage{})
	rememberDetail(p)
	d := p.detail.shown
	if d.detailDisplayOwner != p || !d.loadingSnapshot || d.CurrentPath() != p.CurrentPath() || d.fileBody.Model() == p.fileBody.Model() || d.CommitID() != p.CommitID() {
		t.Fatal("lost displayed document")
	}
	if d.timeline.Len() != 0 || d.timeline.Visible() != 0 || d.historyIndex != nil || d.timeline.Query().Exact != nil || d.listTarget() != nil || d.search.Matches() != nil || d.bodySource.owner != nil || d.detail.shown != nil {
		t.Fatal("snapshot captured unrelated page or mount data")
	}
	for _, ref := range d.jobRefs(nil) {
		if ref.job.Busy || ref.job.Command != nil || ref.job.Cancel != nil || ref.job.Seq != 0 {
			t.Fatal("captured live task", ref.name)
		}
	}
	{
		nextQuery := p.timeline.Query()
		nextQuery.Tips[0] = "changed"
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	p.closeFolders()
	p.readingOptions.Wrap = false
	p.fileBody = p.fileBody.WithDiagram("diagram", "graph")
	if !d.files.Opened("dir") || !d.readingOptions.Wrap || d.fileBody.Diagrams()["diagram"] != "source" || d.timeline.Query().Tips[0] != "tip" {
		t.Fatal("live changes leaked into displayed state")
	}
}

func TestPageIsolationDetailTargetDuringReadAndRecovery(t *testing.T) {
	a, p, queue := historyReadFixture(t)
	s := a.current()
	old := p.detail.shown
	oldText := bodyTextForTest(t, p, "new")
	tt := ui.NewTester(func(c *ui.Context) { a.detailView(c, s, p) }, 1000, 550)
	target := p.timeline.ID(1)
	r := selectHistory(t, a, p, historyChoiceInput{Mode: "replace", Commits: []string{target}})
	if r.Status != "accepted" || !detailTargetPending(p) || renderedDetailPage(p) != old {
		t.Fatal("cross-target read did not retain the original display")
	}
	tt.Frame()
	if tt.HasText("读取当前目标…") {
		t.Fatal("detail inserted a duplicate progress label")
	}
	if _, ok := tt.Find("文件工具栏分隔线"); !ok || a.fileTreeMount.page != old || a.fileBodyMount.page != old ||
		!old.loadingSnapshot || bodyTextForTest(t, old, "new") != oldText {
		t.Fatal("file list or Diff was cleared while preparing the new target")
	}
	commands := a.commands.Len()
	if err := tt.Click("other.txt"); err != nil {
		t.Fatal(err)
	}
	if a.commands.Len() != commands {
		t.Fatal("the snapshot's file row dispatched a command")
	}
	state := a.UIState().Repositories[0].Pages[0]
	if contentAvailable(p) || a.diffUIState(p) != nil || !state.ReadingPending || state.SelectedTarget == nil ||
		state.SelectedTarget.Commit != target || state.DisplayedTarget == nil ||
		state.DisplayedTarget.Commit != old.CommitID() || state.DisplayedTarget.File != old.CurrentPath() {
		t.Fatal("query or commands expose old body as new target")
	}
	attempt := a.ExecuteUICommand(a.pageCommandRequest("file.select", string(cmdexec.EncodeArgs(tabExample{Page: p.ID(), Path: "other.txt"}))))
	if attempt.Status != "rejected" {
		t.Fatal("old displayed file could be selected during the new read", attempt)
	}
	result := finishHistorySelection(t, a, queue, r)
	if result.Status != "completed" || detailTargetPending(p) {
		t.Fatal("new target failed to install", result.Error)
	}
	tt.Frame()
	if _, ok := tt.Find("文件工具栏分隔线"); !ok || a.fileTreeMount.page != p || a.fileBodyMount.page != p ||
		bodyTextForTest(t, p, "new") == oldText || a.error != "" {
		t.Fatal("file list and Diff did not switch together", a.error)
	}
	if p.CommitID() != target || a.UIState().Repositories[0].Pages[0].DisplayedTarget.Commit != target {
		t.Fatal("displayed target differs from selection")
	}
	rememberDetail(p)
	p.detail.PendingDetail = p.detail.ExpectSelection(true)
	if detailTargetPending(p) || displayedDetailPage(p) != p.detail.shown {
		t.Fatal("same-target refresh did not retain existing display")
	}
}
