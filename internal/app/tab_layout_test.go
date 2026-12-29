package app

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
	"xggit/internal/feature/workspace"

	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func TestTabLayoutSharesByKindAcrossRepositories(t *testing.T) {
	a, first, _ := readingFixture(t)
	ensureUndoStorage(t, a)
	path := filepath.Join(t.TempDir(), "second")
	if out, err := exec.Command("git", "clone", "--quiet", "--local", first.repo.Location(), path).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	repo, err := gitread.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	second := newPage(repo, "another history", "history")
	file := newPage(repo, "file history", "file")
	other := &session{repo: repo, pages: workspacenav.Of(second), commandEpoch: historyCommandIdentity.Add(1)}
	other.pages.Append(file)
	a.sessions.Append(other)
	t.Cleanup(other.stop)
	token := a.historyColumnsState(second).Token
	for _, change := range []struct {
		id   string
		args focusExample
	}{
		{"history.columns", focusExample{ColumnWidths: []cmdexec.ColumnWidth{{ID: "graph", Width: "130"}}}},
		{"files.columns", focusExample{ColumnWidths: []cmdexec.ColumnWidth{{ID: "name", Width: "170"}}}},
		{"layout.resize", focusExample{Panel: "diff-sides", Value: "63"}},
	} {
		result := a.invokeReadingPresentation(first, change.id, "test", change.args)
		if result.Status != "completed" {
			t.Fatal(change.id, result.Status, result.Error)
		}
	}
	if a.historyColumnsState(second).Widths[0].Width != "130" ||
		a.filesColumnsState(second).Widths[0].Width != "170" || a.layoutSize("diff-sides", second) != 63 {
		t.Fatal("same kind in the second repository did not read the new layout")
	}
	if len(a.historyColumnsState(file).Widths) != 0 ||
		len(a.filesColumnsState(file).Widths) != 0 || a.layoutSize("diff-sides", file) != 50 {
		t.Fatal("file history acquired a regular history layout")
	}
	stale := a.invokeReadingPresentation(second, "history.columns", "test", focusExample{ProjectionToken: token, Reset: cmdexec.Bool(true)})
	if stale.Status != "rejected" || a.historyColumnsState(first).Widths[0].Width != "130" {
		t.Fatal("stale column token acquired another repository's change", stale.Status)
	}
	saved := readTabLayoutFixtureWorkspace(t)
	reading := saved.Sessions[0].Pages[0].Reading
	if len(saved.TabLayouts) != 1 || !workspace.ColumnsEmpty(reading.Columns) ||
		!workspace.ColumnsEmpty(reading.FilesColumns) || reading.DiffSplitPercent != 0 {
		t.Fatal("shared settings were duplicated under an individual page")
	}
	a.resume.store.Close()
	reopened := &App{}
	reopened.load()
	ensureUndoStorage(t, reopened)
	fresh := newPage(repo, "new history", "history")
	if reopened.layoutSize("diff-sides", fresh) != 63 || reopened.historyColumnsState(fresh).Widths[0].Width != "130" {
		t.Fatal("new tab after restart did not use the existing shared layout")
	}
}

