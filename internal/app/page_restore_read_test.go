package app

import (
	"context"
	"reflect"
	"testing"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/operation"
	"xggit/internal/pagekind"
	"xggit/internal/workspacenav"
)

func TestHistoryRestorePreservesAcceptedPageOptions(t *testing.T) {
	for _, change := range []struct{ before, after string }{{"3", "full"}, {"full", "3"}} {
		t.Run(change.before+"-to-"+change.after, func(t *testing.T) {
			a, original, wait := collaborationFixture(t)
			s := a.current()
			a.initializeSessionReadingOptions(s)
			readRun(t, a, wait, "editor.configure", displayExample{Page: original.ID(), Scope: "page", Context: change.before})
			collabRun(t, a, original, "collaboration.view", collaboration.Request{Kind: "expand", Target: anchorEditor(collaborationAnchor(original)), Status: "true"})
			saved := capturePage(original)
			if saved.Reading.Diff == nil || saved.Reading.Diff.ExpandUnchanged != (change.before == "full") || !saved.Collaboration.Open {
				t.Fatal("fixture needs the original diff and open discussion")
			}
			p := newPage(original.repo, "restored", "history")
			saved.PageID = p.ID()
			p.awaitRestore(&saved)
			s.pages.Append(p)
			s.pages.SelectAt(s.pages.Len() - 1)
			queue := fileSelectionQueue(a)
			deadline := time.After(10 * time.Second)
			next := func() {
				t.Helper()
				select {
				case callback := <-queue:
					callback()
				case <-deadline:
					t.Fatal("restore timed out")
				}
			}
			a.readRestoredPage(s, p)
			// An edit made after the request was accepted belongs to this
			// page. Neither repository verification nor list arrival owns it.
			focused := !p.info.Focused()
			p.info = p.info.WithFocused(focused)
			p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("live draft"))
			collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "close"})
			if pageSnapshot(p).Collaboration.Open {
				t.Error("identity checkpoint lost the closed discussion")
			}
			for p.restoring() {
				next()
			}
			if p.listTarget() == nil || !p.primaryJob.Busy {
				t.Fatal("expected pending history read")
			}
			wrap := !a.effectiveReadingOptions(p).Wrap
			full := change.after == "full"
			readRun(t, a, wait, "editor.configure", displayExample{Page: p.ID(), Scope: "page", Wrap: cmdexec.Bool(wrap), Context: change.after})
			check := func() {
				t.Helper()
				snapshot := pageSnapshot(p)
				if p.info.Focused() != focused || p.timeline.Draft().Text() != "live draft" {
					t.Error("late content overwrote the live page")
				}
				if options := a.effectiveReadingOptions(p); options.Wrap != wrap || options.Context != change.after ||
					snapshot.ReadingOptions == nil || snapshot.ReadingOptions.Wrap != wrap || snapshot.FullContext != full || snapshot.DiffContext != change.after {
					t.Errorf("lost accepted options: live=%+v, saved=%+v, context=%q/full=%v", options, snapshot.ReadingOptions, snapshot.DiffContext, snapshot.FullContext)
				}
				if snapshot.Reading == nil || snapshot.Reading.Diff == nil || snapshot.Reading.Diff.ExpandUnchanged != full {
					t.Error("checkpoint lost the requested diff expansion")
				}
				if p.notes.Open() || snapshot.Collaboration.Open {
					t.Error("restore reopened the discussion")
				}
			}
			check()
			for p.listTarget() != nil || p.primaryJob.Busy || p.detailJob.Busy || p.fileJob.Busy {
				next()
				check()
			}
			if !p.hasDiff() || p.fileBodyReadingValue().Diff.ExpandUnchanged != full {
				t.Error("restored diff body disagrees with the accepted context")
			}
			if p.primaryJob.Err != "" || p.detailJob.Err != "" || p.fileJob.Err != "" || p.CommitID() != saved.Commit || p.CurrentPath() != saved.CurrentPath || p.Comparison() != saved.Comparison {
				t.Fatal("restore lost the saved content target", p.CommitID(), p.CurrentPath(), p.Comparison())
			}
		})
	}
}

