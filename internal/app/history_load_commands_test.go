package app

import (
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/history"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/stdwidgets"

	"github.com/egoist/mygo/ui"
)

func historyLoadFixture(t *testing.T) (*App, *page, func(cmdexec.Result) cmdexec.Result) {
	t.Helper()
	a, p, wait := readingFixture(t)
	for i := 0; i < 5; i++ {
		cmd := exec.Command("git", "-C", p.repo.Path, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-qm", "More history")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	a.prefs.HistoryBatch, a.prefs.AutoHistoryLimit = 2, 0
	refreshHistoryLoadFixture(t, a, p)
	readRun(t, a, wait, "history.search", historyMenuInput{Kind: "message", Query: cmdexec.Text("")})
	if p.timeline.Len() != 2 || !p.timeline.More() {
		t.Fatal("fixture did not page", p.timeline.Len(), p.timeline.More())
	}
	return a, p, wait
}

func refreshHistoryLoadFixture(t *testing.T, a *App, p *page) {
	t.Helper()
	r, err := gitread.Open(t.Context(), p.repo.Path)
	if err != nil {
		t.Fatal(err)
	}
	refs, err := r.Refs(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	a.current().repo, p.repo, a.current().refs = r, r, refs
}

func TestHistoryLoadCommandContinuesIndexPreservesDraftAndRestores(t *testing.T) {
	a, p, wait := historyLoadFixture(t)
	index, selected, comparison := p.historyIndex, p.CommitID(), p.Comparison()
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted load draft").WithFilter(gitread.HistoryFilter{Path: "draft/path"}))
	{
		nextFolds := p.timeline.Folds()
		nextFolds["unused"] = false
		p.timeline = p.timeline.WithFolds(nextFolds)
	}
	beforeRepo := viewerFingerprint(t, p.repo.Path)
	r := readRun(t, a, wait, "history.load", historyMenuInput{Mode: "next"})
	if p.historyIndex != index || p.timeline.Len() != 4 || p.CommitID() != selected || p.Comparison() != comparison || p.timeline.Query().Text != "" || p.timeline.Draft().Text() != "unsubmitted load draft" || p.timeline.Draft().Filter().Path != "draft/path" {
		t.Fatal("continuation changed query/selection", r.Status)
	}
	facts := presentationFacts(r, "page.body.ready")
	if history.HistoryWindowFact.In(*r.Target).Loaded != 2 || len(facts) != 1 || history.HistoryWindowFact.In(facts[0].After).Loaded != 4 {
		t.Fatal("window facts", r)
	}
	r = readRun(t, a, wait, "history.load", historyMenuInput{Mode: "all"})
	if p.timeline.Len() != 7 || p.timeline.More() || p.historyIndex != index || historyWindow(p).Start != 0 {
		t.Fatal("all rebuilt traversal", r)
	}
	seen := map[string]bool{}
	for _, commit := range p.timeline.Commits() {
		if seen[commit.OID] {
			t.Fatal("duplicate boundary")
		}
		seen[commit.OID] = true
	}
	copy, _ := a.UICommandResult(r.RequestID)
	history.HistoryWindowFact.In(*copy.Target).Loaded = 999
	again, _ := a.UICommandResult(r.RequestID)
	if history.HistoryWindowFact.In(*again.Target).Loaded != 4 {
		t.Fatal("window aliases model/result")
	}
	fresh := restorePresentationPage(t, p)
	if fresh.timeline.Len() != 7 || fresh.timeline.Draft().Text() != p.timeline.Draft().Text() || fresh.timeline.Draft().Filter() != p.timeline.Draft().Filter() || fresh.CommitID() != p.CommitID() || !reflect.DeepEqual(fresh.timeline.Folds(), p.timeline.Folds()) {
		t.Fatal("history window/drafts not restored")
	}
	if !reflect.DeepEqual(beforeRepo, viewerFingerprint(t, p.repo.Path)) {
		t.Fatal("load wrote repository")
	}
	before := a.UIState().Token
	r = a.ExecuteUICommand(a.pageCommandRequest("history.load", `{"mode":"next"}`))
	if r.Status != "rejected" || a.UIState().Token != before {
		t.Fatal("end of history mutated", r)
	}
	a.selectPanelCommand("history.load")
	a.commandPanel.State = a.commandPanel.WithField("mode", "all")
	b := &App{prefs: defaults()}
	b.restoreCommandPanel(a.snapshotCommandPanel())
	if b.commandPanel.Value("mode") != "all" || b.commands.Len() != 0 {
		t.Fatal("form replayed")
	}
}

func TestHistoryLoadCommandKeepsInflightDetail(t *testing.T) {
	a, p, _ := historyLoadFixture(t)
	queue := fileSelectionQueue(a)
	selected := a.ExecuteUICommand(a.pageCommandRequest("history.select", string(cmdexec.EncodeArgs(historyChoiceInput{Mode: "replace", Commits: []string{p.timeline.ID(1)}}))))
	var detail func()
	select {
	case detail = <-queue:
	case <-time.After(10 * time.Second):
		t.Fatal("detail did not prepare")
	}
	generation := p.detailJob.Seq
	r := a.ExecuteUICommand(a.pageCommandRequest("history.load", `{"mode":"next"}`))
	fileSelectionApply(t, queue)
	r, _ = a.UICommandResult(r.RequestID)
	if r.Status != "completed" || !p.detailJob.Busy || p.detailJob.Seq != generation {
		t.Fatal("paging canceled in-flight detail", r.Status)
	}
	detail()
	selected, _ = a.UICommandResult(selected.RequestID)
	selected = waitReadLifecycle(t, a, queue, selected)
	if selected.Status != "completed" || !detailFileBelongsToSelection(p) {
		t.Fatal("selected detail lost after paging", selected.Status)
	}
}

func TestHistoryLoadAfterChangedDisplayedRevision(t *testing.T) {
	a, p, wait := readingFixture(t)
	cmd := exec.Command("git", "-C", p.repo.Path, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-qm", "Third")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	a.prefs.HistoryBatch, a.prefs.AutoHistoryLimit = 2, 0
	refreshHistoryLoadFixture(t, a, p)
	readRun(t, a, wait, "history.search", historyMenuInput{Kind: "message", Query: cmdexec.Text("")})
	if !p.timeline.More() || p.timeline.Len() != 2 {
		t.Fatal("missing first page")
	}
	readRun(t, a, wait, "history.select", historyChoiceInput{Mode: "replace", Commits: []string{p.timeline.ID(0)}})
	queue := fileSelectionQueue(a)
	selected := selectHistory(t, a, p, historyChoiceInput{Mode: "replace", Commits: []string{p.timeline.ID(1)}})
	detail := receiveProfileCallback(t, queue)
	original := p.SourceRevision()
	load := a.ExecuteUICommand(a.pageCommandRequest("history.load", `{"mode":"next"}`))
	publish := receiveProfileCallback(t, queue)
	detail()
	if r, _ := a.UICommandResult(selected.RequestID); r.Status != "completed" || p.SourceRevision() == original || p.CurrentPath() == "" {
		t.Fatal("did not change the displayed revision", r.Status, r.Error)
	}
	shown := p.SourceRevision()
	publish()
	result, _ := a.UICommandResult(load.RequestID)
	if result.Status != "completed" || p.timeline.Len() != 3 || p.SourceRevision() != shown || p.timeline.More() {
		t.Fatal("history delivery conflicted with the displayed file", result.Status, p.timeline.Len())
	}
}

func TestHistoryLoadCommandReconcilesFoldChangedDuringRead(t *testing.T) {
	a, p, wait := historyLoadFixture(t)
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", p.repo.Path, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	branch := p.repo.Branch
	git("checkout", "-qb", "fold-side", "HEAD~2")
	git("commit", "--allow-empty", "-qm", "Side")
	git("checkout", "-q", branch)
	git("merge", "--no-ff", "-qm", "Merge fold-side", "fold-side")
	a.prefs.HistoryBatch = 6
	refreshHistoryLoadFixture(t, a, p)
	readRun(t, a, wait, "history.search", historyMenuInput{Kind: "message", Query: cmdexec.Text("")})
	merge := p.timeline.ID(0)
	if !p.timeline.CanFold()[merge] || !p.timeline.More() {
		t.Fatal("fixture lacks foldable merge", p.timeline.CanFold())
	}
	queue := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageCommandRequest("history.load", `{"mode":"next"}`))
	var pending func()
	select {
	case pending = <-queue:
	case <-time.After(10 * time.Second):
		t.Fatal("load did not prepare")
	}
	a.fold(p, merge, true)
	pending()
	r, _ = a.UICommandResult(r.RequestID)
	want := graph.Build(p.timeline.Commits(), p.timeline.Folds())
	// Compare all layout data independently of the per-build hash seed.
	if r.Status != "completed" || !p.timeline.Folds()[merge] || !reflect.DeepEqual(p.timeline.Graph().CloneRows(), want) {
		t.Fatal("published stale fold projection", r.Status)
	}
	if len(want.Rows) >= p.timeline.Len() {
		t.Fatal("no commits hidden")
	}
	positions := historyProjection(p).Index()
	wantPositions := make(map[string]int, len(want.Rows))
	for i, row := range want.Rows {
		wantPositions[row.Commit.OID] = i
	}
	for _, co := range p.timeline.Commits() {
		i, ok := positions.Lookup(co.OID)
		expected, visible := wantPositions[co.OID]
		if i != expected || ok != visible {
			t.Fatal("published positions disagree with current folds", i, expected, ok, visible)
		}
	}
}

func TestHistoryLoadCommandLocatedPrefixKeepsLaterSelectionAndTop(t *testing.T) {
	a, p, wait := historyLoadFixture(t)
	window, more, err := p.historyIndex.Read(t.Context(), 3, 2)
	if err != nil {
		t.Fatal(err)
	}
	p.timeline = p.timeline.WithCommits(window).WithGraph(graph.Build(window, p.timeline.Folds())).WithStart(3).WithMore(more)
	{
		nextQuery := p.timeline.Query()
		nextQuery.Skip = 3
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	readRun(t, a, wait, "history.select", historyChoiceInput{Mode: "replace", Commits: []string{window[0].OID}})
	p.restoreHistoryPosition(stdwidgets.ListPosition{Row: 1, Offset: .25})
	queue := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageCommandRequest("history.load", `{"mode":"all"}`))
	var pending func()
	select {
	case pending = <-queue:
	case <-time.After(10 * time.Second):
		t.Fatal("load did not prepare")
	}
	chosen := a.ExecuteUICommand(a.pageCommandRequest("history.select", string(cmdexec.EncodeArgs(historyChoiceInput{Mode: "replace", Commits: []string{window[1].OID}}))))
	chosen = waitReadLifecycle(t, a, queue, chosen)
	if chosen.Status != "completed" {
		t.Fatal(chosen)
	}
	pending()
	r, _ = a.UICommandResult(r.RequestID)
	if r.Status != "completed" || p.timeline.Start() != 0 || p.timeline.Len() != 7 || p.CommitID() != window[1].OID || p.timeline.VisibleID(p.timeline.Row()) != window[1].OID {
		t.Fatal("prefix replaced newer selection", r.Status)
	}
	pos := p.timeline.Position()
	if p.timeline.VisibleID(pos.Row) != window[1].OID {
		t.Fatal("lost live top anchor", pos)
	}
}

func TestHistoryLoadCommandBackgroundCancelAndRetiredSource(t *testing.T) {
	for _, mode := range []string{"background", "cancel", "epoch"} {
		t.Run(mode, func(t *testing.T) {
			a, p, _ := historyLoadFixture(t)
			s := a.current()
			oldCount := p.timeline.Len()
			front := newPage(p.repo, "foreground", "tag")
			s.pages.Append(front)
			s.pages.SelectAt(1)
			queue := fileSelectionQueue(a)
			r := a.ExecuteUICommand(a.pageCommandRequest("history.load", string(cmdexec.EncodeArgs(historyMenuInput{Mode: "next", Page: p.ID()}))))
			if r.Status != "accepted" {
				t.Fatal(r)
			}
			if mode == "cancel" {
				a.ExecuteUICommand(a.pageCommandRequest("task.cancel", string(cmdexec.EncodeArgs(historyMenuInput{Job: "history", Page: p.ID()}))))
			}
			if mode == "epoch" {
				s.commandEpoch++
			}
			r = waitReadLifecycle(t, a, queue, r)
			if s.current() != front {
				t.Fatal("background load stole focus")
			}
			if mode == "background" {
				if r.Status != "completed" || p.timeline.Len() != 4 {
					t.Fatal(r.Status)
				}
			} else if r.Status != "canceled" || p.timeline.Len() != oldCount || len(bodyFacts(r)) != 0 {
				t.Fatal("late window published", r.Status)
			}
		})
	}
}

func TestComparisonSwapCommandRestoresAndRejectsRootAndBusy(t *testing.T) {
	a, p, wait := readingFixture(t)
	old := p.Comparison()
	file := p.CurrentPath()
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted swap draft"))
	r := readRun(t, a, wait, "comparison.swap", cmdexec.Empty{})
	if p.Comparison().Old != old.New || p.Comparison().New != old.Old || p.CurrentPath() != file || p.timeline.Draft().Text() != "unsubmitted swap draft" || len(lifecycleFacts(r)) != 1 {
		t.Fatal("swap", r.Status, p.Comparison())
	}
	if !comparisonOptions(p).SwapAvailable {
		t.Fatal("missing availability")
	}
	fresh := restorePresentationPage(t, p)
	if fresh.Comparison() != p.Comparison() || fresh.CurrentPath() != p.CurrentPath() || fresh.timeline.Draft().Text() != p.timeline.Draft().Text() {
		t.Fatal("swapped comparison did not restore")
	}
	front := newPage(p.repo, "foreground", "tag")
	a.current().pages.Append(front)
	a.current().pages.SelectAt(1)
	readRun(t, a, wait, "comparison.swap", cmdexec.Address{Page: p.ID()})
	if p.Comparison() != old || a.current().current() != front {
		t.Fatal("background swap")
	}
	a.current().pages.SelectAt(0)
	{
		updatedComparison := p.Comparison()
		updatedComparison.Old = p.repo.EmptyTree
		p.installPageState(p.WithComparison(updatedComparison))
	}
	before := a.UIState().Token
	r = a.ExecuteUICommand(a.pageCommandRequest("comparison.swap", `{}`))
	if r.Status != "rejected" || a.UIState().Token != before {
		t.Fatal("root swap changed model")
	}
	p.installPageState(p.WithComparison(old))
	p.fileJob.Busy = true
	r = a.ExecuteUICommand(a.pageCommandRequest("comparison.swap", `{}`))
	p.fileJob.Busy = false
	if r.Status != "rejected" {
		t.Fatal("busy swap accepted")
	}
}

func TestWorktreeActivationExplicitPageAndLaterTabKeepsForeground(t *testing.T) {
	for _, background := range []bool{true, false} {
		t.Run(map[bool]string{true: "background", false: "later-tab"}[background], func(t *testing.T) {
			a, p, _ := readingFixture(t)
			s := a.current()
			dir := filepath.Join(t.TempDir(), "linked")
			cmd := exec.Command("git", "-C", p.repo.Path, "-c", "core.hooksPath=/dev/null", "worktree", "add", "--detach", dir, p.repo.Head)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatal(err, string(out))
			}
			dir, _ = filepath.EvalSymlinks(dir)
			ws, err := s.repo.Worktrees(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			s.worktrees = ws
			front := newPage(p.repo, "keep foreground", "tag")
			s.pages.Append(front)
			if background {
				s.pages.SelectAt(1)
			}
			queue := fileSelectionQueue(a)
			showActivity(a, true)
			r := a.ExecuteUICommand(a.pageCommandRequest("worktree.activate", string(cmdexec.EncodeArgs(historyMenuInput{Path: dir, Page: p.ID(), Repository: s.repo.Identity()}))))
			if !background {
				a.ExecuteUICommand(a.pageCommandRequest("page.activate", string(cmdexec.EncodeArgs(cmdexec.Address{Page: front.ID()}))))
			}
			r = waitReadLifecycle(t, a, queue, r)
			if !a.activity.State.Open() || len(presentationFacts(r, "panel.closed")) != 0 {
				t.Fatal("background work claimed the activity panel")
			}
			if s.current() != front || background && (r.Status != "completed" || s.repo.Path != dir) || !background && (r.Status != "canceled" || s.repo.Path != p.repo.Path) {
				t.Fatal("worktree stole focus", r.Status, r.Error, s.repo.Path)
			}
		})
	}
}

func TestReadEntryButtonsUseStableCommands(t *testing.T) {
	t.Run("history", func(t *testing.T) {
		a, p, wait := historyLoadFixture(t)
		tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.historyView(c, a.current(), p) }, 900, 600)
		if err := tt.Click("加载更多"); err != nil {
			t.Fatal(err)
		}
		id := a.commands.LatestID()
		r, _ := a.UICommandResult(id)
		r = wait(r)
		if r.CommandID != "history.load" || r.Status != "completed" || p.timeline.Len() != 4 {
			t.Fatal("button bypassed command", r)
		}
	})
	t.Run("submodule", func(t *testing.T) {
		a, p, wait := readingFixture(t)
		dir := filepath.Join(t.TempDir(), "child")
		cmd := exec.Command("git", "clone", "-q", p.repo.Path, dir)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
		p.fileBody = p.fileBody.WithNotice(&gitread.SubmoduleInfo{Initialized: true, HasRecorded: true, Path: "child", LocalPath: dir}, p.fileBody.Large(), p.fileBody.Size(), p.fileBody.DiffSize())
		tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.fileView(c, a.current(), p) }, 700, 400)
		if err := tt.Click("打开本地子模块"); err != nil {
			t.Fatal(err)
		}
		id := a.commands.LatestID()
		r, _ := a.UICommandResult(id)
		r = wait(r)
		if r.CommandID != "repo.open" || r.Status != "completed" || a.sessions.Len() != 2 {
			t.Fatal("submodule bypassed command", r.Status, r.CommandID, a.error)
		}
		for _, s := range a.sessions.All() {
			s.stop()
		}
	})
}
