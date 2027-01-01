package app

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
	"xggit/internal/feature"

	"xggit/internal/cmdexec"
	"xggit/internal/workspacenav"
)

func TestWorkspaceStableActivationCloseAndBackgroundTargets(t *testing.T) {
	a, p, wait := readingFixture(t)
	s := a.current()
	q := newPage(p.repo, "Tag pending", "tag")
	q.installPageState(q.WithRevision(p.repo.Head))
	q.nameTag(p.repo.Head)
	s.pages.Append(q)
	r2 := *p.repo
	r2.Path = t.TempDir()
	r2.Common = r2.Path + "/.git"
	p2 := newPage(&r2, "second", "history")
	other := &session{repo: &r2, pages: workspacenav.Of(p2), workPages: map[string]*page{r2.Path: p2}}
	a.sessions.Append(other)
	r := a.ExecuteUICommand(a.pageCommandRequest("page.activate", string(cmdexec.EncodeArgs(cmdexec.Address{Page: q.ID()}))))
	if r.Status != "completed" || s.current() != q || feature.WorkspaceFact.In(*r.Target).ActivePage != q.ID() || feature.WorkspaceFact.In(r.Receipts[0].Effects[0].After).ActivePage != q.ID() {
		t.Fatal(r)
	}
	r = readRun(t, a, wait, "repo.activate", cmdexec.Address{Repository: r2.Identity()})
	if a.current() != other || r.Receipts[0].Effects[0].Kind != "repository.activated" {
		t.Fatal(r)
	}
	// Close a nonforeground page, keeping the active repository/page and its
	// independent reads unchanged. The close snapshot stays undoable.
	other.locateJob = cmdexec.Slot{Busy: true}
	other.workJob = cmdexec.Slot{Busy: true}
	unrelatedUndoCanceled := false
	other.undoRun.progress = other.undoRun.progress.Begin()
	other.undoRun.cancel = func() { unrelatedUndoCanceled = true }
	r = readRun(t, a, wait, "page.close", cmdexec.Address{Page: q.ID()})

	if a.current() != other || other.current() != p2 || !other.locateJob.Busy || !other.workJob.Busy || unrelatedUndoCanceled || s.pages.Len() != 1 || s.undo.Len(false) != 1 || s.undo.At(false, 0).Closed.SourceRev != q.SourceRevision() || feature.WorkspaceFact.In(*r.Target).PageOpen {
		t.Fatal(r)
	}
	got := feature.WorkspaceFact.In(r.Receipts[0].Effects[0].After)
	got.ActivePage = "external"
	copy, _ := a.UICommandResult(r.RequestID)
	if feature.WorkspaceFact.In(copy.Receipts[0].Effects[0].After).ActivePage != p2.ID() {
		t.Fatal("workspace receipt aliases result")
	}
	// Closing a background repository must not cancel an unrelated app open.
	a.openJob = cmdexec.Slot{Busy: true}
	r = readRun(t, a, wait, "repo.close", cmdexec.Address{Repository: s.repo.Identity()})

	if a.sessions.Len() != 1 || a.current() != other || !a.openJob.Busy || unrelatedUndoCanceled || feature.WorkspaceFact.In(*r.Target).RepositoryOpen || feature.WorkspaceFact.In(r.Receipts[0].Effects[0].After).ActivePage != p2.ID() {
		t.Fatal(r)
	}
	a.openJob.Stop()
	other.stop()
	readRun(t, a, wait, "repo.close", cmdexec.Address{Repository: other.repo.Identity()})
}

func TestWorkspaceMainPageAndStaleTargetsArePurelyRejected(t *testing.T) {
	a, p, _ := readingFixture(t)
	before := a.UIState().Token
	for _, req := range []UICommandRequest{commandRequest("page.close", string(cmdexec.EncodeArgs(cmdexec.Address{Page: p.ID()}))), commandRequest("page.activate", `{"page":"closed"}`), commandRequest("repo.close", `{"repository":"closed"}`), commandRequest("repo.activate", `{"repository":"closed"}`)} {
		r := a.ExecuteUICommand(req)
		if r.Status != "rejected" || a.UIState().Token != before {
			t.Fatal(r)
		}
	}
	// Cached worktree history isn't an open tab and cannot be activated through
	// page.activate instead of the explicit worktree operation.
	hidden := newPage(p.repo, "cached", "history")
	a.current().workPages = map[string]*page{"cached": hidden}
	r := a.ExecuteUICommand(a.pageCommandRequest("page.activate", string(cmdexec.EncodeArgs(cmdexec.Address{Page: hidden.ID()}))))
	if r.Status != "rejected" || a.current().current() != p {
		t.Fatal(r)
	}
}

