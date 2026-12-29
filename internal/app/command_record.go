package app

// Cross-feature coordination. Observe the actual execution and route its receipts and
// publication snapshots to the matching record and sequence ancestors.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/operations"
)

func recordOf(e *cmdexec.Execution) *operations.Observation {
	return cmdexec.ValueOf[operations.Observation](e)
}

func (a *App) beginCommandRecord(e *cmdexec.Execution, kind, label string, owner *session, req UICommandRequest, revision uint64) {
	store := a.operationStore()
	repo, path := "", ""
	if owner != nil && owner.repo != nil {
		repo, path = repoName(owner), owner.repo.Location()
	}
	before := a.operationState(owner)
	id, record := operations.BeginObservation(store, kind, label, repo, path, before)
	e.Result.ActionID = id
	if record != nil {
		e.Attach(record)
		parent, root, step := e.Result.ParentRequestID, e.Result.RootRequestID, e.Result.StepID
		if call := req.sequence; call != nil {
			parent, root, step = call.parent, call.root, call.step
		}
		record.Describe(operations.Invocation{Command: e.Result.CommandID, Source: req.Source, Request: e.Result.RequestID,
			Execution: e.Kernel.Result.ExecutionID, Parent: parent, Root: root, Step: step, BeforeRevision: e.Result.BeforeToken.Revision,
			DefinitionRevision: revision, Arguments: req.Arguments, Private: collaborationOf(e) != nil})
	}
	e.Kernel.OnTask = func(task cmdkernel.TaskState) {
		if r := recordOf(e); r != nil {
			r.Settle(task)
		}
	}
	terminal := e.Kernel.OnTerminal
	e.Kernel.OnTerminal = func() {
		a.finishCommandRecord(e)
		if terminal != nil {
			terminal()
		}
	}
}

func (a *App) observeCommandTask(e *cmdexec.Execution, task uint64, kind, run string, trace uint64) {
	if e == nil {
		return
	}
	if record := recordOf(e); record != nil {
		record.Track(task, kind, run, trace)
	}
}

func (a *App) finishCommandRecord(e *cmdexec.Execution) {
	if record := recordOf(e); record != nil && record.Finish(e.Kernel.Result.Status) {
		cmdexec.Detach[operations.Observation](e)
	}
}

func (a *App) recordCommandRepository(e *cmdexec.Execution, s *session) {
	if record := recordOf(e); record != nil {
		record.Repository(repoName(s), s.repo.Location())
	}
}

func (a *App) retainCommandPublication(e *cmdexec.Execution, receipt cmdkernel.Receipt, snapshot []byte) {
	observers := []*operations.Observation{recordOf(e)}
	if run := sequenceOwnerOf(e); run != nil && !run.driver.Stopped() {
		for i := len(run.barriers) - 1; i >= 0; i-- {
			parent := run.barriers[i].execution
			observers = append(observers, recordOf(parent))
		}
	}
	operations.RetainPublication(e.Result.CommandID, receipt, snapshot, observers)
}

// Bind the display snapshot to the actual publication target. The foreground
// repository/page is not a substitute for an original background owner.
func (a *App) commandPublicationState(e *cmdexec.Execution, receipt cmdkernel.Receipt) []byte {
	identity := operations.ReceiptOwner(e.Kernel.Guard.Owner, receipt)
	owner := operations.PublicationOwner(identity, domainOwnerOf(e), a.sessions.All(), func(s *session) (string, string, bool) {
		if s.repo == nil {
			return "", "", false
		}
		return s.repo.Identity(), s.repo.Path, true
	}, a.catalogSessionMatches)
	if owner == nil && identity.RepoIdentity != "" {
		return operations.MissingSnapshot(identity)
	}
	if owner != nil && identity.PageID != "" {
		var pending *page
		if w := workspaceOf(e); w != nil {
			pending = w.page
		}
		target := operations.PublicationPage(identity.PageID, owner.pages.All(), owner.workPages, pending, func(p *page) string { return p.ID() })
		return a.operationState(owner, target)
	}
	return a.operationState(owner)
}
