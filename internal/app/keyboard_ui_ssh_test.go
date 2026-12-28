package app

import (
	"maps"
	"testing"
	"xggit/internal/feature/workspace"

	"github.com/egoist/mygo/ui"

	"xggit/internal/workspacenav"
)

// Real owned OpenSSH/native Git and actual global/native SDK input controls.
// macOS IME/window acceptance remains a separate final candidate requirement.
func TestKeyboardUIRealSSHRefreshFocusDraftAndIndependentRestore(t *testing.T) {
	f, dir := ownedCatalogReadSSHFixture(t, "keyboard-ui")
	a, _, _ := operationFixture(t)
	a.sessions = workspacenav.Tabs[*session]{}
	ensureUndoStorage(t, a)
	a.loadCatalog()
	if a.catalog.Broken() != "" {
		t.Fatal(a.catalog.Broken())
	}
	if a.catalog.Store() != nil {
		t.Cleanup(a.catalog.Store().Close)
	}
	q := fileSelectionQueue(a)
	t.Cleanup(func() {
		a.cancelUICommands()
		for _, s := range a.sessions.All() {
			s.stop()
		}
		if a.bindingFactory != nil {
			a.bindingFactory.Close()
		}
	})
	opened := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageExportRequest("repo.ssh.open", sourceExample{Host: f.Host, Path: f.Repo, Git: dir + "/git", Adapter: "ssh-native"})))
	if opened.Status != "completed" {
		t.Fatal(opened.Status, opened.Error)
	}
	s, p := a.current(), a.current().current()
	a.refreshTheme()
	tt := ui.NewTester(a.view, 1100, 800)
	tt.Key(ui.Cmd, ui.KeyR)
	refresh := mustUICommandResult(t, a, a.commands.LatestID())
	if refresh.CommandID != "page.refresh" {
		t.Fatal("global shortcut did not preserve semantic refresh", refresh.CommandID, a.error)
	}
	refresh = waitReadLifecycle(t, a, q, refresh)
	tt.Frame()
	if refresh.Status != "completed" || !p.primaryReady {
		t.Fatal("actual remote refresh", refresh.Status, refresh.Error)
	}
	bound := false
	for _, task := range refresh.Tasks {
		bound = bound || task.Binding != nil && task.Binding.Backend == "ssh-native" && task.ExecutionID == refresh.RequestID
	}
	if !bound {
		t.Fatal("shortcut refresh lost original SSH Binding")
	}
	tt.Key(ui.Cmd, ui.Key2)
	settleKeyboard(tt)
	tt.Key(ui.Cmd, ui.KeyF)
	settleKeyboard(tt)
	if !tt.Focused("历史搜索") {
		t.Fatal("native remote query focus", a.UIState().Focus, a.error)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("unsubmitted remote draft")
	settleKeyboard(tt)
	if p.timeline.Draft().Text() != "unsubmitted remote draft" || p.timeline.Query().Text == p.timeline.Draft().Text() || p.primaryJob.Busy {
		t.Fatal("focus/native edit submitted remote query", p.timeline.Draft().Text(), p.timeline.Query().Text, a.error)
	}
	if err := a.checkpoint(true); err != nil {
		t.Fatal(err)
	}
	saved := capturePage(p)
	focus := a.resume.input.Focus()
	positions := maps.Clone(a.resume.input.Positions())
	serial := a.keyboard.Serial()
	roots := a.commands.Len()
	rebuilt := newPage(p.repo, p.Title(), p.Kind())
	applyPageInputs(rebuilt, saved)
	rebuilt.awaitRestore(&saved)
	s.pages.Replace(s.pages.Index(), rebuilt)
	a.resume.input = workspace.NewInputs(a.resume.input.Positions(), a.resume.input.Focus(), positions, focus)
	tt.Frame()
	for rebuilt.primaryJob.Busy || rebuilt.detailJob.Busy || rebuilt.fileJob.Busy {
		fileSelectionApply(t, q)
		tt.Frame()
	}
	settleKeyboard(tt)
	if rebuilt.timeline.Draft().Text() != "unsubmitted remote draft" || rebuilt.timeline.Query().Text == rebuilt.timeline.Draft().Text() || a.commands.Len() != roots || a.keyboard.Serial() != serial || !tt.Focused("历史搜索") {
		t.Fatal("independent remote restore replayed/fresh-focused or lost draft", rebuilt.timeline.Draft().Text(), rebuilt.timeline.Query().Text, a.UIState().Focus, a.error)
	}
	t.Log("actual global/native SDK + real owned SSH: original refresh Binding, semantic focus, unsubmitted input, independent snapshot input/focus install without roots or fresh focus serial; remote Git unchanged")
}