func TestWorkspaceActivationRestoresReadonlyWithoutCommandReplay(t *testing.T) {
	a, p, _ := readingFixture(t)
	s := a.current()
	saved := capturePage(p)
	q := newPage(p.repo, "restored", "history")
	saved.PageID = q.ID()
	q.awaitRestore(&saved)
	s.pages.Append(q)
	queue := fileSelectionQueue(a)
	count := a.commands.Len()
	r := a.ExecuteUICommand(a.pageCommandRequest("page.activate", string(cmdexec.EncodeArgs(cmdexec.Address{Page: q.ID()}))))
	if r.Status != "completed" || len(r.Tasks) != 0 || s.current() != q || !q.primaryJob.Busy {
		t.Fatal("activation replayed or waited on recovery", r)
	}
	for q.primaryJob.Busy || q.detailJob.Busy || q.fileJob.Busy {
		fileSelectionApply(t, queue)
	}
	if a.commands.Len() != count+1 || q.CurrentPath() != saved.CurrentPath || q.CommitID() != saved.Commit || q.primaryJob.Command != nil {
		t.Fatal("restore replayed or lost successful reading")
	}
}

func TestWorkspacePageCloseUndoAndRecoveryKeepDrafts(t *testing.T) {
	a, p, wait := readingFixture(t)
	ensureUndoStorage(t, a)
	s := a.current()
	readRun(t, a, wait, "file.blame", tabExample{Path: p.CurrentPath(), Revision: p.repo.Head})
	q := s.current()
	q.timeline = q.timeline.WithDraft(q.timeline.Draft().WithText("unsubmitted page draft"))
	readRun(t, a, wait, "page.close", cmdexec.Empty{})

	if s.pages.Len() != 1 || s.undo.Len(false) == 0 {
		t.Fatal("close not undoable")
	}
	readRun(t, a, wait, "history.undo", cmdexec.Empty{})
	// Undo creates a descriptor and read-only recovery may start on the next
	// frame. Round-trip that descriptor without replaying its close command.
	restored := s.current()
	snapshot := pageSnapshot(restored)
	data, _ := json.Marshal(snapshot)
	var decoded savedPage
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if restored.ID() != q.ID() || decoded.Inputs.Text != "unsubmitted page draft" || s.undo.Len(true) != 1 {
		t.Fatal("close/undo lost page identity or draft")
	}
	openTestPanel(t, a, "commands.open", formExample{Target: "page.close"})
	a.commandPanel.State = a.commandPanel.WithField("page", q.ID())
	draft := a.snapshotCommandPanel()
	b := &App{prefs: defaults()}
	b.restoreCommandPanel(draft)
	if b.commandPanel.ID() != "page.close" || b.commandPanel.Value("page") != q.ID() || b.commands.Count() != 0 {
		t.Fatal("close draft replayed")
	}
	if !reflect.DeepEqual(decoded.Query, snapshot.Query) {
		t.Fatal("snapshot target changed")
	}
}

func TestWorkspaceUnavailableRepositoryCanClose(t *testing.T) {
	a, p, _ := readingFixture(t)
	s := a.current()
	saved := savedSession{Path: p.repo.Path}
	s.unavailable = savedPlaceholder(saved)
	r := a.ExecuteUICommand(a.pageCommandRequest("repo.close", `{}`))
	if r.Status != "completed" || a.sessions.Len() != 0 || feature.WorkspaceFact.In(r.Receipts[0].Effects[0].After).RepositoryOpen {
		t.Fatal(r)
	}
}

func TestWorkspaceAutomaticOpenPreservesRecentOrder(t *testing.T) {
	a, p, _ := readingFixture(t)
	location := p.repo.Location()
	a.captureSessions()
	saved := a.prefs.OpenSessions[0]
	a.current().stop()
	a.sessions = workspacenav.Tabs[*session]{}
	a.startup = a.startup.WithSessions([]savedSession{saved})
	a.startup = a.startup.WithPending(location)
	want := []string{"/other-recent-repository", location}
	a.prefs.RecentRepos = append([]string(nil), want...)
	queue := fileSelectionQueue(a)
	count := a.commands.Len()
	a.readRepositorySnapshot(location)
	for a.openJob.Busy || a.current() != nil && a.current().moduleJob.Busy {
		fileSelectionApply(t, queue)
	}
	if !reflect.DeepEqual(a.prefs.RecentRepos, want) || a.current().current().ID() != p.ID() || a.commands.Len() != count {
		t.Fatal("automatic open recorded a new visit or replayed an action", a.prefs.RecentRepos)
	}
	// An explicit reopen is a new visit, even when reading snapshots exist.
	a.current().stop()
	a.sessions = workspacenav.Tabs[*session]{}
	r := a.ExecuteUICommand(a.pageCommandRequest("repo.open", string(cmdexec.EncodeArgs(tabExample{Path: location}))))
	for a.openJob.Busy || a.current() != nil && a.current().moduleJob.Busy {
		fileSelectionApply(t, queue)
	}
	if r, _ = a.UICommandResult(r.RequestID); r.Status != "completed" || len(a.prefs.RecentRepos) != 2 || a.prefs.RecentRepos[0] != location {
		t.Fatal("explicit reopen lost recent visit", a.prefs.RecentRepos)
	}
	a.current().stop()
}

