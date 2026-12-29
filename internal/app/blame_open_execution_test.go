package app

import (
	"context"
	"encoding/json"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/blame"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/workspacenav"
)

func blameOpenFixture(t *testing.T) (*App, *page, *page, chan func()) {
	t.Helper()
	a, h, q := historyReadFixture(t)
	p := newPage(h.repo, "Blame", "blame")
	p.installPageState(p.WithRevision(h.repo.Head))
	p.installPageState(p.WithPath("README.md"))
	showBlameLines(p, []gitread.BlameLine{{Line: 1, OID: h.timeline.ID(1), Text: "first"}, {Line: 2, OID: h.timeline.ID(0), Text: "second"}})
	p.blame = p.blame.WithRow(1)
	a.current().pages.Append(p)
	a.current().pages.SelectAt(1)
	return a, h, p, q
}

func openBlame(t *testing.T, a *App, p *page, line string) cmdexec.Result {
	t.Helper()
	return a.ExecuteUICommand(a.pageCommandRequest("blame.open", string(cmdexec.EncodeArgs(searchExample{Page: p.ID(), Repository: p.repo.Identity(), Line: line}))))
}

func TestBlameExecutionLoadedSelectionEffectsAndRequiredDetail(t *testing.T) {
	for _, logging := range []bool{true, false} {
		t.Run(map[bool]string{true: "logged", false: "unlogged"}[logging], func(t *testing.T) {
			a, h, p, q := blameOpenFixture(t)
			h.timeline = h.timeline.WithMore(true)
			h.timeline = h.timeline.WithStart(20)
			{
				nextQuery := h.timeline.Query()
				nextQuery.Skip = 20
				h.timeline = h.timeline.WithQuery(nextQuery)
			}
			h.historyIndex = nil
			a.prefs.OperationsDisabled = !logging
			a.actions.SetEnabled(logging)
			before := capturePage(h)
			r := openBlame(t, a, p, "1")
			if r.Status != "accepted" || r.Target.Owner.PageID != p.ID() || r.Target.Line != 1 || r.Target.ObjectIDs[0] != p.blame.Lines()[0].OID || a.current().current() != p || p.blame.SelectedLine() != 1 {
				t.Fatal(r)
			}
			if len(r.Receipts) != 1 || r.Receipts[0].Effects[0].Kind != "blame.line.selected" {
				t.Fatal(r.Receipts)
			}
			if before := r.Receipts[0].Effects[0].Before; before.Line != 2 || len(before.ObjectIDs) != 1 || before.ObjectIDs[0] != p.blame.Lines()[1].OID {
				t.Fatal("incorrect previous attribution", before)
			}
			if logging {
				records := a.actions.Snapshot()
				if len(records) == 0 || records[len(records)-1].Command.ID != "blame.open" {
					t.Fatal(records)
				}
			} else if r.ActionID != "" {
				t.Fatal(r)
			}
			got := finishHistorySelection(t, a, q, r)
			if !reflect.DeepEqual(before, capturePage(h)) || a.current().current() == h || a.current().current().CommitID() != p.blame.Lines()[0].OID {
				t.Fatal("known location rewrote existing window")
			}
			if got.Status != "completed" || len(got.Receipts) != 4 || got.Receipts[3].Effects[0].Kind != "history.detail.ready" {
				t.Fatal(got)
			}
			if a.prefs.NavigatorRecent.Len() == 0 || a.prefs.NavigatorRecent.At(0).Target != pageIdentityFor(a.current().current()).Key {
				t.Fatal("visit not projected")
			}
			for _, task := range got.Tasks {
				if task.ExecutionID != r.RequestID || task.Binding == nil {
					t.Fatal(task)
				}
			}
			for _, x := range got.Receipts {
				if x.ExecutionID != r.RequestID {
					t.Fatal(x)
				}
			}
			if locateOf(a.commands.Execution(r.RequestID)).source != nil || selectionOf(a.commands.Execution(r.RequestID)).page != nil {
				t.Fatal("closed execution retains page")
			}
		})
	}
}

