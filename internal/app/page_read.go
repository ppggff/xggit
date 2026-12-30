package app

// Cross-feature coordination. Keep one guarded page read across activation, refresh and
// restoration.

import (
	"context"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/pages"
	"xggit/internal/gitread"
)

// pageRead is one read that belongs to an open page. An execution owns it,
// except when a saved page is rebuilt without one.
type pageRead struct {
	owner      *session
	page       *page
	repo       *gitread.Repo
	slot       *cmdexec.Slot
	guard      cmdkernel.Guard
	execution  *cmdexec.Execution
	task       *cmdexec.Task
	resources  taskResources
	generation uint64
}

// pageReadResult is what a finished read changes. A failed read installs nothing.
type pageReadResult struct {
	body           bodySummary
	before, after  cmdkernel.FactValue
	commandEffects []cmdkernel.Effect // Reported instead of the body by the command that opened the page,
	commandGuard   cmdkernel.Guard    // while this still matches.
	install        func()
	from           *gitread.Repo // Reported as the repository that was read; the page's current one when nil.
	restored       *gitread.Repo // Set when the read also proves the saved page's repository.
	nested         bool          // The page body that owns this read already reports itself.
}

func (a *App) newPageRead(s *session, p *page, slot *cmdexec.Slot, e *cmdexec.Execution) pageRead {
	return pageRead{owner: s, page: p, repo: p.repo, slot: slot, guard: a.liveOpenPageGuard(s, p), execution: e}
}

// Only a new command chooses a Git execution environment. Restoration
// and continuations keep the resources of their accepted parent instead.
func (r *pageRead) bindCommand(a *App) {
	r.resources = a.repositoryTaskResources(r.execution, r.slot, r.repo)
}

// History and detail have separate command and snapshot installation paths.
// Authorize that choice before either path changes the page's waiting state.
func (r *pageRead) authorized(a *App, snapshot bool, parent *cmdexec.Task) bool {
	return r.owner != nil && r.page != nil && r.repo != nil && r.slot != nil && r.generation == 0 &&
		pages.ReadAuthority(r.guard, snapshot, r.execution != nil, parent != nil) &&
		r.guard.Matches(a.liveOpenPageGuard(r.owner, r.page))
}

// A continuation retains the original environment and guard. The new task
// must win its own slot. Never retarget the completed read.
func (r pageRead) nextPageRead(slot *cmdexec.Slot) pageRead {
	r.slot, r.generation, r.task = slot, 0, nil
	return r
}

// start reports whether the scheduler accepted the read. Rejection must
// leave the existing owner of the slot alone.
func (r *pageRead) start(a *App, parent *cmdexec.Task, location, operation string, work func(context.Context) (func(), error)) bool {
	if r.slot == nil || r.generation != 0 || r.guard.PageIncarnation == 0 {
		return false
	}
	previous := r.slot.Seq
	a.runTask(r.execution, parent, r.slot, location, operation, r.resources, cmdkernel.DiscardCanceledRead, work)
	if r.slot.Seq == previous {
		return false
	}
	r.generation, r.task = r.slot.Seq, r.slot.Command
	return true
}

// The accepted restoration may resolve to a linked worktree. Keep the
// execution, task, page incarnation, source epoch and original read intact.
// Only the handoff to the content reader sees the confirmed repository.
func (r pageRead) restoredWorktree(a *App) *pageRead {
	r.repo = r.page.repo
	r.guard.Owner = a.historyOwner(r.owner, r.page)
	return &r
}

// An already known shallow boundary reports its notice synchronously on
// the original caller's task, or on the command itself at the root.
func (r *pageRead) inlineDetail(parent *cmdexec.Task) {
	r.generation, r.task = r.slot.Seq, parent
}

// A superseded callback must not even cancel its replacement.
func (r *pageRead) ownsSlot() bool {
	return r.slot != nil && r.generation != 0 && r.slot.Seq == r.generation
}

func (r *pageRead) ownsPage(a *App) bool {
	return !a.closing && r.owner != nil && r.page != nil && r.guard.PageIncarnation != 0 && r.ownsSlot() &&
		r.guard.Matches(a.liveOpenPageGuard(r.owner, r.page)) &&
		a.commands.active == r.execution && a.commands.activeTask == r.task
}

func (r *pageRead) bound(a *App) bool {
	return r.resources.binding != nil && a.taskBinding == r.resources.binding &&
		(r.execution == nil) == (r.task == nil)
}

// current checks the original page and completion context. Each reader
// still validates its own immutable target before publishing.
func (r *pageRead) current(a *App) bool {
	return r.ownsPage(a) && r.bound(a)
}

func (r *pageRead) discard() bool {
	if !r.ownsSlot() {
		return false
	}
	r.slot.Invalidate("canceled")
	return true
}

// publish installs a result that is still current. The command form commits
// one receipt with it, also for a failed read.
func (r *pageRead) publish(a *App, v pageReadResult) bool {
	ready := v.body.Status == "ready"
	if r.execution == nil {
		if !ready {
			return false
		}
		v.install()
		if !v.nested {
			a.reconcileNavigationPage(r.page, true)
		}
		return true
	}
	e, guard := r.execution, r.task.Kernel.Guard
	from := v.from
	if from == nil {
		from = r.page.repo
	}
	before := a.lifecycleValue(r.owner, r.page, from, "reading")
	after := before
	after.Phase, after.Revision, after.Path = "body-"+v.body.Status, v.body.Revision, v.body.Path
	kind := "page.body." + v.body.Status
	if v.restored != nil {
		kind, before.Phase = "page.restored", "restoring"
		after = a.lifecycleValue(r.owner, r.page, v.restored, "restored")
	}
	before.Operation, after.Operation = e.Result.CommandID, e.Result.CommandID
	fact := cmdkernel.Effect{Kind: kind,
		Before: cmdkernel.Target{Owner: guard.Owner, Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&before), v.before}},
		After:  cmdkernel.Target{Owner: guard.Owner, Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&after), feature.BodyFact.Of(&v.body), v.after}}}
	effects, live := []cmdkernel.Effect{fact}, guard
	if v.commandEffects != nil {
		effects, live = v.commandEffects, v.commandGuard
	}
	err := r.task.Kernel.Commit(live, effects, func() cmdkernel.StateToken {
		if ready {
			v.install()
		}
		if lifecycleOf(e) != nil {
			lifecycleOf(e).state = after
		}
		return a.uiStateToken()
	})
	if err != nil {
		e.Fail("publication_failed", err.Error())
		return false
	}
	return true
}