func TestRestoredPageReadHasIndependentFirstBindingAndDetachedSnapshot(t *testing.T) {
	a, p, _ := readingFixture(t)
	s := a.current()
	saved := capturePage(p)
	originalText := saved.Inputs.Text
	q := newPage(p.repo, "restored", "history")
	q.awaitRestore(&saved)
	s.pages.Append(q)
	queue := fileSelectionQueue(a)
	ambient := testUICommandExecution(t, "unrelated")
	anchor := cmdexec.Slot{Busy: true}
	if !a.trackUICommandTask(ambient, nil, &anchor, "unrelated", "", 0, 0) {
		t.Fatal("fixture")
	}
	defer anchor.Stop()
	foreign := gitread.NewBinding(gitread.Executor{Executable: "/unrelated/command/git"})
	executor := foreign.Executor()
	a.commands.active, a.commands.activeTask = ambient, anchor.Command
	a.taskExecutor, a.taskBinding, a.taskSourceID = &executor, foreign, "unrelated-source"
	defer func() {
		a.commands.active, a.commands.activeTask = nil, nil
		a.taskExecutor, a.taskBinding, a.taskSourceID = nil, nil, ""
	}()
	count := a.commands.Len()
	a.readRestoredPage(s, q)
	if q.primaryJob.Command != nil || q.primaryJob.Binding == foreign || q.primaryJob.Executor.Executable == executor.Executable || a.commands.active != ambient || a.taskBinding != foreign {
		t.Fatal("snapshot first read borrowed or replaced outer origin")
	}
	saved.Inputs.Text = "changed external saved input"
	saved.Query.Text = "changed external saved query"
	if len(saved.Selected) > 0 {
		saved.Selected[0] = "changed external saved selection"
	}
	ambient.Kernel.Cancel("test_cancel", "cancel unrelated root")
	deadline := time.After(10 * time.Second)
	for q.restoring() || q.primaryJob.Busy || q.detailJob.Busy || q.fileJob.Busy {
		select {
		case callback := <-queue:
			callback()
		case <-deadline:
			t.Fatal("independent restoration did not finish", q.primaryJob.Err, q.detailJob.Err, q.fileJob.Err)
		}
		if a.commands.active != ambient || a.taskBinding != foreign || a.taskSourceID != "unrelated-source" {
			t.Fatal("reading completion failed to restore outer environment")
		}
	}
	if q.CommitID() != p.CommitID() || q.CurrentPath() != p.CurrentPath() || q.timeline.Draft().Text() != originalText || q.timeline.Query().Text == saved.Query.Text || s.current() != p || a.commands.Len() != count || len(executionResult(ambient).Tasks) != 1 {
		t.Fatal("snapshot restoration lost identity/draft or created an unrelated user root", q.CommitID(), q.CurrentPath(), q.timeline.Draft().Text())
	}
	s.stop()
}

func TestRestoredPageReadRejectsClosedAndSameIDReplacement(t *testing.T) {
	for _, replacement := range []bool{false, true} {
		t.Run(map[bool]string{false: "closed", true: "replacement"}[replacement], func(t *testing.T) {
			a, p, _ := readingFixture(t)
			s := a.current()
			queue := fileSelectionQueue(a)
			saved := capturePage(p)
			q := newPage(p.repo, "restored", "history")
			q.awaitRestore(&saved)
			s.pages.Append(q)
			a.readRestoredPage(s, q)
			var callback func()
			select {
			case callback = <-queue:
			case <-time.After(10 * time.Second):
				t.Fatal("read missing")
			}
			s.pages = workspacenav.Restore(s.pages.Snapshot()[:1], 0)
			var other *page
			if replacement {
				other = newPage(p.repo, "replacement", "history")
				other.installPageState(other.WithID(q.ID()))
				other.timeline = other.timeline.WithDraft(other.timeline.Draft().WithText("keep replacement draft"))
				s.pages.Append(other)
			}
			callback()
			if !q.restoring() || q.CommitID() != "" || q.timeline.Len() != 0 || q.primaryJob.Result != "canceled" || other != nil && (other.timeline.Draft().Text() != "keep replacement draft" || other.restoring() || other.timeline.Len() != 0) {
				t.Fatal("late restoration wrote closed/replacement page")
			}
			s.stop()
		})
	}
}

