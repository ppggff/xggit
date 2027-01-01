package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"xggit/internal/feature/workspace"
	"xggit/internal/operation"

	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/feature/detail"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func TestMessageOpenExplicitSnapshotFactsAndNoSteering(t *testing.T) {
	for _, width := range []int{40, 64} {
		a, s, p := selectionFixture(t, 2, width)
		p.timeline, p.State = p.timeline.WithRow(0), p.WithCommit(p.timeline.Commits()[0])
		p.timeline = p.timeline.Adding(p.CommitID())
		{
			nextCommits := p.timeline.Commits()
			nextCommits[1].Message = "Other row\n\nFull body which must not enter the receipt"
			p.timeline = p.timeline.WithCommits(nextCommits)
		}
		{
			nextCommits := p.timeline.Commits()
			nextCommits[1].Parents = []string{p.CommitID()}
			p.timeline = p.timeline.WithCommits(nextCommits)
		}
		target := p.timeline.ID(1)
		canceled := 0
		s.undoRun.cancel = func() { canceled++ }
		p.fileJob = cmdexec.Slot{Busy: true, Seq: 17}
		r := a.ExecuteUICommand(a.pageCommandRequest("message.open", string(cmdexec.EncodeArgs(tabExample{Target: target, Repository: s.repo.Identity(), Page: p.ID()}))))
		if r.Error != nil {
			t.Fatal(*r.Error)
		}
		if a.messagePanel.Commit().OID != target || a.messagePanel.Commit().Message != p.timeline.Commits()[1].Message || p.timeline.Row() != 0 || p.CommitID() != p.timeline.ID(0) || !p.timeline.Selected().Has(p.CommitID()) || canceled != 0 || !p.fileJob.Busy || p.fileJob.Seq != 17 || len(r.Tasks) != 0 {
			t.Fatalf("message open steered reading or used cursor, commit=%+v target=%v row=%d current=%s selection=%t cancel=%d busy=%v seq=%d tasks=%d", a.messagePanel.Commit(), target, p.timeline.Row(), p.CommitID(), p.timeline.Selected().Has(p.CommitID()), canceled, p.fileJob.Busy, p.fileJob.Seq, len(r.Tasks))
		}
		facts := presentationFacts(r, "message.opened")
		if len(facts) != 1 || facts[0].After.Revision != target || feature.PanelFact.In(facts[0].After).Selected != target {
			t.Fatal("wrong fixed target fact", r)
		}
		raw, _ := json.Marshal(r)
		if strings.Contains(string(raw), "Full body") || !releasedMessage(a.commands.Execution(r.RequestID)) {
			t.Fatal("receipt retained body/closures")
		}
		state := a.UIState().CommitMessage
		if !state.Open || state.Commit != target || state.Key == "" {
			t.Fatal(state)
		}
		// Same snapshot is idempotent. Parent arrays are detached from the page.
		if repeat := auxiliaryRun(t, a, "message.open", tabExample{Target: target}); len(presentationFacts(repeat, "message.opened")) != 0 {
			t.Fatal("same snapshot emitted a second fact")
		}
		{
			nextCommits := p.timeline.Commits()
			nextCommits[1].Parents[0] = "mutated"
			p.timeline = p.timeline.WithCommits(nextCommits)
		}
		if a.messagePanel.Commit().Parents[0] == "mutated" {
			t.Fatal("message aliases page metadata")
		}
		for _, args := range []tabExample{{Target: "missing"}, {Target: strings.Repeat("f", width)}, {Target: target, Page: "closed"}} {
			before := a.messagePanel.Summary()
			if result := a.ExecuteUICommand(a.pageCommandRequest("message.open", string(cmdexec.EncodeArgs(args)))); result.Status != "rejected" || a.messagePanel.Summary() != before {
				t.Fatal("invalid target replaced message", result)
			}
		}
		s.undoRun.cancel = nil
	}
}

