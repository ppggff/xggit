package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"xggit/internal/cmdexec"

	"github.com/egoist/mygo/ui"
)

// Pause real Git completions before publication so each observable state can
// be rendered independently of Git and UI scheduling speed.
func readingFrameQueue(t *testing.T, a *App) func() {
	t.Helper()
	queue := make(chan func(), 40)
	a.uiPost = func(fn func()) { queue <- fn }
	return func() {
		t.Helper()
		select {
		case fn := <-queue:
			fn()
		case <-time.After(8 * time.Second):
			t.Fatal("missing Git publication")
		}
	}
}

func TestHistoryReloadKeepsDisplayedFileThroughPublication(t *testing.T) {
	for _, tc := range []struct {
		id      string
		args    historyExample
		replace bool
	}{
		{id: "history.search", args: historyExample{Kind: "message", Query: cmdexec.Text("Second")}},
		{id: "history.order", args: historyExample{Sort: "topo"}},
		{id: "history.filter.add", args: historyExample{Path: "other.txt"}},
		{id: "history.filters.clear"},
		{id: "page.refresh"},
		{id: "history.search", args: historyExample{Kind: "message", Query: cmdexec.Text("First")}, replace: true},
	} {
		name := tc.id
		if tc.replace {
			name += "/replace-commit"
		}
		t.Run(name, func(t *testing.T) {
			a, p, wait := readingFixture(t)
			readRun(t, a, wait, "history.search", historyMenuInput{Query: cmdexec.Text("")})
			const draft = "unsubmitted history search with no matching commit"
			checkDraft := tc.id == "history.order" || tc.id == "page.refresh"
			if checkDraft {
				readRun(t, a, wait, "search.input", historyMenuInput{Query: cmdexec.Text(draft)})
			}
			if tc.id == "history.filters.clear" {
				readRun(t, a, wait, "history.filter.add", historyMenuInput{Path: "other.txt"})
			}
			readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
			view := ui.NewTester(a.view, 1200, 740)
			settleKeyboard(view)
			before, visible := view.Find("New text")
			if !visible {
				t.Fatal("fixture has no Diff")
			}
			commit, document := p.CommitID(), p.bodyDocumentVersion
			step := readingFrameQueue(t, a)
			tc.args.Page = p.ID()
			result := a.ExecuteUICommand(a.pageExportRequest(tc.id, tc.args))
			if result.Status != "accepted" {
				t.Fatal(result.Status, result.Error)
			}
			for result.Status == "accepted" {
				view.Frame()
				var state UIPageState
				populateHistoryReadingState(&state, p)
				bounds, found := view.Find("New text")
				if !found || bounds != before || state.DisplayedTarget == nil ||
					state.DisplayedTarget.Commit != commit || state.DisplayedTarget.File != "other.txt" {
					t.Fatal("lost the installed detail before publication", bounds, state.DisplayedTarget)
				}
				step()
				result = mustUICommandResult(t, a, result.RequestID)
			}
			view.Frame()
			if result.Status != "completed" {
				t.Fatal(result.Status, result.Error)
			}
			if checkDraft && (p.timeline.Query().Text != "" || p.timeline.Draft().Text() != draft) {
				t.Fatal("reload changed the applied search or discarded the draft", p.timeline.Query().Text, p.timeline.Draft().Text())
			}
			switch {
			case tc.replace:
				if p.CommitID() == commit || renderedDetailPage(p) != p {
					t.Fatal("replacement detail did not settle")
				}
			case tc.id == "page.refresh":
				if p.CommitID() != commit || p.CurrentPath() != "other.txt" {
					t.Fatal("refresh lost current file", p.CurrentPath())
				}
			default:
				if p.CommitID() != commit || p.CurrentPath() != "other.txt" || p.bodyDocumentVersion != document {
					t.Fatal("unchanged selection started a replacement detail read", p.CurrentPath())
				}
			}
		})
	}
}