func TestBlameExecutionAsyncFrozenLineAndBackgroundCompletion(t *testing.T) {
	a, h, p, q := blameOpenFixture(t)
	h.timeline = h.timeline.WithCommits(nil)
	h.timeline = h.timeline.WithGraph(graph.Layout{})
	h.historyIndex = nil
	r := openBlame(t, a, p, "1")
	if r.Status != "accepted" || len(r.Receipts) != 1 || a.current().current() != p {
		t.Fatal(r)
	}
	state := a.UIState().Repositories[0].Pages[1].BlameNavigation
	if state.OpenRequestID != r.RequestID || state.OpeningCommit != p.blame.Lines()[0].OID {
		t.Fatal(state)
	}
	p.blame = p.blame.WithRow(1) // The accepted attribution must remain the first row.
	other := newPage(h.repo, "another", "blame")
	a.current().pages.Append(other)
	a.invokeCommand("page.activate", "test", cmdexec.Address{Page: a.current().pages.At(2).ID()})
	// Configuration changes cannot redirect continuation reads.
	binding := a.commands.Execution(r.RequestID).Kernel.Binding
	a.prefs.GitExecutable = "/missing/new-git"
	got := finishHistorySelection(t, a, q, r)
	if got.Status != "completed" || a.current().pages.At(a.current().pages.Len()-1).CommitID() != p.blame.Lines()[0].OID || a.current().current() != other || p.blame.SelectedLine() != 2 {
		t.Fatal(got, h.CommitID())
	}
	for _, task := range got.Tasks {
		if task.Binding == nil || task.Binding.ConfigurationID != binding.Info().ConfigurationID {
			t.Fatal("binding changed", task)
		}
	}
	if a.UIState().Repositories[0].Pages[1].BlameNavigation.OpenRequestID != "" {
		t.Fatal("stale pending")
	}
}

func TestBlameExecutionOutsideFilterAndFailureKeepOriginalHistory(t *testing.T) {
	a, h, p, q := blameOpenFixture(t)
	{
		nextQuery := h.timeline.Query()
		nextQuery.Text = "does-not-exist"
		h.timeline = h.timeline.WithQuery(nextQuery)
	}
	{
		nextQuery := h.timeline.Query()
		nextQuery.Kind = "message"
		h.timeline = h.timeline.WithQuery(nextQuery)
	}
	h.timeline = h.timeline.WithDraft(h.timeline.Draft().WithText(h.timeline.Query().Text))
	h.timeline = h.timeline.WithCommits(nil)
	h.timeline = h.timeline.WithGraph(graph.Layout{})
	h.historyIndex = nil
	before := capturePage(h)
	r := openBlame(t, a, p, "1")
	got := finishHistorySelection(t, a, q, r)
	dest := a.current().current()
	if got.Status != "completed" || dest == h || dest == p || dest.Kind() != "revision" || dest.CommitID() != p.blame.Lines()[0].OID || !reflect.DeepEqual(before.Query, h.timeline.Query()) || h.timeline.Len() != 0 {
		t.Fatal(got)
	}
	if got.Receipts[1].Effects[0].After.DestinationPageID != dest.ID() {
		t.Fatal("missing destination")
	}
	// A missing object fails after applying the line, without changing history.
	a.current().pages.SelectAt(1)
	lines := p.blame.Lines()
	lines[0].OID = strings.Repeat("f", 40)
	showBlameLines(p, lines)
	count := a.current().pages.Len()
	r = openBlame(t, a, p, "1")
	got = finishHistorySelection(t, a, q, r)
	if got.Status != "failed" || len(got.Receipts) != 1 || a.current().current() != p || a.current().pages.Len() != count || !reflect.DeepEqual(before.Query, h.timeline.Query()) {
		t.Fatal(got)
	}
}

func TestBlameExecutionRejectsStaleOIDWithoutMutation(t *testing.T) {
	a, h, p, _ := blameOpenFixture(t)
	def, _ := findCommand("blame.open")
	if reason := a.commandDisabled(def); reason != "" {
		t.Fatal(reason)
	}
	old := p.blame.Row()
	count := a.commands.Count()
	token := a.UIState().Token
	r := a.ExecuteUICommand(a.pageCommandRequest("blame.open", string(cmdexec.EncodeArgs(searchExample{Page: p.ID(), Line: "1", Target: p.blame.Lines()[1].OID}))))
	if r.Status != "rejected" || p.blame.Row() != old || a.UIState().Token != token || h.detailJob.Busy || a.commands.Count() != count {
		t.Fatal(r)
	}
}

