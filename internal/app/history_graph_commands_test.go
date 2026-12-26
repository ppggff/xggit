package app

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/stdwidgets"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func historyGraphFixture(t *testing.T) (*App, *page, string, string, func(cmdexec.Result) cmdexec.Result) {
	t.Helper()
	a, p, wait := readingFixture(t)
	branch := p.repo.Branch
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", p.repo.Path, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	git("checkout", "-qb", "graph-side", "HEAD~1")
	if err := os.WriteFile(filepath.Join(p.repo.Path, "side.txt"), []byte("side body\n"), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-qm", "Side branch")
	git("checkout", "-q", branch)
	git("merge", "--no-ff", "-qm", "Merge graph-side", "graph-side")
	refreshHistoryLoadFixture(t, a, p)
	readRun(t, a, wait, "history.search", cmdexec.Args{Kind: "message", Query: cmdexec.Text("")})
	merge, side := p.commits[0].OID, ""
	for _, co := range p.commits {
		if co.Subject() == "Side branch" {
			side = co.OID
		}
	}
	if !p.canFold[merge] || side == "" || len(p.commits) != 4 {
		t.Fatal("not a closed merge", p.commits)
	}
	return a, p, merge, side, wait
}

func TestHistoryFoldCommandPreservesHiddenSelectionBodyAndRestores(t *testing.T) {
	a, p, merge, side, wait := historyGraphFixture(t)
	readRun(t, a, wait, "history.select", cmdexec.Args{Mode: "replace", Commits: []string{side}, Cursor: side})
	readRun(t, a, wait, "file.select", cmdexec.Args{Path: "side.txt"})
	p.draft = p.draft.WithText("unsubmitted").WithFilter(gitread.HistoryFilter{Path: "draft/path"})
	beforeRepo := viewerFingerprint(t, p.repo.Path)
	detail, file, tree := p.detailJob.Seq, p.fileJob.Seq, p.treeJob.Seq
	body, selected := p.fileBody.Model(), historySelectionToken(p)
	projection := historyProjectionToken(p)
	beforeRow := p.row
	p.restoreHistoryPosition(stdwidgets.ListPosition{Row: beforeRow, Offset: 3})
	r := readRun(t, a, wait, "history.fold", cmdexec.Args{Mode: "collapse", Target: merge, ProjectionToken: projection})
	state := historyGraphState(p)
	if p.row != -1 || p.hiddenGraphCursor != side || !p.selected.Has(side) || p.commit.OID != side || p.currentPath != "side.txt" || p.fileBody.Model() != body || p.detailJob.Seq != detail || p.fileJob.Seq != file || p.treeJob.Seq != tree || historySelectionToken(p) != selected || historyProjectionToken(p) == projection {
		t.Fatal("fold changed selection/body/job", state)
	}
	if state.CollapsedCount != 1 || state.HiddenCount != 1 || state.VisibleCount != 3 || state.Cursor != side || state.CursorVisible {
		t.Fatal("graph summary", state)
	}
	pos := p.historyPosition
	if pos.Row >= beforeRow || pos.Offset != 3 {
		t.Fatal("hidden top did not retain preceding anchor/offset", pos, beforeRow)
	}
	facts := presentationFacts(r, "history.graph.applied")
	if len(facts) != 1 || graphFact.In(facts[0].Before).HiddenCount != 0 || graphFact.In(facts[0].After).HiddenCount != 1 || r.Target.Revision != merge || graphFact.In(*r.Target).HiddenCount != 0 {
		t.Fatal("graph facts", r)
	}
	graphFact.In(facts[0].After).Cursor = "changed"
	again, _ := a.UICommandResult(r.RequestID)
	if graphFact.In(presentationFacts(again, "history.graph.applied")[0].After).Cursor != side || a.historyTarget(a.current(), p).ObjectIDs[0] != side {
		t.Fatal("fact aliases or hidden selection omitted")
	}
	var frozen historyFrame
	_ = ui.NewTester(func(c *ui.Context) { frozen = a.projectHistory(c, a.current(), p) }, 1100, 600)
	if frozen.model.Values().Cursor != side || frozen.model.Values().Selected[0] != side {
		t.Fatal("hidden selection missing from detached projection")
	}
	fresh := restorePresentationPage(t, p)
	if fresh.row != -1 || historyGraphCursor(fresh) != side || fresh.commit.OID != side || fresh.currentPath != "side.txt" || !fresh.selected.Has(side) || fresh.draft.Text() != "unsubmitted" || fresh.draft.Filter().Path != "draft/path" || !fresh.folds[merge] {
		t.Fatal("fold/cursor/body/draft not restored", historyGraphState(fresh))
	}
	readRun(t, a, wait, "history.fold", cmdexec.Args{Mode: "expand", Target: merge})
	if p.row != beforeRow || p.hiddenGraphCursor != "" || p.commit.OID != side || !p.selected.Has(side) {
		t.Fatal("expansion did not restore cursor")
	}
	if !reflect.DeepEqual(beforeRepo, viewerFingerprint(t, p.repo.Path)) {
		t.Fatal("fold wrote Git metadata")
	}
}