func TestWorkspacePageCloseClearsMiddleAndLastAliases(t *testing.T) {
	a, p, wait := readingFixture(t)
	s := a.current()
	middle := newPage(p.repo, "middle", "todo")
	last := newPage(p.repo, "last", "todo")
	s.pages.Append(middle, last)
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: middle.ID()})
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: last.ID()})
	for _, closing := range []*page{middle, last} {
		readRun(t, a, wait, "page.close", cmdexec.Address{Page: closing.ID()})

		for _, visit := range s.navigation.All() {
			if visit.Page == closing {
				t.Fatal("navigation retained closed page")
			}
		}
		if closing == middle && s.current() != last {
			t.Fatal("closing middle page changed active page")
		}
	}
	if s.current() != p {
		t.Fatal("closing last page did not select remaining page")
	}
}

func TestWorkspaceColdActivationFailureCanRefreshOriginalTarget(t *testing.T) {
	a, p, _ := readingFixture(t)
	s := a.current()
	q := newPage(p.repo, "cold page", "history")
	saved := capturePage(p)
	saved.PageID = q.ID()
	saved.Inputs.Text = "unsubmitted cold-page query"
	q.awaitRestore(&saved)
	s.pages.Append(q)
	queue := fileSelectionQueue(a)
	count := a.commands.Len()
	args := string(cmdexec.EncodeArgs(cmdexec.Address{Repository: a.repositoryCommandKey(s), Page: q.ID()}))
	git := a.prefs.GitExecutable
	a.prefs.GitExecutable = "/missing/xggit-navigation-test-git"
	activation := a.ExecuteUICommand(commandRequest("page.activate", string(cmdexec.EncodeArgs(cmdexec.Address{Page: q.ID()}))))
	if activation.Status != "completed" || len(activation.Tasks) != 0 || len(activation.Receipts) != 1 || s.current() != q || !q.primaryJob.Busy {
		t.Fatal("expected a completed navigation and an independent cold read", activation)
	}
	for q.primaryJob.Busy || q.detailJob.Busy || q.fileJob.Busy {
		fileSelectionApply(t, queue)
	}
	if q.primaryJob.Err == "" || !q.restoring() || s.current() != q || q.timeline.Draft().Text() != saved.Inputs.Text {
		t.Fatalf("lost retry state on cold failure: error=%q restore=%v", q.primaryJob.Err, q.restoring())
	}
	a.prefs.GitExecutable = git
	refresh := waitReadLifecycle(t, a, queue, a.ExecuteUICommand(commandRequest("page.refresh", args)))
	if refresh.Status != "completed" || q.CommitID() != saved.Commit || q.CurrentPath() != saved.CurrentPath || q.timeline.Draft().Text() != saved.Inputs.Text || q.ID() != saved.PageID || s.current() != q || a.commands.Len() != count+2 {
		t.Fatal("refresh failed to recover the original page and draft", refresh, q.primaryJob.Err)
	}
}

func TestWorkspaceRepositoryActivationRejectsChangedRememberedPage(t *testing.T) {
	a, original, _ := readingFixture(t)
	repo := *original.repo
	repo.Path = t.TempDir()
	repo.Common = repo.Path + "/.git"
	first, second := newPage(&repo, "历史", "history"), newPage(&repo, "Todo", "todo")
	other := &session{repo: &repo, commandEpoch: historyCommandIdentity.Add(1), pages: workspacenav.Of(first, second)}
	a.sessions.Append(other)
	req := commandRequest("repo.activate", string(cmdexec.EncodeArgs(cmdexec.Address{Repository: repo.Identity()})))
	d, _ := findCommand(req.ID)
	args, err := parseCommandArguments(d, req.Arguments)
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := d.formalRoute.prepare(a, req, args)
	if err != nil {
		t.Fatal(err)
	}
	e, err := prepared.start(cmdexec.Result{RequestID: "stale-repo-activation", CommandID: req.ID})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Kernel.CancelCtx()
	other.pages.Select(second)
	if a.applyWorkspace(e) == nil || a.current().current() != original || other.current() != second || len(e.Kernel.Result.Receipts) != 0 {
		t.Fatal("a superseded repository activation changed selection or published a receipt")
	}
}