func TestSearchContextKeepsDisplayedTitleAndTextWhileReading(t *testing.T) {
	a, p, wait := readingFixture(t)
	for name, body := range map[string]string{
		"alpha.txt": "alpha context only\nneedle\n",
		"beta.txt":  "beta context only\nneedle\n",
	} {
		if err := os.WriteFile(filepath.Join(p.repo.Path, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		creationGit(t, p.repo.Path, "add", name)
	}
	readRun(t, a, wait, "workspace.open", cmdexec.Empty{})
	readRun(t, a, wait, "code.search", historyExample{Query: cmdexec.Text("needle")})
	p = a.current().current()
	readRun(t, a, wait, "search.select", searchExample{Path: "alpha.txt", Line: "2"})
	view := ui.NewTester(a.view, 1200, 740)
	settleKeyboard(view)
	before, ok := view.Find("alpha.txt:2")
	if !ok || !view.HasText("alpha context only") {
		t.Fatal("fixture has no initial context")
	}
	step := readingFrameQueue(t, a)
	result := a.ExecuteUICommand(a.pageExportRequest("search.select", searchExample{Page: p.ID(), Path: "beta.txt", Line: "2"}))
	if result.Status != "accepted" {
		t.Fatal(result.Status, result.Error)
	}
	view.Frame()
	current, found := view.Find("alpha.txt:2")
	state := resultNavigationState(p)
	if !found || current != before || !view.HasText("alpha context only") || view.HasText("beta.txt:2") ||
		state.Path != "beta.txt" || state.DisplayedContextPath != "alpha.txt" || p.search.Ready() {
		t.Fatal("context displayed the requested title before its text", state)
	}
	for result.Status == "accepted" {
		step()
		result = mustUICommandResult(t, a, result.RequestID)
	}
	view.Frame()
	if result.Status != "completed" || !view.HasText("beta.txt:2") || !view.HasText("beta context only") ||
		view.HasText("alpha.txt:2") || !p.search.Ready() || resultNavigationState(p).DisplayedContextPath != "beta.txt" {
		t.Fatal("context title and text did not publish together", result.Status)
	}
	replay := a.ExecuteUICommand(a.pageExportRequest("history.search", historyMenuInput{Page: p.ID(), Kind: "code", Query: cmdexec.Text("needle")}))
	if replay.Status != "accepted" {
		t.Fatal("same-query reread was not scheduled", replay.Status, replay.Error)
	}
	for replay.Status == "accepted" {
		view.Frame()
		if !view.HasText("beta.txt:2") || !view.HasText("beta context only") {
			t.Fatal("same-query reread lost the displayed search context")
		}
		step()
		replay = mustUICommandResult(t, a, replay.RequestID)
	}
	if replay.Status != "completed" || resultNavigationState(p).Path != "beta.txt" || !p.search.Ready() {
		t.Fatal("same-query reread lost the selected result", replay.Status)
	}
	changed := a.ExecuteUICommand(a.pageExportRequest("history.search", historyMenuInput{Page: p.ID(), Kind: "code", Query: cmdexec.Text("alpha context only")}))
	if changed.Status != "accepted" {
		t.Fatal("replacement query was not scheduled", changed.Status, changed.Error)
	}
	for changed.Status == "accepted" {
		view.Frame()
		if !view.HasText("beta.txt:2") || !view.HasText("beta context only") {
			t.Fatal("replacement query lost the displayed context before the new context arrived")
		}
		step()
		changed = mustUICommandResult(t, a, changed.RequestID)
	}
	view.Frame()
	if changed.Status != "completed" || !view.HasText("alpha.txt:1") || resultNavigationState(p).DisplayedContextPath != "alpha.txt" {
		t.Fatal("replacement query did not install the new context", changed.Status)
	}
}

func TestHistoryReloadDoesNotCancelFileReadForRetainedCommit(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "history.search", historyMenuInput{Query: cmdexec.Text("")})
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "README.md"})
	queue := make(chan func(), 40)
	a.uiPost = func(fn func()) { queue <- fn }
	take := func() func() {
		t.Helper()
		select {
		case fn := <-queue:
			return fn
		case <-time.After(8 * time.Second):
			t.Fatal("missing Git publication")
			return nil
		}
	}
	file := a.ExecuteUICommand(a.pageExportRequest("file.select", fileSelectionInput{Page: p.ID(), Path: "other.txt"}))
	if file.Status != "accepted" {
		t.Fatal(file.Status, file.Error)
	}
	publishFile := take()
	history := a.ExecuteUICommand(a.pageExportRequest("history.order", historyMenuInput{Page: p.ID(), Sort: "topo"}))
	if history.Status != "accepted" || !p.fileJob.Busy {
		t.Fatal("starting a history reload canceled the valid reading", history.Status, history.Error)
	}
	for history.Status == "accepted" {
		take()()
		history = mustUICommandResult(t, a, history.RequestID)
	}
	if history.Status != "completed" || !p.fileJob.Busy || p.CurrentPath() != "README.md" {
		t.Fatal("publishing the same commit replaced its pending file selection", history.Status, p.CurrentPath())
	}
	publishFile()
	if done := mustUICommandResult(t, a, file.RequestID); done.Status != "completed" || p.CurrentPath() != "other.txt" {
		t.Fatal("the original file read could not publish", done.Status, done.Error, p.CurrentPath())
	}
}

func TestFileStatisticsHintDoesNotMoveFileRows(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
	view := ui.NewTester(func(c *ui.Context) { a.detailView(c, a.current(), p) }, 1000, 500)
	settleKeyboard(view)
	before, found := view.Find("other.txt")
	if !found {
		t.Fatal("fixture has no selected file")
	}
	for _, busy := range []bool{true, false} {
		p.statsJob.Busy = busy
		settleKeyboard(view)
		after, present := view.Find("other.txt")
		_, hint := view.Find("正在计算改动行数…")
		if !present || after != before || hint != busy {
			t.Fatal("statistics changed the file viewport", busy, before, after, hint)
		}
	}
}

func TestTitleBarKeepsOpenButtonFocusWhenDetailsToggle(t *testing.T) {
	a, p, wait := readingFixture(t)
	view := ui.NewTester(func(c *ui.Context) { a.titleBarView(c, 1200) }, 1200, 40)
	for i := 0; i < 30 && !view.Focused("打开"); i++ {
		view.Key(0, ui.KeyTab)
	}
	if !view.Focused("打开") {
		t.Fatal("fixture could not focus the Open button")
	}
	readRun(t, a, wait, "layout.panel", panelExample{Page: p.ID(), Panel: "details", Visible: cmdexec.Bool(false)})
	view.Frame()
	if !view.Focused("打开") {
		t.Fatal("an unrelated details change dropped the Open button focus")
	}
}