func TestHistoryFoldCommandRejectsNoopAndBackgroundOwner(t *testing.T) {
	a, p, merge, _, wait := historyGraphFixture(t)
	projection := historyProjectionToken(p)
	readRun(t, a, wait, "history.fold", cmdexec.Args{Mode: "collapse", Target: merge})
	before := a.UIState().Token
	r := readRun(t, a, wait, "history.fold", cmdexec.Args{Mode: "collapse", Target: merge})
	if len(r.Receipts) != 0 || a.UIState().Token != before {
		t.Fatal("no-op rebuilt graph", r)
	}
	for _, args := range []cmdexec.Args{
		{Mode: "expand", Target: merge, ProjectionToken: projection},
		{Mode: "collapse", Target: p.commits[len(p.commits)-1].OID},
		{Mode: "collapse", Target: merge[:10]},
		{Mode: "expand-all", Target: merge},
	} {
		r := a.ExecuteUICommand(a.pageCommandRequest("history.fold", string(cmdexec.EncodeArgs(args))))
		if r.Status != "rejected" || a.UIState().Token != before {
			t.Fatal("invalid fold changed model", args, r)
		}
	}
	s := a.current()
	other := newPage(p.repo, "foreground", "tag")
	s.pages.Append(other)
	s.pages.SelectAt(1)
	readRun(t, a, wait, "history.fold", cmdexec.Args{Mode: "expand-all", Page: p.id, Repository: a.repositoryCommandKey(s)})
	if s.current() != other || len(p.folds) != 0 || len(p.graph.Rows) != 4 {
		t.Fatal("background fold changed foreground")
	}
	v, err := a.resolveReadLifecycle("history.fold", cmdexec.Args{Mode: "collapse-all", Page: p.id})
	if err != nil {
		t.Fatal(err)
	}
	p.folds[merge] = true // Models cleanup changing the prepared fold state.
	if a.applyHistoryFold(v) == nil {
		t.Fatal("prepared plan overwrote later fold")
	}
	p.awaitRestore(&savedPage{})
	if _, err := a.resolveReadLifecycle("history.fold", cmdexec.Args{Mode: "expand-all", Page: p.id}); err == nil {
		t.Fatal("restoring page accepted folding")
	}
	p.primary.clear()
	s.pages = workspacenav.Of(other)
	if _, err := a.resolveReadLifecycle("history.fold", cmdexec.Args{Mode: "expand-all", Page: p.id}); err == nil {
		t.Fatal("closed page accepted folding")
	}
}

func TestHistoryFoldHiddenSelectionSurvivesAdditiveSelection(t *testing.T) {
	a, p, merge, side, wait := historyGraphFixture(t)
	readRun(t, a, wait, "history.select", cmdexec.Args{Mode: "replace", Commits: []string{side}, Cursor: side})
	readRun(t, a, wait, "history.fold", cmdexec.Args{Mode: "collapse", Target: merge})
	generation := p.detailJob.Seq
	r := selectHistory(t, a, p, cmdexec.Args{Mode: "ranges", Ranges: []cmdexec.SelectionRange{}})
	if r.Status != "completed" || p.selected.Len() != 1 || !p.selected.Has(side) || p.row != -1 || historyGraphCursor(p) != side || p.detailJob.Seq != generation {
		t.Fatal("cursor-only selection lost hidden commit", r)
	}
	r = wait(selectHistory(t, a, p, cmdexec.Args{Mode: "toggle", Target: merge, Cursor: merge}))
	if r.Status != "completed" || p.selected.Len() != 2 || !p.selected.Has(side) || !p.selected.Has(merge) || p.Comparison.Old != side || p.Comparison.New != merge || historyGraphCursor(p) != merge {
		t.Fatal("additive selection dropped hidden commit", r)
	}
	// Cmd-selecting the final visible row must not use the visible-only "all"
	// replacement fast path when a hidden commit is still in the candidate.
	args := cmdexec.Args{Mode: "ranges"}
	for _, row := range p.graph.Rows {
		if !p.selected.Has(row.Commit.OID) {
			args.Ranges = append(args.Ranges, cmdexec.SelectionRange{First: row.Commit.OID, Last: row.Commit.OID, Operation: "add"})
		}
	}
	if args.Mode == "all" {
		t.Fatal("native candidate would drop hidden selection")
	}
	r = wait(selectHistory(t, a, p, args))
	if r.Status != "completed" || p.selected.Len() != 4 || !p.selected.Has(side) {
		t.Fatal("native candidate lost hidden selection", r)
	}
}