// A tab command with no explicit page uses the foreground for its form.
// Repository and range checks still run in the command itself. A named
// page, including its range, must be previewed before submission.
func TestWorkspaceFormRetainsPageSelectionAndLateRepositoryChecks(t *testing.T) {
	a, p, _ := readingFixture(t)
	s := a.current()
	q := newPage(p.repo, "Second", "tag")
	s.pages.Append(q)
	check := func(id string, values map[string]string, want string) {
		t.Helper()
		a.commandPanel.State = a.commandPanel.WithForm(a.commandPanel.ID(), values)
		d, ok := findCommand(id)
		if !ok {
			t.Fatal(id)
		}
		if got := a.commandFormDisabled(d.UICommandSpec); got != a.tr(want) {
			t.Errorf("%s %v: got %q want %q", id, values, got, want)
		}
	}
	s.pages.Select(p)
	check("page.close", map[string]string{"mode": "right"}, "主历史页面不能关闭")
	check("page.close", map[string]string{"repository": s.repo.Identity()}, "主历史页面不能关闭")
	check("page.close", map[string]string{"page": p.ID(), "mode": "right"}, "")
	check("page.close", map[string]string{"page": q.ID(), "mode": "right"}, "没有可关闭的页面")
	check("repo.close", map[string]string{"repository": "gone"}, "")
	check("page.activate", map[string]string{"repository": "gone"}, "")
	s.pages.Select(q)
	check("page.close", map[string]string{"mode": "others"}, "")
	check("page.close", map[string]string{"repository": "gone"}, "")
	if r := a.ExecuteUICommand(commandRequest("repo.close", `{"repository":"gone"}`)); r.Error == nil || a.current() != s || s.current() != q {
		t.Fatal("the form's late check must not permit a stale target", r)
	}
}

func TestActivityArrivalFollowsIndependentRestoreWithoutTakingItOver(t *testing.T) {
	for _, mode := range []string{"success", "repository", "reopen", "leave", "return", "failure", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			a, p, _ := readingFixture(t)
			s := a.current()
			panel := func(open bool) {
				t.Helper()
				if r := a.ExecuteUICommand(a.pageCommandRequest("activity.panel", fmt.Sprintf(`{"visible":%t}`, open))); r.Status != "completed" || a.activity.State.Open() != open {
					t.Fatal("panel", r)
				}
			}
			saved := capturePage(p)
			cold := newPage(p.repo, "restored", "history")
			saved.PageID = cold.ID()
			cold.awaitRestore(&saved)
			s.pages.Append(cold)
			queue := fileSelectionQueue(a)
			if mode == "failure" {
				a.prefs.GitExecutable = "/missing/xggit/restore/git"
			}
			request := a.pageExportRequest("page.activate", cmdexec.Address{Page: cold.ID()})
			if mode == "repository" {
				r2 := *p.repo
				r2.Path = t.TempDir()
				r2.Common = r2.Path + "/.git"
				other := &session{repo: &r2, pages: workspacenav.Of(newPage(&r2, "other", "history"))}
				s.pages.Select(cold)
				a.sessions = workspacenav.Of(other, s)
				request = a.pageExportRequest("repo.activate", cmdexec.Address{Repository: s.repo.Identity()})
			}
			panel(true)
			start := a.ExecuteUICommand(request)
			if start.Status != "accepted" || a.current() != s || s.current() != cold || !a.activity.State.Open() || !cold.primaryJob.Busy || cold.primaryJob.Command != nil {
				t.Fatal("activation did not wait independently", start.Status, start.Error)
			}
			switch mode {
			case "reopen":
				panel(false)
				panel(true)
			case "leave", "return":
				// Keep the original panel. Even A-B-A revokes this visit.
				s.pages.Select(p)
				if mode == "return" {
					s.pages.Select(cold)
				}
			case "cancel":
				a.commands.Execution(start.RequestID).Kernel.Cancel("canceled", "stop waiting")
			}
			roots := a.commands.Len()
			final := waitReadLifecycle(t, a, queue, start)
			for cold.primaryJob.Busy || cold.detailJob.Busy || cold.fileJob.Busy {
				fileSelectionApply(t, queue)
			}
			wantClosed := mode == "success" || mode == "repository"
			closed := presentationFacts(final, "panel.closed")
			if (mode != "cancel" && final.Status != "completed") || (mode == "cancel" && final.Status != "canceled") || a.activity.State.Open() == wantClosed || (len(closed) == 1) != wantClosed || len(closed) > 1 || len(presentationFacts(final, "page.restored")) != 0 || a.commands.Len() != roots || panelNavigationReady(cold) != (mode != "failure") {
				t.Fatal("restore reassigned, premature or lost dismissal", final.Status, final.Error, a.activity.State.Open(), len(closed), cold.primaryJob.Err, panelNavigationReady(cold))
			}
			if wantClosed && final.Receipts[len(final.Receipts)-1].ExecutionID != start.RequestID {
				t.Fatal("dismissal on foreign root")
			}
		})
	}
}
