package app

import (
	"encoding/json"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/operations"
	"xggit/internal/operation"
)

// A record observes an already admitted kernel execution. It owns no business
// callback, cancellation, success counter or independent lifetime.
type commandRecord struct {
	hasReceipts bool // Set only by actual kernel receipt observation, including children.
	store       *operation.Store
	id          string
	after       []byte
	tasks       map[uint64]int
}

func recordOf(e *cmdexec.Execution) *commandRecord { return cmdexec.ValueOf[commandRecord](e) }

func (a *App) beginCommandRecord(e *cmdexec.Execution, kind, label string, owner *session, req UICommandRequest, revision uint64) {
	// A transient settings filter neither edits preferences nor belongs in
	// persisted operation history, where typed search text would be retained.
	if auxiliaryOf(e) != nil && auxiliaryOf(e).kind == "settings.search.applied" {
		return
	}
	store := a.operationStore()
	repo, path := "", ""
	if owner != nil && owner.repo != nil {
		repo, path = repoName(owner), owner.repo.Location()
	}
	before := a.operationState(owner)
	id := store.Begin(kind, label, repo, path, before)
	e.Result.ActionID = id
	if id != "" {
		e.Attach(&commandRecord{store: store, id: id, after: before, tasks: map[uint64]int{}})
		args := req.Arguments
		if collaborationOf(e) != nil {
			args = nil
		}

		store.Command(id, e.Result.CommandID, commandSource(req.Source), e.Result.RequestID, args, e.Result.BeforeToken.Revision)
		parent, root, step := e.Result.ParentRequestID, e.Result.RootRequestID, e.Result.StepID
		if call := req.sequence; call != nil {
			parent, root, step = call.parent, call.root, call.step
		}
		store.LinkCommand(id, parent, root, step, revision)
		store.Capture(id, e.Kernel.Result.ExecutionID, e.Result.CommandID, "dedicated")
	}
	e.Kernel.OnTask = func(task cmdkernel.TaskState) {
		if record := recordOf(e); record != nil {
			if index, ok := record.tasks[task.ID]; ok {
				record.store.TaskResult(record.id, index, task.Status)
			}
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
	if e == nil || recordOf(e) == nil {
		return
	}
	record := recordOf(e)
	if _, exists := record.tasks[task]; exists {
		return
	}
	if index := record.store.Task(record.id, kind, run, trace); index >= 0 {
		record.tasks[task] = index
	}
}

func (a *App) finishCommandRecord(e *cmdexec.Execution) {
	record := recordOf(e)
	if record == nil {
		return
	}
	status := e.Kernel.Result.Status
	if status == "accepted" {
		return
	}
	if status == "completed" {
		status = "succeeded"
	} else if status == "failed" && record.hasReceipts {
		status = "partial" // An actual published prefix survives the failure.
	}
	record.store.Finish(record.id, status, record.after, record.hasReceipts)
	record.after = nil
	record.tasks = nil
	record.store = nil
	cmdexec.Detach[commandRecord](e)
}

func (a *App) recordCommandRepository(e *cmdexec.Execution, s *session) {
	if record := recordOf(e); record != nil {
		record.store.Repository(record.id, repoName(s), s.repo.Location())
	}
}

func (a *App) retainCommandPublication(e *cmdexec.Execution, receipt cmdkernel.Receipt, snapshot []byte) {
	observers := []*cmdexec.Execution{e}
	if run := sequenceOwnerOf(e); run != nil && !run.stopped {
		for i := len(run.stack) - 1; i >= 0; i-- {
			observers = append(observers, run.stack[i].execution)
		}
	}
	var recipient *commandRecord
	var ancestors []string
	for _, observer := range observers {
		record := recordOf(observer)
		if record == nil {
			continue
		}
		record.hasReceipts = true
		record.after = append([]byte(nil), snapshot...)
		if recipient == nil {
			recipient = record
		} else {
			ancestors = append(ancestors, record.id)
		}
	}
	if recipient == nil {
		return
	}
	value := operation.Receipt{ExecutionID: receipt.ExecutionID, Sequence: receipt.Sequence, CommittedToken: operation.ReceiptToken{Run: receipt.CommittedToken.Run, Revision: receipt.CommittedToken.Revision}}
	for _, effect := range receipt.Effects {
		before, _ := json.Marshal(effect.Before)
		after, _ := json.Marshal(effect.After)
		value.Effects = append(value.Effects, operation.Effect{Kind: effect.Kind, Before: before, After: after})
	}
	recipient.store.ObservePublication(recipient.id, e.Result.CommandID, value, snapshot, ancestors)
}

// Bind the display snapshot to the actual publication target. The foreground
// repository/page is not a substitute for an original background owner.
func (a *App) commandPublicationState(e *cmdexec.Execution, receipt cmdkernel.Receipt) []byte {
	owner := domainOwnerOf(e)
	identity := e.Kernel.Guard.Owner
	for _, effect := range receipt.Effects {
		target := effect.After
		if target.Owner.RepoIdentity != "" {
			identity = target.Owner
		}
		if target.DestinationPageID != "" {
			identity.PageID = target.DestinationPageID
		}
		if value := feature.LifecycleFact.In(target); value != nil && value.Repository != "" {
			identity = cmdkernel.Owner{SourceID: value.SourceID, RepoIdentity: value.Repository, Worktree: value.Worktree, PageID: value.PageID}
		}
	}
	if owner != nil && identity.RepoIdentity != "" && (owner.repo.Identity() != identity.RepoIdentity || identity.Worktree != "" && owner.repo.Path != identity.Worktree) {
		owner = nil
	}
	if owner == nil && identity.RepoIdentity != "" {
		for _, candidate := range a.sessions.All() {
			if candidate.repo == nil || candidate.repo.Identity() != identity.RepoIdentity || identity.Worktree != "" && candidate.repo.Path != identity.Worktree {
				continue
			}
			if identity.SourceID != "" && !a.catalogSessionMatches(candidate, identity.SourceID) {
				continue
			}
			owner = candidate
			break
		}
		if owner == nil {
			value, _ := json.Marshal(operations.Snapshot[savedPage]{Version: 1, Repository: identity.RepoIdentity, Worktree: identity.Worktree, PageID: identity.PageID, Complete: false})
			return value
		}
	}
	if owner != nil && identity.PageID != "" {
		var page *page
		for _, candidate := range owner.pages.All() {
			if candidate.id == identity.PageID {
				page = candidate
				break
			}
		}
		if page == nil {
			for _, candidate := range owner.workPages {
				if candidate != nil && candidate.id == identity.PageID {
					page = candidate
					break
				}
			}
		}
		if page == nil && workspaceOf(e) != nil && workspaceOf(e).page != nil && workspaceOf(e).page.id == identity.PageID {
			page = workspaceOf(e).page
		}
		return a.operationState(owner, page)
	}
	return a.operationState(owner)
}