func TestHistoryFoldSavedTrailHasItsOwnCursorAndLegacyReading(t *testing.T) {
	a, p, merge, side, wait := historyGraphFixture(t)
	readRun(t, a, wait, "history.select", cmdexec.Args{Mode: "replace", Commits: []string{side}, Cursor: side})
	readRun(t, a, wait, "history.fold", cmdexec.Args{Mode: "collapse", Target: merge})
	first := currentVisit(p)
	if len(first.selected) != 1 || first.selected[0] != side {
		t.Fatal("trail lost hidden selection")
	}
	readRun(t, a, wait, "history.fold", cmdexec.Args{Mode: "expand-all"})
	readRun(t, a, wait, "history.select", cmdexec.Args{Mode: "replace", Commits: []string{merge}, Cursor: merge})
	a.current().navigation = navigation{visits: []visit{first, currentVisit(p)}, index: 1}
	trail := captureTrail(a.current())
	if trail.Visits[0].Reading.HistoryCursor != side || trail.Visits[1].Reading.HistoryCursor != merge || historyGraphCursor(p) != merge {
		t.Fatal("visit borrowed current page cursor", trail)
	}
	q := newPage(p.repo, "historical visit", "history")
	b := &App{prefs: defaults()}
	s := &session{repo: p.repo, pages: workspacenav.Of(q)}
	b.sessions = workspacenav.Of(s)
	queue := fileSelectionQueue(b)
	saved := trail.Visits[0]
	q.awaitRestore(&saved)
	b.readRestoredPage(s, q)
	for q.primaryJob.Busy || q.detailJob.Busy || q.fileJob.Busy || q.treeJob.Busy {
		fileSelectionApply(t, queue)
	}
	if q.commit.OID != side || historyGraphCursor(q) != side || len(b.commands.executions) != 0 {
		t.Fatal("cold historical visit cursor/body mismatch")
	}
	s.stop()
	if b.bindingFactory != nil {
		b.bindingFactory.Close()
	}
	// Old workspaces do not have HistoryCursor; keep the restored Commit row.
	q.graph, q.commits = p.graph, p.commits
	remapHistoryGraphCursor(q, side)
	restoreHistoryReading(q, savedPage{Reading: &pageReading{}})
	if historyGraphCursor(q) != side {
		t.Fatal("legacy reading cleared restored cursor")
	}
	// Empty sessions can still inspect the command form without a panic.
	a.sessions = workspacenav.Of(&session{repo: p.repo})
	a.selectPanelCommand("history.fold")
	a.commandSuggestions("history.fold", "target")
}

