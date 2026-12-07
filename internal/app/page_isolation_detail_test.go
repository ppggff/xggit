package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestPageIsolationDetailTargetDuringReadAndRecovery(t *testing.T) {
	a, p, queue := historyReadFixture(t)
	s := a.current()
	old := p.detailSnapshot
	oldText := bodyTextForTest(t, p, "new")
	tt := ui.NewTester(func(c *ui.Context) { a.detailView(c, s, p) }, 1000, 550)
	target := p.commits[1].OID
	r := selectHistory(t, a, p, uiCommandArgs{Mode: "replace", Commits: []string{target}})
	if r.Status != "accepted" || !detailTargetPending(p) || renderedDetailPage(p) != old {
		t.Fatal("cross-target read did not retain the original display")
	}
	tt.Frame()
	if tt.HasText("读取当前目标…") {
		t.Fatal("detail inserted a duplicate progress label")
	}
	if _, ok := tt.Find("文件工具栏分隔线"); !ok || a.fileTreeMounted != old || a.fileBodyMounted != old ||
		!old.loadingSnapshot || bodyTextForTest(t, old, "new") != oldText {
		t.Fatal("file list or Diff was cleared while preparing the new target")
	}
	commands := len(a.commands.order)
	if err := tt.Click("other.txt"); err != nil {
		t.Fatal(err)
	}
	if len(a.commands.order) != commands {
		t.Fatal("the snapshot's file row dispatched a command")
	}
	state := a.UIState().Repositories[0].Pages[0]
	if contentAvailable(p) || a.diffUIState(p) != nil || !state.ReadingPending || state.SelectedTarget == nil ||
		state.SelectedTarget.Commit != target || state.DisplayedTarget == nil ||
		state.DisplayedTarget.Commit != old.commit.OID || state.DisplayedTarget.File != old.currentPath {
		t.Fatal("query or commands expose old body as new target")
	}
	attempt := a.ExecuteUICommand(a.pageCommandRequest("file.select", string(commandArguments(uiCommandArgs{Page: p.id, Path: "other.txt"}))))
	if attempt.Status != "rejected" {
		t.Fatal("old displayed file could be selected during the new read", attempt)
	}
	result := finishHistorySelection(t, a, queue, r)
	if result.Status != "completed" || detailTargetPending(p) {
		t.Fatal("new target failed to install", result.Error)
	}
	tt.Frame()
	if _, ok := tt.Find("文件工具栏分隔线"); !ok || a.fileTreeMounted != p || a.fileBodyMounted != p ||
		bodyTextForTest(t, p, "new") == oldText || a.error != "" {
		t.Fatal("file list and Diff did not switch together", a.error)
	}
	if p.commit.OID != target || a.UIState().Repositories[0].Pages[0].DisplayedTarget.Commit != target {
		t.Fatal("displayed target differs from selection")
	}
	rememberDetail(p)
	p.selectionPending = true
	if detailTargetPending(p) || displayedDetailPage(p) != p.detailSnapshot {
		t.Fatal("same-target refresh did not retain existing display")
	}
}
