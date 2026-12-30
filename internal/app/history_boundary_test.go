package app

import (
	"strings"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/history"
	"xggit/internal/feature/navigator"
	"xggit/internal/feature/sidebar"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"
)

func TestHistoryLocationConsumesOnlyForegroundNavigation(t *testing.T) {
	for _, background := range []bool{true, false} {
		a, p, q := locationFixture(t)
		if background {
			another := &session{repo: p.repo, pages: workspacenav.Of(newPage(p.repo, "another", "history"))}
			a.sessions.Append(another)
			a.sessions.Select(another)
		}
		pending := &navCandidate{Kind: "commit", Target: p.timeline.ID(0)}
		waiting := navigator.WaitingFor(*pending)
		a.navPending = waiting
		r := runLocation(a, p, "refs/heads/location")
		if background && a.navPending != waiting || !background && a.navPending != (navPending{}) {
			t.Fatal("wrong navigator ownership", background, r.Status, r.Error)
		}
		if got := finishHistorySelection(t, a, q, r); got.Status != "completed" {
			t.Fatal(got.Status, got.Error)
		}
	}
	a, _, p, q := blameOpenFixture(t)
	pending := &navCandidate{Kind: "commit", Target: "user-choice"}
	waiting := navigator.WaitingFor(*pending)
	a.navPending = waiting
	r := openBlame(t, a, p, "1")
	if a.navPending != waiting {
		t.Fatal("feature location cleared a pending navigation")
	}
	if got := finishHistorySelection(t, a, q, r); got.Status != "completed" {
		t.Fatal(got.Status, got.Error)
	}
}
func TestHistoryLocationUsesThePageRepositoryAndLiveSidebar(t *testing.T) {
	a, p, _ := locationFixture(t)
	s := a.current()
	other := &gitread.Repo{Path: "/other", Common: "/other/.git"}
	// A page may still belong to the previous source during a session transition.
	old := s.repo
	s.repo = other
	defer func() { s.repo = old }()
	if owner, found, err := a.historySelectionPage(cmdexec.Address{Page: p.ID(), Repository: old.Identity()}); err != nil || owner != s || found != p || s.repo != other {
		t.Fatal("original page rejected or active owner overwritten", err)
	}
	if _, _, err := a.historySelectionPage(cmdexec.Address{Page: p.ID(), Repository: other.Identity()}); err == nil {
		t.Fatal("accepted the repository of the replacement source")
	}
	s.repo = old
	s.commandIdentity()
	var key string
	for _, row := range a.sideRows(s) {
		if row.Kind == "branch" && row.Target == "refs/heads/location" {
			key = sidebar.RowKey(row)
			break
		}
	}
	if v, _, err := a.resolveSidebarLocation(sidebar.Navigate{Direction: "activate", Page: p.ID(), Target: key}); err != nil || v == nil || key == "" || v.sideKey != key {
		t.Fatal("live sidebar selection rejected", key, v, err)
	}
	if _, _, err := a.resolveSidebarLocation(sidebar.Navigate{Direction: "activate", Page: p.ID(), ProjectionToken: "stale"}); err == nil || !strings.Contains(err.Error(), "侧栏视图已变化") {
		t.Fatal("sidebar admitted a stale location", err)
	}
	if _, _, err := a.resolveSidebarLocation(sidebar.Navigate{Direction: "activate", Page: "stale"}); err == nil || !strings.Contains(err.Error(), "侧栏仓库已变化") {
		t.Fatal("sidebar admitted an obsolete page", err)
	}
}

func TestHistoryReceiptDeduplicatesSequencesAndDestinations(t *testing.T) {
	a, p, _ := locationFixture(t)
	n := &navigationProjection{}
	e := &cmdexec.Execution{Result: cmdexec.Result{RequestID: "owner"}}
	a.consumeNavigationReceipt(e, cmdkernel.Receipt{ExecutionID: "owner", Sequence: 1})
	e.Attach(n)
	for _, tc := range []struct {
		owner             string
		sequence, through uint64
	}{
		{"owner", 0, 0}, {"other", 7, 0}, {"owner", 4, 4}, {"owner", 3, 4}, {"owner", 4, 4}, {"other", 5, 4}, {"owner", 5, 5},
	} {
		a.consumeNavigationReceipt(e, cmdkernel.Receipt{ExecutionID: tc.owner, Sequence: tc.sequence})
		if n.received.Through() != tc.through {
			t.Fatal(tc, n.received.Through())
		}
	}
	for _, i := range []int{0, 1, 0} {
		a.projectRecent(n, navCandidate{Kind: "commit", Owner: a.current(), Common: p.repo.Identity(), Worktree: p.repo.Path, Target: p.timeline.ID(i)})
	}
	if a.prefs.NavigatorRecent.Len() != 2 || a.prefs.NavigatorRecent.At(0).Target != p.timeline.ID(1) {
		t.Fatal("a duplicate displaced the newer commit", a.prefs.NavigatorRecent)
	}
	for _, path := range []string{"/first", "/second", "/first"} {
		a.projectRecentRepo(n, path)
	}
	if len(a.prefs.RecentRepos) < 2 || a.prefs.RecentRepos[0] != "/second" || a.prefs.RecentRepos[1] != "/first" {
		t.Fatal("a duplicate displaced the newer repository", a.prefs.RecentRepos)
	}
}