func TestHistoryFoldNestedBulkAndBoundedQuery(t *testing.T) {
	a, _, p := selectionFixture(t, 0, 40)
	id := func(i int) string { return fmt.Sprintf("%040x", i) }
	co := func(i int, parents ...int) gitread.Commit {
		c := gitread.Commit{OID: id(i)}
		for _, parent := range parents {
			c.Parents = append(c.Parents, id(parent))
		}
		return c
	}
	p.commits = []gitread.Commit{co(7, 6, 5), co(6, 1), co(5, 4, 3), co(4, 2), co(3, 2), co(2, 1), co(1)}
	p.graph = graph.Build(p.commits, nil)
	idx := graph.NewFoldIndex(p.commits)
	p.canFold = map[string]bool{id(7): len(idx.Foldable(id(7))) > 0, id(5): len(idx.Foldable(id(5))) > 0}
	for _, on := range p.canFold {
		if !on {
			t.Fatal("nested fixture not foldable")
		}
	}
	r := a.ExecuteUICommand(a.pageCommandRequest("history.fold", `{"mode":"collapse-all"}`))
	if r.Status != "completed" || historyGraphState(p).CollapsedCount != 2 || len(p.graph.Rows) != 3 {
		t.Fatal("nested bulk fold", r)
	}
	r = a.ExecuteUICommand(a.pageCommandRequest("history.fold", string(cmdexec.EncodeArgs(cmdexec.Args{Mode: "expand", Target: id(7)}))))
	if r.Status != "completed" || !p.folds[id(5)] || len(p.graph.Rows) != 6 {
		t.Fatal("outer expansion forgot nested fold")
	}
	a.selectPanelCommand("history.fold")
	a.commands.panel.values["target"] = id(7)
	d, _ := findCommand("history.fold")
	var args map[string]any
	if json.Unmarshal(a.panelCommandArguments(d.UICommandSpec), &args) != nil || args["target"] != nil {
		t.Fatal("bulk form submitted hidden single target", args)
	}
	b := &App{prefs: defaults()}
	b.restoreCommandPanel(a.snapshotCommandPanel())
	if b.commands.panel.values["target"] != id(7) || b.commands.panel.values["mode"] != "collapse-all" || len(b.commands.executions) != 0 {
		t.Fatal("form not restored as draft")
	}
	for i := 8; i < 300; i++ {
		p.commits = append(p.commits, co(i, 1, 2))
	}
	state := historyGraphState(p)
	if len(state.Candidates) != 128 || state.Omitted != 166 {
		t.Fatal("unbounded graph query", len(state.Candidates), state.Omitted)
	}
}

func TestHistoryFoldNativeNodeKeyboardAndMenuUseCommand(t *testing.T) {
	a, p, merge, side, wait := historyGraphFixture(t)
	readRun(t, a, wait, "history.select", cmdexec.Args{Mode: "replace", Commits: []string{side}, Cursor: side})
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.historyView(c, a.current(), p) }, 950, 550)
	_, ok := tt.Find("Merge graph-side")
	if !ok {
		t.Fatal("merge not visible")
	}
	// Graph column is the first cell in this isolated history view.
	if err := tt.Click("点击折叠支线 · " + a.short(merge)); err != nil {
		t.Fatal(err)
	}
	if !p.folds[merge] || p.commit.OID != side || historyGraphCursor(p) != side {
		t.Fatal("node fold lost selection", p.folds, p.commit.Subject(), historyGraphCursor(p))
	}
	if a.commands.executions[a.commands.order[len(a.commands.order)-1]].Result.CommandID != "history.fold" {
		t.Fatal("node bypassed command")
	}
	if err := clickCommitTitle(tt, "Merge graph-side", 0, true); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("全部展开"); err != nil {
		t.Fatal(err)
	}
	if p.folds[merge] || len(p.graph.Rows) != 4 {
		t.Fatal("menu bypassed expansion")
	}
	if err := clickCommitTitle(tt, "Merge graph-side", 0, false); err != nil {
		t.Fatal(err)
	}
	// Selection itself can read Git; folding must not cancel that read.
	detailGeneration := p.detailJob.Seq
	tt.Key(0, ui.KeyLeft)
	if !p.folds[merge] || p.detailJob.Seq != detailGeneration {
		t.Fatal("left shortcut bypassed fold or stopped detail")
	}
	tt.Key(0, ui.KeyRight)
	if p.folds[merge] || p.detailJob.Seq != detailGeneration {
		t.Fatal("right shortcut bypassed expansion")
	}
	if err := clickCommitTitle(tt, "Side branch", 0, true); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("全部折叠（当前已加载区域）"); err != nil {
		t.Fatal(err)
	}
	if !p.folds[merge] || len(p.graph.Rows) != 3 {
		t.Fatal("menu did not collapse its own row safely")
	}
}

// Query cost only: synthetic 100k loaded commits and 10k saved merge intents.
// This does not measure graph construction or a native frame.
func BenchmarkHistoryGraphStateLarge(b *testing.B) {
	p := newPage(&gitread.Repo{}, "scale", "history")
	p.commits = make([]gitread.Commit, 100000)
	for i := range p.commits {
		id := fmt.Sprintf("%040x", i+1)
		p.commits[i] = gitread.Commit{OID: id}
		if i%10 == 0 {
			p.commits[i].Parents = []string{"parent-a", "parent-b"}
			p.folds[id], p.canFold[id] = true, true
		}
		p.graph.Rows = append(p.graph.Rows, graph.Row{Commit: &p.commits[i]})
	}
	historyGraphState(p) // Build the derived projection index before measurement.
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		historyGraphState(p)
	}
}