func TestRestoredPageReadPortsRejectMissingOrForeignPayloadAndStaleGeneration(t *testing.T) {
	a, p, _ := readingFixture(t)
	s := a.current()
	saved := capturePage(p)
	binding := gitread.NewBinding(a.gitExecutor())
	plan := &pageRestoreRead{pageRead: pageRead{owner: s, page: p, repo: p.repo, slot: p.primaryReadSlot(), generation: p.primaryJob.Seq + 1, guard: a.historyOwnerGuard(s, p), resources: taskResources{binding: binding}}, snapshot: &saved, request: historyread.RestoreRequest{Location: p.repo.Location(), Common: p.repo.Identity(), Kind: string(p.Kind()), Commit: p.CommitID()}}
	p.primaryJob.Seq = plan.generation
	p.primary = p.primary.Begin(primaryTarget{saved: &saved, unverified: true}, plan.generation)
	a.taskBinding = binding
	defer func() { a.taskBinding = nil }()
	before := p.Commit()
	for _, result := range []historyread.RestoreResult{{}, {Repo: p.repo, Request: plan.request, Commit: gitread.Commit{OID: "foreign"}}} {
		if a.publishSnapshotPageRead(plan, result) || p.primary.Next().saved != &saved || !reflect.DeepEqual(p.Commit(), before) || p.primaryJob.Result != "failed" {
			t.Fatal("missing/foreign result installed")
		}
	}
	p.primaryJob.Seq++
	p.primaryJob.Result = "running"
	p.primaryJob.Completed = false
	result := historyread.RestoreResult{Request: plan.request, Repo: p.repo, Commit: p.Commit()}
	if a.publishSnapshotPageRead(plan, result) || p.primaryJob.Result != "running" || p.primaryJob.Completed || p.primary.Next().saved != &saved {
		t.Fatal("old generation relabeled replacement job")
	}
	if a.publishCommandPageRestore(plan, result) || p.primaryJob.Result != "running" {
		t.Fatal("wrong publication port changed replacement job")
	}
	s.stop()
}

func TestRestoreDomainReadsActualIdentityAndRejectsWrongTargetWithoutPartialPayload(t *testing.T) {
	a, p, _ := readingFixture(t)
	defer a.current().stop()
	request := historyread.RestoreRequest{Location: p.repo.Location(), Common: p.repo.Identity(), Kind: "blame", Commit: p.CommitID(), Revision: p.repo.Head, Path: p.CurrentPath()}
	result, err := historyread.Restore(context.Background(), request)
	if err != nil || result.Request != request || result.Repo.Identity() != request.Common || result.Commit.OID != request.Commit || len(result.Blame) == 0 {
		t.Fatal("actual restore read missing", err)
	}
	for _, mode := range []string{"contract", "kind", "identity", "commit", "path", "canceled"} {
		req := request
		ctx := context.Background()
		switch mode {
		case "contract":
			req.Common = ""
		case "kind":
			req.Kind = "unknown"
		case "identity":
			req.Common = "different"
		case "commit":
			req.Commit = "missing-revision"
		case "path":
			req.Path = "missing-file"
		case "canceled":
			var cancel context.CancelFunc
			ctx, cancel = context.WithCancel(ctx)
			cancel()
		}
		got, err := historyread.Restore(ctx, req)
		if err == nil || got.Repo != nil || got.Commit.OID != "" || len(got.Blame) != 0 || got.Request != (historyread.RestoreRequest{}) {
			t.Fatal("failed domain read returned partial payload", mode, err)
		}
	}
}

