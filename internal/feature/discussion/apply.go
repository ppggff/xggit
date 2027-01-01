package discussion

import (
	"fmt"
	"strconv"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/pagekind"
)

const (
	AppliedEffect = "collaboration.applied"
	unsavedEffect = "collaboration.draft.unsaved"
)

func (v *Change) Release() {
	v.before, v.next, v.secret = collaboration.State{}, collaboration.State{}, ""
}
func (v *Change) SameStore(s *collaboration.Store) bool { return s == v.store }
func (v *Change) Target() cmdkernel.Target {
	return cmdkernel.Target{Path: v.request.Repository, Revision: strconv.FormatUint(v.before.Revision, 10)}
}
func (v *Change) Data() any {
	if v.data != nil {
		return v.data
	}
	return v.result
}

// Scope reports the extent of the private candidate without exporting its
// contents or the stored client records.
type Scope struct {
	Prepared, Changed                 bool
	Todos, Drafts, Comments, Receipts int
}

func (v *Change) Scope() Scope {
	return Scope{v.next.Version != 0, v.changed, len(v.before.Todos), len(v.before.Drafts), len(v.before.Comments), len(v.before.Receipts)}
}

func (v *Change) verifyPublish() (collaboration.Anchor, bool) {
	return v.request.Anchor, v.id == "thread.create" && v.request.Anchor.Worktree != "" && !v.verified && !v.recovered
}
func (v *Change) verifiedPublish(current Content, scopeOnly bool) bool {
	expected := v.request.Anchor
	actual := current.Anchor
	if expected.Kind == "line" {
		var err error
		actual, err = current.Line(expected.Side, expected.Line, expected.EndLine)
		if err != nil {
			return false
		}
	}
	if !SameAnchor(actual, expected) {
		return false
	}
	if scopeOnly && v.changed {
		thread := v.next.Threads[v.result.ID]
		thread.Anchor.ScopeOnly = true
		v.next.Threads[thread.ID] = thread
	}
	v.verified = true
	return true
}
func (v *Change) verifyDelete() (string, collaboration.Anchor, bool) {
	if v.id != "thread.delete" || v.verified {
		return "", collaboration.Anchor{}, false
	}
	id := v.request.Target
	anchor := v.before.Threads[id].Anchor
	return id, anchor, anchor.Worktree != ""
}
func (v *Change) verifiedDelete(current State, status string) bool {
	v.verified = status == "history" && current.HistoryConfirm() == v.request.Target && current.HistoryConfirmRevision() == v.request.ExpectedRevision
	return v.verified
}
func (v *Change) CheckView() error {
	if v.id == "collaboration.view" && !v.changed {
		if revision, _, _, _ := v.store.Summary(); revision != v.before.Revision {
			return fmt.Errorf("协作记录已变化，请重试")
		}
	}
	return nil
}

// Commit writes only a candidate prepared against the recorded revision.
// The live page guard has already been checked on the UI thread.
func (v *Change) Commit(before cmdkernel.Target) (cmdkernel.Effect, error) {
	effect := cmdkernel.Effect{Kind: AppliedEffect, Before: before, After: before}
	if v.changed {
		if err := v.store.Commit(v.before.Revision, v.next); err != nil {
			return cmdkernel.Effect{}, err
		}
		effect.After.Revision = strconv.FormatUint(v.before.Revision+1, 10)
		effect.After.ObjectIDs = []string{v.result.ID}
	}
	return effect, nil
}
func (v *Change) unsaved(local Local) (Local, bool) {
	if v.id != "collaboration.draft" {
		return local, false
	}
	return local.WithPending(v.next.Drafts[v.request.DraftID]), true
}

type Update struct {
	State                           State
	Local                           Local
	PreviousPage, PreviousEditor    string
	ShowDetails                     bool
	Reveal                          uint64
	Split                           float32
	RecheckLocations, RecheckBranch bool
}

func (v *Change) Applied(page string, kind pagekind.Kind, state State, local Local) Update {
	r, id := v.request, v.id
	update := Update{}
	if id == "thread.delete" {
		view := state.View()
		view.HistoryConfirm, view.HistoryConfirmRevision = "", 0
		if view.HistoryThread == r.Target {
			view.HistoryThread = ""
		}
		state = state.WithView(view)
	}
	if id == "collaboration.view" && r.Kind == "resume" {
		old, ok := v.before.Drafts[r.Target]
		if pending, exists := local.Pending(r.Target); exists {
			old, ok = pending, true
		}
		if ok && old.Page != page {
			update.PreviousPage, update.PreviousEditor = old.Page, old.Kind
		}
		local = local.WithoutPending(r.Target)
	}
	if r.DraftID != "" && (v.changed || id == "collaboration.draft.discard") {
		local = local.WithoutPending(r.DraftID)
	}
	if v.view != nil {
		state = state.WithView(*v.view)
		update.ShowDetails = kind == pagekind.Todo && id == "collaboration.view" && (r.Kind == "new" || r.Kind == "edit" || r.Kind == "resume") && v.view.Editing != ""
		update.Reveal = v.view.FindReveal
		if id == "collaboration.view" && r.Kind == "split" {
			update.Split = v.view.Split
		}
	}
	if id == "collaboration.revoke" {
		local = local.Revoked()
	}
	if v.local && v.changed && r.DraftID == page+"/"+state.Editing() {
		switch id {
		case "todo.create", "todo.update", "todo.create-from-thread":
			if state.Editing() != "" {
				state = state.Finished(v.result.ID)
			}
		case "thread.create", "comment.reply", "comment.edit", "collaboration.draft.discard":
			state = state.Finished("")
		}
	}
	if v.secret != "" {
		local = local.Issued(v.result.ID, v.secret)
	}
	update.State, update.Local = state, local
	update.RecheckLocations = id == "collaboration.view" && (r.Kind == "toggle" || r.Kind == "history-toggle")
	update.RecheckBranch = id == "collaboration.view" && r.Kind == "branch"
	return update
}

type ManagementUpdate struct {
	Management              Management
	Local                   Local
	DiscardSpace, DiscardID string
}

func (v *Change) AppliedWithoutPage(m Management, local Local) ManagementUpdate {
	update := ManagementUpdate{}
	switch v.id {
	case "collaboration.management":
		if v.managementSection == "drafts" {
			m = m.WithSpace(v.request.Target)
		} else {
			m = m.WithClient(v.request.Target)
		}
	case "collaboration.client":
		if v.request.Kind == "create" {
			m = m.WithClient(v.result.ID)
			local = local.Issued(v.result.ID, v.secret)
		} else if (v.request.Kind == "delete" || v.request.Kind == "disable") && local.Client() == v.result.ID {
			local = local.Issued("", "")
		}
	case "collaboration.draft.discard":
		update.DiscardID, update.DiscardSpace = v.request.DraftID, v.request.Repository
		local = local.WithoutPending(update.DiscardID)
	}
	update.Management, update.Local = m, local
	return update
}

// Only these page-bound commands can start a verification or a refreshed
// branch / working-tree index. Other writes have no background lane.
func (v *Change) CanRead() bool {
	return v.id == "thread.create" || v.id == "thread.delete" || v.id == "collaboration.view"
}

// PendingDraft describes the local recovery effect when the store rejected
// a draft. The host still has to win its original page guard to install it.
func (v *Change) PendingDraft(local Local, before cmdkernel.Target) (Local, cmdkernel.Effect, bool) {
	next, pending := v.unsaved(local)
	if !pending {
		return local, cmdkernel.Effect{}, false
	}
	return next, cmdkernel.Effect{Kind: unsavedEffect, Before: before, After: before}, true
}