func TestBlameOriginHoldsOnlyForTheSameLineOfTheSameResult(t *testing.T) {
	a, _, p, _ := blameOpenFixture(t)
	r := openBlame(t, a, p, "1")
	intent := locateOf(a.commands.Execution(r.RequestID))
	if intent == nil || !a.liveLocationOrigin(intent).Matches(intent.originGuard) {
		t.Fatal("the shown line was refused")
	}
	lines, path, revision, seq := p.blame.Lines(), p.CurrentPath(), p.SourceRevision(), p.primaryJob.Seq
	show := func(lines []gitread.BlameLine) {
		p.showBlame(blame.Target{Revision: revision, Path: path, Row: p.blame.Row()}, blame.ContentOf(path, lines))
	}
	for name, change := range map[string]func(){
		"revision": func() { p.installPageState(p.WithRevision("other")) },
		"path":     func() { p.installPageState(p.WithPath("other")) },
		"commit": func() {
			other := slices.Clone(lines)
			other[0].OID = "other"
			show(other)
		},
		"line": func() {
			other := slices.Clone(lines)
			other[0].Line++
			show(other)
		},
		"row":  func() { show(nil) },
		"read": func() { p.primaryJob.Seq++ },
	} {
		change()
		if a.liveLocationOrigin(intent).Matches(intent.originGuard) {
			t.Error("accepted another", name)
		}
		p.State, p.primaryJob.Seq = p.WithRevision(revision).WithPath(path), seq
		show(lines)
		if !a.liveLocationOrigin(intent).Matches(intent.originGuard) {
			t.Fatal("the fixture was not put back after", name)
		}
	}
}

func TestOpeningFromBlameBelongsToItsPageWhileRunning(t *testing.T) {
	a, h, p, _ := blameOpenFixture(t)
	r := openBlame(t, a, p, "1")
	e := a.commands.Execution(r.RequestID)
	if e == nil || !opensFromBlame(e, p) {
		t.Fatal("the running command is not found", r)
	}
	if opensFromBlame(e, h) || opensFromBlame(e, newPage(p.repo, "Blame", "blame")) {
		t.Error("belongs to another page")
	}
	intent := locateOf(e)
	from := intent.from
	intent.from = nil
	if opensFromBlame(e, p) {
		t.Error("a location that no feature asked for counts as opened from Blame")
	}
	intent.from = from
	a.cancelLocationExecution(e, "superseded", "test")
	intent.source = p
	if opensFromBlame(e, p) {
		t.Error("still opening after it was cancelled")
	}
}

func TestBlameExecutionCancelAndCloseSourceRejectLatePublication(t *testing.T) {
	for _, stage := range []string{"locate", "detail"} {
		t.Run(stage, func(t *testing.T) {
			a, h, p, q := blameOpenFixture(t)
			if stage == "locate" {
				h.timeline = h.timeline.WithCommits(nil)
				h.timeline = h.timeline.WithGraph(graph.Layout{})
				h.historyIndex = nil
			}
			r := openBlame(t, a, p, "1")
			if r.Status != "accepted" {
				t.Fatal(r)
			}
			var destination *page
			if stage == "detail" {
				fileSelectionApply(t, q)
				destination = a.current().current()
			}
			a.current().pages.SelectAt(1)
			closePageForTest(t, a, a.current())
			frozen, _ := a.UICommandResult(r.RequestID)
			if frozen.Status != "canceled" || frozen.Error.Code != "page_closed" {
				t.Fatal(frozen)
			}
			if stage == "detail" && (destination.detail.Next().Selected || destination.CurrentPath() != "" || destination.detail.shown != nil || destination.CommitID() == "") {
				t.Fatal("canceled source left stale pending content")
			}
			select {
			case fn := <-q:
				fn()
			case <-time.After(5 * time.Second):
				t.Fatal("no canceled callback")
			}
			after, _ := a.UICommandResult(r.RequestID)
			after.AfterToken = frozen.AfterToken
			if !reflect.DeepEqual(frozen, after) {
				t.Fatal("late result changed terminal")
			}
		})
	}
	a, h, p, q := blameOpenFixture(t)
	h.timeline = h.timeline.WithCommits(nil)
	h.timeline = h.timeline.WithGraph(graph.Layout{})
	h.historyIndex = nil
	r := openBlame(t, a, p, "1")
	cancel := a.ExecuteUICommand(a.pageCommandRequest("page.cancel", `{}`))
	got := finishHistorySelection(t, a, q, r)
	if cancel.Status != "completed" || got.Status != "canceled" || len(got.Receipts) != 1 || p.blame.SelectedLine() != 1 || a.current().current() != p {
		t.Fatal(cancel, got)
	}
}