func TestMessageOpenHistoryMenuAndCurrentRowSharePublication(t *testing.T) {
	a, s, p := selectionFixture(t, 2, 40)
	a.refreshTheme()
	p.timeline, p.State = p.timeline.WithRow(0), p.WithCommit(p.timeline.Commits()[0])
	tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, s, p) }, 1100, 600)
	if err := clickCommitTitle(tt, p.timeline.Commits()[1].Subject(), 0, true); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("完整提交信息"); err != nil {
		t.Fatal(err)
	}
	if a.commands.Len() == 0 {
		t.Fatal("menu command rejected", a.error)
	}
	r, _ := a.UICommandResult(a.commands.LatestID())
	if r.CommandID != "message.open" || r.Status != "completed" || a.messagePanel.Commit().OID != p.timeline.ID(1) || p.timeline.Row() != 1 {
		t.Fatal("menu bypassed target command", r)
	}
	canceled := 0
	s.undoRun.cancel = func() { canceled++ }
	auxiliaryRun(t, a, "panel.close", panelExample{Panel: "message"})
	p.timeline = p.timeline.WithRow(0)
	r = auxiliaryRun(t, a, "search.open", cmdexec.Empty{})
	if r.CommandID != "search.open" || a.messagePanel.Commit().OID != p.timeline.ID(0) || len(presentationFacts(r, "message.opened")) != 1 || canceled != 0 {
		t.Fatal("legacy current row no longer shares safe publication", r)
	}
	s.undoRun.cancel = nil
}

func TestMessageHandoffUsesTheInitiatingWindowPolicy(t *testing.T) {
	a, _, p := selectionFixture(t, 2, 40)
	p.timeline, p.State = p.timeline.WithRow(0), p.WithCommit(p.timeline.Commits()[0])
	for _, tc := range []struct {
		id             string
		library, close bool
	}{
		{"search.open", true, false}, {"search.open", false, true},
		{"message.open", true, true}, {"message.open", false, true},
	} {
		a.commandLibrary = a.commandLibrary.WithVisibility(tc.library, a.commandLibrary.Session())
		a.commandPanel.State = a.commandPanel.WithVisibility(!tc.library, a.commandPanel.Session())
		var input cmdexec.Payload = cmdexec.Empty{}
		if tc.id == "message.open" {
			input = tabExample{Target: p.timeline.ID(0)}
		}
		r := auxiliaryRun(t, a, tc.id, input)
		wantClosed := 0
		if tc.close {
			wantClosed = 1
		}
		if r.Status != "completed" || a.messagePanel.Commit().OID != p.timeline.ID(0) || len(presentationFacts(r, "message.opened")) != 1 {
			t.Fatal(tc, "message", r.Status, r.Error)
		}
		if a.commandPanel.Open() || a.commandLibrary.Open() != (tc.library && !tc.close) || len(presentationFacts(r, "panel.closed")) != wantClosed {
			t.Fatal(tc, "source", a.commandPanel.Open(), a.commandLibrary.Open(), r.Receipts)
		}
		auxiliaryRun(t, a, "panel.close", panelExample{Panel: "message"})
	}
}

func TestMessageOpenRecoveryKeepsSnapshotAndUnsubmittedCommand(t *testing.T) {
	a, _, p := selectionFixture(t, 2, 40)
	auxiliaryRun(t, a, "message.open", tabExample{Target: p.timeline.ID(1)})
	a.commandPanel.State = a.commandPanel.WithVisibility(true, a.commandPanel.Session()).WithForm("message.open", a.commandPanel.Values())
	a.commandPanel.State = a.commandPanel.WithForm(a.commandPanel.ID(), map[string]string{"target": p.timeline.ID(0)})
	a.messagePanel = a.messagePanel.At(a.messagePanel.X(), 27)
	a.resume = &workspaceRuntime{input: workspace.NewInputs(map[string]inputPosition{}, "", nil, "")}
	data, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	// No source page needs to survive for the application snapshot to be read.
	b := &App{prefs: defaults(), resume: &workspaceRuntime{panels: &saved.Panels}}
	b.restorePanels()
	if b.messagePanel.Summary() != a.messagePanel.Summary() || b.messagePanel.Y() != 27 || b.commandPanel.Value("target") != p.timeline.ID(0) || b.commands.Count() != 0 {
		t.Fatal("restore opened draft target or lost snapshot")
	}
	if len(b.operationStore().Snapshot()) != 0 {
		t.Fatal("restore recorded/replayed message.open")
	}
	b.refreshTheme()
	reader := ui.NewTester(b.commitMessageView, 900, 700)
	if err := reader.Click("复制完整 message"); err != nil || reader.Clipboard() != a.messagePanel.Commit().Message {
		t.Fatal("restored snapshot copy", err)
	}
	if err := reader.Click("关闭"); err != nil || b.messagePanel.Open() || b.messagePanel.Commit().OID != a.messagePanel.Commit().OID {
		t.Fatal("close discarded saved message", err)
	}
}