func TestTabLayoutResetMenuRestoresOnlyCurrentKind(t *testing.T) {
	a, history, _ := readingFixture(t)
	ensureUndoStorage(t, a)
	path := filepath.Join(t.TempDir(), "second")
	if out, err := exec.Command("git", "clone", "--quiet", "--local", history.repo.Location(), path).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	repo, err := gitread.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	other := newPage(repo, "other history", "history")
	owner := &session{repo: repo, pages: workspacenav.Of(other), commandEpoch: historyCommandIdentity.Add(1)}
	a.sessions.Append(owner)
	t.Cleanup(owner.stop)
	custom := tabLayout{
		Primary:   ui.TableLayout{Order: []string{"author", "graph"}, Widths: map[string]float32{"graph": 130}},
		Files:     ui.TableLayout{Widths: map[string]float32{"name": 170}},
		DiffSplit: 63, CommitInfoHeight: 270,
	}
	a.setTabLayout("history", custom)
	a.setTabLayout("file", tabLayout{DiffSplit: 55})
	a.setTabLayout("todo", tabLayout{PaneSplit: 190})
	history.info = history.info.WithInfo(true)
	commit, sidebar := history.CommitID(), a.prefs.Sidebar
	tt := ui.NewTester(func(c *ui.Context) { a.titleBarView(c, 1100) }, 1100, 450)
	settleKeyboard(tt)
	if err := tt.Click("应用菜单"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("恢复此类标签的默认布局"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	result := mustUICommandResult(t, a, a.commands.LatestID())
	if result.CommandID != "layout.reset" || result.Status != "completed" || len(result.Receipts) != 1 {
		t.Fatal("menu did not complete the shared layout command", result)
	}
	if a.tabLayouts["history"].Revision() != 2 || len(a.historyColumnsState(other).Widths) != 0 ||
		len(a.filesColumnsState(other).Widths) != 0 || a.layoutSize("diff-sides", other) != 50 ||
		a.layoutSize("commit-info", other) == custom.CommitInfoHeight {
		t.Fatal("same-kind layout did not reset or the old drag version survived")
	}
	if a.tabLayouts["file"].DiffSplit != 55 || a.tabLayouts["todo"].PaneSplit != 190 || history.CommitID() != commit || !history.info.Info() || a.prefs.Sidebar != sidebar {
		t.Fatal("reset changed selection, other tab kinds, or global settings")
	}
	saved := readTabLayoutFixtureWorkspace(t)
	restored := &App{}
	restored.restoreTabLayouts(saved.TabLayouts, saved.ActiveRepo, saved.Sessions, saved.SourceReadings)
	if !restored.tabLayouts["history"].Empty() || restored.tabLayouts["file"].DiffSplit != 55 || restored.commands.Len() != 0 {
		t.Fatal("reset was not persisted or workspace restore replayed it")
	}
}

func TestTabLayoutMigratesActiveCustomizationWithoutReplaying(t *testing.T) {
	history := func(width, diff float32) savedPage {
		return savedPage{Kind: "history", Reading: &pageReading{
			Columns: ui.TableLayout{Widths: map[string]float32{"Author": width}}, DiffSplitPercent: diff,
		}}
	}
	a := &App{}
	a.restoreTabLayouts(nil, "active", []savedSession{
		{Path: "other", Pages: []savedPage{history(115, 57),
			{Kind: "search", Reading: &pageReading{SearchSplit: 69, MatchesColumns: ui.TableLayout{Widths: map[string]float32{"File": 255}}}},
			{Kind: "todo", savedDiscussion: savedDiscussion{Collaboration: collaborationView{Split: 275}}}}},
		{Path: "active", Active: 1, Pages: []savedPage{history(130, 43), history(180, 64),
			{Kind: "search", Reading: &pageReading{SearchSplit: 60}}}},
	}, map[string]savedSession{
		"closed": {Pages: []savedPage{{Kind: "file", Reading: &pageReading{DiffSplitPercent: 40}}}},
	})
	if got := a.tabLayouts["history"]; got.Primary.Widths["author"] != 180 || got.DiffSplit != 64 {
		t.Fatal("active customized layout did not win", got)
	}
	if got := a.tabLayouts["search"]; got.Primary.Widths["path"] != 255 || got.PaneSplit != 69 {
		t.Fatal("default search layout masked an existing customization", got)
	}
	if a.tabLayouts["todo"].PaneSplit != 275 || a.tabLayouts["file"].DiffSplit != 40 || a.commands.Len() != 0 {
		t.Fatal("migration lost a stored layout or ran a command")
	}
	a.restoreTabLayouts(map[pagekind.Kind]tabLayout{}, "legacy", []savedSession{
		{Path: "legacy", Pages: []savedPage{history(115, 57)}},
	}, nil)
	if len(a.tabLayouts) != 0 {
		t.Fatal("an already migrated workspace resurrected obsolete per-tab settings")
	}
}

func TestTabLayoutSnapshotOmitsDormantPageCopies(t *testing.T) {
	a, first, _ := readingFixture(t)
	ensureUndoStorage(t, a)
	a.setTabLayout("history", tabLayout{
		Primary: ui.TableLayout{Widths: map[string]float32{"graph": 120}},
	})
	dormant := newPage(first.repo, "dormant", "history")
	dormant.awaitRestore(&savedPage{Kind: "history", CurrentPath: "README.md", Reading: &pageReading{
		Columns: ui.TableLayout{Widths: map[string]float32{"graph": 100}}, HistoryColumnVersion: 1, GraphX: 20,
	}})
	a.current().pages.Append(dormant)
	a.sourceReadings.Install(map[string]savedSession{"archived": {Pages: []savedPage{*dormant.parkedReading()}}})
	if err := a.checkpoint(true); err != nil {
		t.Fatal(err)
	}
	saved := readTabLayoutFixtureWorkspace(t)
	for _, p := range []savedPage{saved.Sessions[0].Pages[1], saved.SourceReadings["archived"].Pages[0]} {
		if p.CurrentPath != "README.md" || p.Reading.GraphX != 20 ||
			!workspace.ColumnsEmpty(p.Reading.Columns) || p.Reading.HistoryColumnVersion != 0 {
			t.Fatal("saved legacy layout or lost dormant reading", p.Reading)
		}
	}
	if dormant.parkedReading().Reading.Columns.Widths["graph"] != 100 ||
		a.sourceReadings.Capture()["archived"].Pages[0].Reading.Columns.Widths["graph"] != 100 ||
		saved.TabLayouts["history"].Primary.Widths["graph"] != 120 {
		t.Fatal("save mutated restore inputs or lost the canonical layout")
	}
}