func TestBlameExecutionDetailFailureKeepsAppliedSelectionAndRestoreSnapshot(t *testing.T) {
	a, h, p, q := blameOpenFixture(t)
	h.repo.EmptyTree = strings.Repeat("f", 40) // Root comparison intentionally lacks its base object.
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsent source draft"))
	h.timeline = h.timeline.WithDraft(h.timeline.Draft().WithText("unsent history draft"))
	r := openBlame(t, a, p, "1")
	count := a.commands.Count()
	fileSelectionApply(t, q)
	destination := a.current().current()
	sourceSaved, historySaved := capturePage(p), capturePage(destination)
	if historySaved.Commit != p.blame.Lines()[0].OID || historySaved.CurrentPath != "" || historySaved.Reading.Diff != nil || sourceSaved.BlameRow != 0 {
		t.Fatal("unsafe pending snapshot")
	}
	data, _ := json.Marshal(sourceSaved)
	var saved savedPage
	json.Unmarshal(data, &saved)
	restored := newPage(p.repo, "restored", "blame")
	restored.awaitRestore(&saved)
	showWaitingBlame(restored, slices.Clone(p.blame.Lines()))
	if restored.blame.SelectedLine() != 1 || restored.timeline.Draft().Text() != "unsent source draft" {
		t.Fatal("source restoration lost row/draft")
	}
	got := finishHistorySelection(t, a, q, r)
	if got.Status != "failed" || len(got.Receipts) != 4 || got.Receipts[3].Effects[0].Kind != "history.detail.failed" || destination.CommitID() != p.blame.Lines()[0].OID || a.prefs.NavigatorRecent.Len() == 0 {
		t.Fatal(got)
	}
	if a.commands.Count() != count {
		t.Fatal("restore replayed a command")
	}
}

func TestBlameExecutionExplicitOwnerAndOtherWorktreeAdmission(t *testing.T) {
	a, h, p, q := blameOpenFixture(t)
	unavailable := &session{repo: h.repo, unavailable: savedPlaceholder(savedSession{}), pages: workspacenav.Of(newPage(h.repo, "unavailable", "history"))}
	a.sessions.Append(unavailable)
	a.sessions.SelectAt(1)
	r := openBlame(t, a, p, "1")
	got := finishHistorySelection(t, a, q, r)
	if got.Status != "completed" || a.current() != unavailable || a.sessions.At(0).pages.At(a.sessions.At(0).pages.Len()-1).CommitID() != p.blame.Lines()[0].OID {
		t.Fatal("foreground blocked explicit owner", got)
	}
	a.sessions.SelectAt(0)
	a.current().pages.SelectAt(1)
	linked := filepath.Join(t.TempDir(), "linked")
	creationGit(t, p.repo.Path, "worktree", "add", "--detach", linked, p.SourceRevision())
	other, err := gitread.Open(context.Background(), linked)
	if err != nil {
		t.Fatal(err)
	}
	p.repo = other
	next := openBlame(t, a, p, "2")
	next = finishHistorySelection(t, a, q, next)
	if next.Status != "completed" || a.current().current().repo.Path != other.Path {
		t.Fatalf("explicit worktree failed: %s %+v", next.Status, next.Error)
	}

}

func TestBlameExecutionNewHistorySelectionDoesNotCancelOtherPage(t *testing.T) {
	a, h, p, q := blameOpenFixture(t)
	loaded := slices.Clone(h.timeline.Commits())
	h.timeline = h.timeline.WithCommits(nil)
	h.timeline = h.timeline.WithGraph(graph.Layout{})
	h.historyIndex = nil
	r := openBlame(t, a, p, "1")
	if r.Status != "accepted" {
		t.Fatal(r)
	}
	// A newly published history projection/selection must not be overwritten.
	h.timeline = h.timeline.WithCommits(loaded)
	h.timeline = h.timeline.WithGraph(graph.Build(loaded, nil))
	selected := selectHistory(t, a, h, historyChoiceInput{Mode: "replace", Commits: []string{loaded[0].OID}})
	finishHistorySelection(t, a, q, selected)
	old := finishHistorySelection(t, a, q, r)
	if old.Status != "completed" || h.CommitID() != loaded[0].OID {
		t.Fatal("unrelated history selection affected blame navigation", old.Status)
	}

}

func TestBlameExecutionPreservesDifferentPageProducer(t *testing.T) {
	a, h, p, q := blameOpenFixture(t)
	old := selectHistory(t, a, h, historyChoiceInput{Mode: "replace", Commits: []string{p.blame.Lines()[0].OID}})
	if old.Status != "accepted" {
		t.Fatal(old)
	}
	r := openBlame(t, a, p, "1")
	got := finishHistorySelection(t, a, q, r)
	previous := finishHistorySelection(t, a, q, old)
	if got.Status != "completed" || previous.Status != "completed" || h.CommitID() != p.blame.Lines()[0].OID {
		t.Fatal("independent page producers", got.Status, previous.Status, h.CommitID(), p.blame.Lines()[0].OID)
	}
}