func TestCommandRestoreMissingSnapshotDoesNotReplaceExistingRead(t *testing.T) {
	a, p, _ := readingFixture(t)
	s := a.current()
	v, err := a.registeredPageRequest("page.refresh", `{}`)
	if err != nil {
		t.Fatal(err)
	}
	e, err := a.newReadLifecycleExecution(cmdexec.Result{RequestID: operation.Token(), CommandID: "page.refresh"}, v)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Kernel.Cancel("test_done", "done")
	canceled := false
	p.primaryJob = cmdexec.Slot{Seq: 500, Busy: true, Cancel: func() { canceled = true }}
	a.restoreCommandPage(e, nil, s, p)
	if canceled || !p.primaryJob.Busy || p.primaryJob.Seq != 500 || e.Kernel.Result.Error == nil || e.Kernel.Result.Error.Code != "missing_restore_contract" || len(executionResult(e).Tasks) != 0 || len(executionResult(e).Receipts) != 0 || p.restoring() {
		t.Fatal("missing snapshot silently succeeded or replaced another read")
	}
	s.stop()
}

// A verified linked worktree changes the content reader's repository.
// Neither the original read nor a consumed continuation may publish again.
func TestPageRestoreHandsOffOnlyTheVerifiedWorktree(t *testing.T) {
	a, s, _ := operationFixture(t)
	p := newPage(s.repo, "Todo", pagekind.Todo)
	s.pages.Append(p)
	linked := *s.repo
	linked.Path = "/linked"
	saved := capturePage(p)
	saved.Path = linked.Path
	plan := &pageRestoreRead{pageRead: a.newPageRead(s, p, p.primaryReadSlot(), nil), snapshot: &saved,
		request: historyread.RestoreRequest{Location: linked.Path, Common: linked.Identity(), Kind: string(p.Kind())}}
	plan.generation, p.primaryJob.Seq = 3, 3
	p.primary = p.primary.Begin(primaryTarget{saved: &saved, unverified: true}, plan.generation)
	plan.resources.binding = gitread.NewBinding(a.gitExecutor())
	a.taskBinding = plan.resources.binding
	before := plan.guard.Clone()
	if !a.publishSnapshotPageRead(plan, historyread.RestoreResult{Request: plan.request, Repo: &linked}) {
		t.Fatal("linked repository rejected")
	}
	h := plan.handoff
	if h == nil || h.repo != &linked || h.guard.Owner.Worktree != linked.Path || !h.current(a) || !a.pageRestoreContinuationCurrent(plan) {
		t.Fatal("content reader did not receive the verified worktree")
	}
	if plan.repo != s.repo || !reflect.DeepEqual(before, plan.guard) || plan.current(a) || a.pageRestoreReadCurrent(plan) {
		t.Fatal("original read was rebound")
	}
	if h.guard.SourceEpoch != before.SourceEpoch || h.guard.PageIncarnation != before.PageIncarnation || h.generation != plan.generation || h.slot != plan.slot || h.resources.binding != plan.resources.binding {
		t.Fatal("worktree change also replaced the page, source or task")
	}
	p.bindPageRepository(s.repo)
	if a.pageRestoreContinuationCurrent(plan) {
		t.Fatal("old worktree accepted")
	}
	p.bindPageRepository(&linked)
	a.taskBinding = gitread.NewBinding(a.gitExecutor())
	if a.pageRestoreContinuationCurrent(plan) {
		t.Fatal("another completion borrowed the handoff")
	}
	a.taskBinding = plan.resources.binding
	a.continueRestoredPageRead(plan)
	if plan.handoff != nil || a.pageRestoreContinuationCurrent(plan) || a.commands.Len() != 0 {
		t.Fatal("snapshot replayed a command or retained a consumed handoff")
	}
}