func TestUnavailableRetryButtonPreservesSavedSessionAcrossFailureAndSuccess(t *testing.T) {
	a, p, _ := readingFixture(t)
	s := a.current()
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted retry draft"))
	a.captureSessions()
	saved := a.prefs.OpenSessions[0]
	s.stop()
	a.sessions = workspacenav.Tabs[*session]{}
	a.startup = a.startup.WithSessions(nil)
	a.addUnavailable(saved, os.ErrNotExist, true)
	q := fileSelectionQueue(a)
	offline := filepath.Join(filepath.Dir(p.repo.Path), "offline-repository")
	if err := os.Rename(p.repo.Path, offline); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(func(c *ui.Context) { a.unavailableView(c, a.current()) }, 700, 400)
	if err := tt.Click("重试"); err != nil {
		t.Fatal(err)
	}
	r, _ := a.UICommandResult(a.commands.LatestID())
	r = waitReadLifecycle(t, a, q, r)
	a.captureSessions()
	if r.CommandID != "repo.open" || r.Status != "failed" || !a.current().unavailable.Present() || !reflect.DeepEqual(saved, a.prefs.OpenSessions[0]) {
		t.Fatal("failed retry erased original session", r)
	}
	if err := os.Rename(offline, p.repo.Path); err != nil {
		t.Fatal(err)
	}
	before := viewerFingerprint(t, p.repo.Path)
	tt.Frame() // The posted failure has re-enabled the native retry button.
	count := a.commands.Len()
	if err := tt.Click("重试"); err != nil {
		t.Fatal(err)
	}
	if a.commands.Len() != count+1 {
		t.Fatal("retry button did not dispatch again")
	}
	r, _ = a.UICommandResult(a.commands.LatestID())
	r = waitReadLifecycle(t, a, q, r)
	if r.Error != nil {
		t.Log("retry error", *r.Error, a.current().unavailable.Reason(), a.openJob.Err)
	}
	if r.Status != "completed" || a.sessions.Len() != 1 || a.current().unavailable.Present() || a.current().current().timeline.Draft().Text() != "unsubmitted retry draft" || a.current().current().ID() != saved.Pages[0].PageID {
		t.Fatal("successful retry lost original page/draft", r, a.current().current().timeline.Draft().Text())
	}
	for _, task := range r.Tasks {
		if task.ExecutionID != r.RequestID || task.Binding == nil {
			t.Fatal("retry task bypassed binding", task)
		}
	}
	if !reflect.DeepEqual(before, viewerFingerprint(t, p.repo.Path)) {
		t.Fatal("retry wrote repository")
	}
	a.current().stop()
}

func TestUnavailableRetrySSHButtonUsesFullLocation(t *testing.T) {
	a, repo, wait := appSSHFixture(t)
	cfg := gitread.SSHConfig{Host: "host-a"}
	location := cfg.Location(repo)
	a.addUnavailable(savedSession{Path: location}, os.ErrNotExist, true)
	tt := ui.NewTester(func(c *ui.Context) { a.unavailableView(c, a.current()) }, 700, 400)
	if err := tt.Click("重试"); err != nil {
		t.Fatal(err)
	}
	r, _ := a.UICommandResult(a.commands.LatestID())
	if r.CommandID != "repo.open" || a.openJob.Executor.SSH.Host != cfg.Host {
		t.Fatal("retry attempted local path", r)
	}
	if done := wait(r.RequestID); done.Status != "completed" || a.current().repo.Endpoint.Host != cfg.Host || a.current().unavailable.Present() {
		t.Fatal(done)
	}
	a.current().stop()
}

