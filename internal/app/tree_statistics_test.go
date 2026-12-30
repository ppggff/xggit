package app

import (
	"context"
	"testing"
	"xggit/internal/detailread"
	"xggit/internal/feature/files"
	"xggit/internal/filetreeview"
	"xggit/internal/gitread"

	"github.com/egoist/mygo/ui"
)

func TestTreeStatisticsLoadThroughCommandAndDoNotChangeSourceIdentity(t *testing.T) {
	a, p, wait := readingFixture(t)
	before := p.Comparison()
	result := wait(a.ExecuteUICommand(a.pageCommandRequest("detail.mode", `{"mode":"tree"}`)))
	if result.Status != "completed" {
		t.Fatal(result)
	}
	var model filetreeview.Snapshot
	tt := ui.NewTester(func(c *ui.Context) {
		model, _ = files.Rows(a.filesPage(p), files.Look{Text: func(key string) string { return tr(c, key) }, Icon: files.FileIcon, Status: a.paint(c).Status})
	}, 500, 300)
	node, ok := model.Node("README.md")
	if !ok || !node.Stats.Known || node.Stats.Added != 3 || node.Stats.Deleted != 1 || node.Status != "M" {
		t.Fatal("missing actual Git comparison statistics", node)
	}
	if source, _ := p.files.Listed("README.md"); source.Status != "" || source.OldPath != "" {
		t.Fatal("presentation changed tree source identity")
	}
	plan, err := a.prepareDetailRead(p, nil, nil)
	if err != nil || plan.TreeRequest.CachedChanges == nil {
		t.Fatal("immutable comparison stats not reused", err)
	}
	// Even an otherwise matching directory cache cannot leak another comparison.
	{
		updatedComparison := p.Comparison()
		updatedComparison.Old = p.Comparison().New
		p.installPageState(p.WithComparison(updatedComparison))
	}
	tt.Frame()
	node, _ = model.Node("README.md")
	if node.Stats.Known || node.Status != "" {
		t.Fatal("stale comparison statistics", node)
	}
	plan, err = a.prepareDetailRead(p, nil, nil)
	if err != nil || plan.TreeRequest.CachedChanges != nil {
		t.Fatal("different comparison reused statistics", err)
	}
	p.installPageState(p.WithComparison(before))
}

func TestTreeStatisticsFailureDoesNotBlockSourceBrowsing(t *testing.T) {
	_, p, _ := readingFixture(t)
	bad := gitread.Comparison{Old: "missing-parent", New: p.Comparison().New}
	result, err := detailread.Tree(context.Background(), p.repo, detailread.TreeRequest{Revision: p.Comparison().New, Comparison: &bad})
	if err != nil || len(result.Dirs[""]) == 0 || result.StatisticsError == "" || result.Changes != nil {
		t.Fatal("statistics failure hid tree or fabricated data", result, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := detailread.Tree(ctx, p.repo, detailread.TreeRequest{Revision: p.Comparison().New, Comparison: &bad}); err == nil {
		t.Fatal("cancel ignored")
	}
}

func TestTreeStatisticsOnlyFileHistory(t *testing.T) {
	a, p, wait := readingFixture(t)
	{
		nextQuery := p.timeline.Query()
		p.State, nextQuery.Path = p.WithKind("file").WithOnlyFile(true), "README.md"
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	result := wait(a.ExecuteUICommand(a.pageCommandRequest("detail.mode", `{"mode":"tree"}`)))
	if result.Status != "completed" || p.files.Len() != 1 {
		t.Fatal("only-file tree changed scope", result, p.files.Len())
	}
	file := p.files.Files()[0]
	if file.Stats == nil || file.Stats.Added != 3 || file.Stats.Deleted != 1 || file.OldPath != "" || file.Status != "" {
		t.Fatal("only-file statistics/identity", file)
	}
}