func TestHistoryReceiptOnlyProjectsForegroundReads(t *testing.T) {
	a := &App{}
	for _, id := range []string{"history.locate", "worktree.activate", "page.refresh"} {
		for _, active := range []bool{false, true} {
			for _, stale := range []bool{false, true} {
				focus := a.navigationFocus()
				if stale {
					focus.page++
				}
				e := &cmdexec.Execution{}
				if id == "history.locate" {
					e.Attach(&historyLocationIntent{activate: active, focus: focus})
				} else {
					e.Attach(&readLifecycleIntent{id: id, activate: active, startFocus: focus})
				}
				if a.navigationReadVisible(e) != (active && !stale) {
					t.Fatal(id, active, stale)
				}
			}
		}
	}
}

func TestHistoryAdmissionRequiresInstalledPageAndCannotReplacePendingRestore(t *testing.T) {
	a, s, p := selectionFixture(t, 4, 40)
	uninstalled := newPage(p.repo, "unopened", "history")
	for _, page := range []*page{nil, uninstalled} {
		if plan, err := a.prepareHistoryRead(s, page, nil, false, false); plan != nil || err == nil || err.Error() != "历史读取缺少已安装原页面" {
			t.Fatal("admitted an unattached page", err)
		}
	}
	pending := primaryTarget{unverified: true, saved: &savedPage{Kind: p.Kind()}}
	p.primary = p.primary.Park(pending)
	if plan, err := a.prepareHistoryRead(s, p, nil, false, false); plan != nil || err == nil || err.Error() != "请等待页面恢复完成" {
		t.Fatal("read replaced a pending restore", err)
	}
	if err := a.readHistoryMetadata(nil, historyMetadataRequest{owner: s, page: uninstalled, row: gitread.Commit{OID: p.timeline.ID(0)}}, nil); err == nil {
		t.Fatal("metadata crossed a closed page")
	}
	if err := a.applyHistorySelection(nil, &historySelectionIntent{owner: s, page: p}); err == nil {
		t.Fatal("selection without a command")
	}
	if err := a.stepHistory(nil, s, p, 1); err == nil {
		t.Fatal("advance without a command")
	}
	before := historySelectionToken(p)
	a.selectedHistoryTab(s, p)
	a.readRestoredHistory(nil)
	if a.error != "历史恢复缺少原快照读取合同" {
		t.Fatal(a.error)
	}
	a.readRepositoryHistory(nil, s, p)
	if a.error != "首屏历史缺少原仓库快照安装合同" {
		t.Fatal(a.error)
	}
	a.beginHistoryRead(&historyReadPlan{pageRead: pageRead{owner: s, page: p, repo: p.repo, slot: p.primaryReadSlot()}, snapshot: true}, nil)
	if a.error != "历史读取缺少执行或快照发布合同" || p.primary.Next() != pending || p.primaryJob.Busy || s.pages.Len() != 1 || historySelectionToken(p) != before || a.commands.Len() != 0 {
		t.Fatal("invalid reader affected original owner", a.error)
	}
}

func TestHistoryLocationOwnerRejectsUnknownPageAndClosedWindow(t *testing.T) {
	a, s, p := selectionFixture(t, 3, 40)
	input := history.Plan{Command: "history.locate", Target: p.timeline.ID(0), Page: p.ID()}
	fail := func(args history.Plan, reason string) {
		t.Helper()
		v, err := a.resolveHistoryLocation(args)
		if err == nil || v != nil || !strings.Contains(err.Error(), reason) {
			t.Fatal("location admission", reason, err)
		}
	}
	a.closing = true
	fail(input, "正在关闭")
	a.closing = false
	missing := input
	missing.Page = "absent"
	fail(missing, "")
	if v, err := a.resolveSearchLocation(missing); v != nil || err == nil {
		t.Fatal("search located a different page")
	}
	s.unavailable = savedPlaceholder(savedSession{})
	fail(input, "仓库暂不可用")
	s.unavailable = unavailableSession{}
	invalid := input
	invalid.Worktree = "/other"
	fail(invalid, "工作区已变化")
	a.uiPost = nil
	fail(input, "需要应用窗口")
	a.uiPost = func(func()) {}
	v, err := a.resolveHistoryLocation(input)
	if err != nil || v.source != p || v.history != p || v.owner != s || a.liveLocationOrigin(v).PageIncarnation == 0 {
		t.Fatal("valid owner", err)
	}
	if e, err := a.newHistoryLocationExecution(cmdexec.Result{}, v); err == nil || e != nil {
		t.Fatal("empty command identity")
	}
	v.from = &feature.Locate{Live: func() bool { return false }}
	if a.liveLocationOrigin(v).PageIncarnation != 0 {
		t.Fatal("feature withdrew ownership")
	}
	v.from = nil
	p.commandInstance++
	if a.liveLocationOrigin(v).PageIncarnation != 0 || a.liveLocationOrigin(nil).PageIncarnation != 0 || a.commands.Len() != 0 || p.primaryJob.Busy {
		t.Fatal("location reacquired a replaced owner")
	}
}