func TestUnavailableRetryBackgroundCloseRejectsLateSuccessAndFailure(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(map[bool]string{false: "success", true: "failure"}[fail], func(t *testing.T) {
			a, p, _ := readingFixture(t)
			a.captureSessions()
			saved := a.prefs.OpenSessions[0]
			a.current().stop()
			a.sessions = workspacenav.Tabs[*session]{}
			a.addUnavailable(saved, os.ErrNotExist, true)
			unavailable := a.current()
			if fail {
				offline := p.repo.Path + "-offline"
				if err := os.Rename(p.repo.Path, offline); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { os.Rename(offline, p.repo.Path) })
			}
			q := fileSelectionQueue(a)
			r := a.ExecuteUICommand(a.pageCommandRequest("repo.open", string(cmdexec.EncodeArgs(tabExample{Path: saved.Path}))))
			if r.Status != "accepted" {
				t.Fatal(r)
			}
			var late func()
			select {
			case late = <-q:
			case <-time.After(10 * time.Second):
				t.Fatal("retry completion missing")
			}
			otherRepo := &gitread.Repo{Path: "/other", Common: "/other/.git"}
			other := &session{repo: otherRepo, pages: workspacenav.Of(newPage(otherRepo, "other", "history"))}
			a.sessions.Append(other)
			auxiliaryRun(t, a, "repo.activate", cmdexec.Address{Repository: otherRepo.Identity()})
			auxiliaryRun(t, a, "repo.close", cmdexec.Address{Repository: unavailable.repo.Identity()})
			late()
			done, _ := a.UICommandResult(r.RequestID)
			if done.Status != "canceled" || len(done.Receipts) != 0 || a.sessions.Len() != 1 || a.current() != other || a.openJob.Busy {
				t.Fatal("closed placeholder resurrected", done)
			}
		})
	}
}

func TestUnavailableRetryMergeKeepsLaterWorktreeAndPage(t *testing.T) {
	a, p, _ := readingFixture(t)
	linked := filepath.Join(t.TempDir(), "linked")
	creationGit(t, p.repo.Path, "worktree", "add", "--detach", linked, p.repo.Head)
	linked, _ = filepath.EvalSymlinks(linked)
	rb, err := gitread.Open(t.Context(), linked)
	if err != nil {
		t.Fatal(err)
	}
	main := newPage(rb, "B main", "history")
	content := newPage(rb, "B comparison", "compare")
	content.timeline = content.timeline.WithDraft(content.timeline.Draft().WithText("later B draft"))
	b := &session{repo: rb, pages: workspacenav.Restore([]*page{main, content}, 1), workPages: map[string]*page{rb.Path: main}}
	a.captureSessions()
	saved := a.prefs.OpenSessions[0]
	a.current().stop()
	a.sessions = workspacenav.Tabs[*session]{}
	a.addUnavailable(saved, os.ErrNotExist, true)
	a.sessions.Append(b)
	q := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageCommandRequest("repo.open", string(cmdexec.EncodeArgs(tabExample{Path: saved.Path}))))
	var late func()
	select {
	case late = <-q:
	case <-time.After(10 * time.Second):
		t.Fatal("retry completion missing")
	}
	auxiliaryRun(t, a, "repo.activate", cmdexec.Address{Repository: rb.Identity()})
	// The placeholder shares only a path identity until discovery succeeds.
	if a.current() != b {
		t.Fatal("did not activate linked worktree")
	}
	late()
	r = waitReadLifecycle(t, a, q, r)
	if r.Status != "completed" || a.sessions.Len() != 1 || a.current().repo.Path != linked || a.current().current() != content || content.timeline.Draft().Text() != "later B draft" || a.current().workPages[p.repo.Path] == nil {
		t.Fatal("retry merge stole later reading", r.Status, a.current().repo.Path, a.current().current().Title())
	}
	a.current().stop()
}

