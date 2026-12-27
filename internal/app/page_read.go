package app

// Cross-feature coordination. Keep one guarded page read across activation, refresh and
// restoration.

import (
	"context"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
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
	return pageRead{owner: s, page: p, repo: p.repo, slot: slot, guard: a.historyOwnerGuard(s, p), execution: e}
}

// start reports whether the slot admitted the read. When it did not, another
// read may still own the slot.
func (r *pageRead) start(a *App, parent *cmdexec.Task, location, operation string, work func(context.Context) (func(), error)) bool {
	previous := r.slot.Seq
	a.runTask(r.execution, parent, r.slot, location, operation, r.resources, cmdkernel.DiscardCanceledRead, work)
	if r.slot.Seq == previous {
		return false
	}
	r.generation, r.task = r.slot.Seq, r.slot.Command
	return true
}

// current reports whether the page, command, task and binding are still the
// ones this read started with. The caller adds what its own target needs.
func (r *pageRead) current(a *App) bool {
	return !a.closing && r.owner != nil && r.page != nil && r.resources.binding != nil && r.generation != 0 && (r.execution == nil) == (r.task == nil) &&
		r.slot.Seq == r.generation && r.guard.Matches(a.liveOpenPageGuard(r.owner, r.page)) &&
		a.commands.active == r.execution && a.commands.activeTask == r.task && a.taskBinding == r.resources.binding
}

// discard reports whether the slot still belonged to this read.
func (r *pageRead) discard() bool {
	if r.generation == 0 || r.slot.Seq != r.generation {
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

func pageReadStatus(failure error) string {
	if failure != nil {
		return "failed"
	}
	return "ready"
}