func TestHistoryReadContractRejectsForeignWindowBeforePublication(t *testing.T) {
	for _, snapshot := range []bool{true, false} {
		a, s, p := selectionFixture(t, 3, 40)
		before := historySelectionToken(p)
		plan, err := a.prepareHistoryRead(s, p, nil, false, false)
		if err != nil {
			t.Fatal(err)
		}
		plan.snapshot = snapshot
		plan.resources = a.snapshotReadResources(p.repo.Location())
		a.taskBinding = plan.resources.binding
		plan.generation = p.primaryJob.Start(p.repo.Location(), "test-history")
		p.beginPrimary(primaryTarget{}, nil)
		if !snapshot {
			k, err := cmdkernel.New(t.Context(), cmdkernel.Start{CommandID: "page.refresh", ExecutionID: "refresh", Guard: plan.guard, Target: cmdkernel.Target{Owner: plan.guard.Owner}})
			if err != nil {
				t.Fatal(err)
			}
			plan.execution = cmdexec.New(cmdexec.Result{CommandID: "page.refresh", RequestID: "refresh"}, k, nil)
			plan.task = &cmdexec.Task{}
			a.commands.active, a.commands.activeTask = plan.execution, plan.task
		}
		if !a.historyReadCurrent(plan) {
			t.Fatal("fixture has no live history owner", snapshot)
		}
		replaced := *plan.repo
		replaced.Path = "/replacement"
		foreign := *plan
		foreign.repo = &replaced
		if a.historyReadCurrent(&foreign) {
			t.Fatal("accepted foreign worktree")
		}
		duplicate := *plan
		duplicate.installed = true
		if a.historyReadCurrent(&duplicate) {
			t.Fatal("already installed")
		}
		a.continueCommandHistoryResult(&historyReadPlan{snapshot: snapshot}, historyFollowup{})
		// Success without a history index cannot be attributed to either kind
		// of request, even while every command, generation and owner is current.
		if snapshot {
			if a.installSnapshotHistoryResult(plan, historyReadResult{}) || p.primaryJob.Err != "历史快照结果与原请求不匹配" {
				t.Fatal("foreign snapshot", p.primaryJob.Err)
			}
		} else {
			if a.publishCommandHistoryResult(plan, historyReadResult{}) || plan.execution.Result.Error == nil || plan.execution.Result.Error.Code != "invalid_history_result" {
				t.Fatal("foreign command result", plan.execution.Result.Error)
			}
			a.commands.active, a.commands.activeTask = nil, nil
			plan.execution.Kernel.Cancel("superseded", "done")
		}
		if p.primaryJob.Result != "failed" || plan.installed || historySelectionToken(p) != before || p.timeline.Len() != 3 {
			t.Fatal("failed publication changed the displayed window")
		}
		p.stopPrimaryRead()
	}
}

func TestHistoryPublicationGuardRetainsBothGenerationsUntilPageReplacement(t *testing.T) {
	a, s, p := selectionFixture(t, 2, 40)
	before := historySelectionToken(p)
	original := a.liveHistoryGuard(s, p)
	k, err := cmdkernel.New(t.Context(), cmdkernel.Start{CommandID: "history.select", ExecutionID: "original", Guard: original, Target: cmdkernel.Target{Owner: original.Owner}})
	if err != nil {
		t.Fatal(err)
	}
	v := &historySelectionIntent{page: p, owner: s}
	e := cmdexec.New(cmdexec.Result{CommandID: "history.select", RequestID: "original"}, k, v)
	a.commands.active = e
	if a.activeHistorySelection(p) != e {
		t.Fatal("pending command not found")
	}
	g := a.historyReadGuard(e, 42)
	if len(g.Requests) != 2 || g.Requests[0].Lane != "selection" || g.Requests[0].Generation != p.timeline.Selected().Revision() || g.Requests[1].Lane != "job" || g.Requests[1].Generation != 42 {
		t.Fatal("source fences", g.Requests)
	}
	p.commandInstance++
	replaced := historySelectionToken(p)
	if replaced == before {
		t.Fatal("replacement did not revoke the old selection token")
	}
	if err := a.applyHistorySelection(e, v); err == nil || err.Error() != "历史目标已失效" || historySelectionToken(p) != replaced {
		t.Fatal("old selection accepted", err)
	}
	a.sessions = workspacenav.Tabs[*session]{}
	if guard := a.historyReadGuard(e, 43); guard.PageIncarnation != 0 || len(guard.Requests) != 0 {
		t.Fatal("closed source kept read fences")
	}
	k.Cancel("superseded", "closed")
	if a.activeHistorySelection(p) != nil {
		t.Fatal("canceled selection still offered")
	}
	a.commands.active = nil
}