func TestUnavailableRetryMergePrefersLiveMainOverSavedCache(t *testing.T) {
	a, p, _ := readingFixture(t)
	linked := filepath.Join(t.TempDir(), "linked")
	creationGit(t, p.repo.Path, "worktree", "add", "--detach", linked, p.repo.Head)
	linked, _ = filepath.EvalSymlinks(linked)
	rb, err := gitread.Open(t.Context(), linked)
	if err != nil {
		t.Fatal(err)
	}
	main := newPage(rb, "live B main", "history")
	main.timeline = main.timeline.WithDraft(main.timeline.Draft().WithText("live B draft"))
	b := &session{repo: rb, pages: workspacenav.Of(main), workPages: map[string]*page{rb.Path: main}}
	a.captureSessions()
	saved := a.prefs.OpenSessions[0]
	saved.WorkPages = []savedPage{{PageID: "old-cached-B", Path: rb.Location(), Kind: "history", Inputs: &pageInputs{Text: "old B cached draft"}}}
	a.current().stop()
	a.sessions = workspacenav.Tabs[*session]{}
	a.addUnavailable(saved, os.ErrNotExist, true)
	a.sessions.Append(b)
	q := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageCommandRequest("repo.open", string(cmdexec.EncodeArgs(tabExample{Path: saved.Path}))))
	var late func()
	select {
	case late = <-q:
	case <-time.After(10 * time.Second):
		t.Fatal("retry completion missing")
	}
	auxiliaryRun(t, a, "repo.activate", cmdexec.Address{Repository: rb.Identity()})
	late()
	r = waitReadLifecycle(t, a, q, r)
	if r.Status != "completed" || a.current().current() != main || a.current().pages.At(0) != main || a.current().workPages[linked] != main || main.timeline.Draft().Text() != "live B draft" {
		t.Fatal("saved B cache replaced later live main", r.Status, a.current().current().Title(), a.current().current().timeline.Draft().Text())
	}
	a.current().stop()
}

func TestHistorySearchOpenFreezesMessageAtPreparationAndReleasesIt(t *testing.T) {
	a, _, p := selectionFixture(t, 2, 40)
	p.timeline, p.State = p.timeline.WithRow(0), p.WithCommit(p.timeline.Commits()[0])
	v, err := a.registeredPageRequest("search.open", `{}`)
	if err != nil {
		t.Fatal(err)
	}
	if v.message == nil || v.message.after.Revision != p.timeline.ID(0) {
		t.Fatal("message target not prepared")
	}
	e, err := a.newReadLifecycleExecution(cmdexec.Result{RequestID: operation.Token(), CommandID: "search.open"}, v)
	if err != nil {
		t.Fatal(err)
	}
	if e.Kernel.Result.Target.Revision != p.timeline.ID(0) {
		t.Fatal("root target did not expose frozen message")
	}
	// A later native row change cannot replace the already prepared target.
	p.timeline = p.timeline.WithRow(1)
	a.commands.active = e
	defer func() { a.commands.active = nil; e.Kernel.Cancel("fixture_done", "done") }()
	if err := a.applyReadLifecycle(e); err != nil {
		t.Fatal(err)
	}
	if a.messagePanel.Commit().OID != p.timeline.ID(0) || p.timeline.Row() != 1 || len(presentationFacts(executionResult(e), "message.opened")) != 1 {
		t.Fatal("message execution reread mutable row")
	}
	e.Kernel.FinishBody(nil)
	if v.message != nil || v.owner != nil || v.origin != nil || executionResult(e).Status != "completed" {
		t.Fatal("terminal retained message owner or callback")
	}
}

func TestPreparedMessageFailureDoesNotDismissCommandSource(t *testing.T) {
	a, s, p := selectionFixture(t, 2, 40)
	a.commandPanel.State = a.commandPanel.WithVisibility(true, a.commandPanel.Session())
	v, err := a.resolveMessageOpen(detail.MessageRequest{Target: p.timeline.ID(0)})
	if err != nil {
		t.Fatal(err)
	}
	e, err := a.newAuxiliaryExecution(cmdexec.Result{RequestID: operation.Token(), CommandID: "message.open"}, v)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Kernel.Cancel("fixture_done", "done")
	s.pages = workspacenav.Tabs[*page]{}
	a.commands.active = e
	defer func() { a.commands.active = nil }()
	if err := a.applyAuxiliary(e); err == nil || !a.commandPanel.Open() || a.messagePanel.Open() || len(e.Kernel.Result.Receipts) != 0 {
		t.Fatal("failed primary message dismissed its source", err)
	}
}

func releasedMessage(e *cmdexec.Execution) bool {
	v, ok := cmdexec.IntentAs[*detail.Opening](e)
	return ok && reflect.DeepEqual(*v, detail.Opening{})
}
