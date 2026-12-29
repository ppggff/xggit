package app

// Cross-feature coordination. Apply guarded page and store changes.

import (
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"path/filepath"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/feature"
	"xggit/internal/feature/discussion"
)

type collaborationRuntime struct {
	cached collaboration.State
	local  discussion.Local
	store  *collaboration.Store
	err    string

	actor           *collaboration.Actor
	statusAllowed   bool
	cliPublication  bool
	cliSourceRef    string
	cliCompositeKey string
}
type collaborationIntent struct {
	change *discussion.Change
	owner  *session
	page   *page
}

func collaborationOf(e *cmdexec.Execution) *collaborationIntent {
	return cmdexec.ValueOf[collaborationIntent](e)
}

func (a *App) loadCollaboration() {
	if prefPath() == "" || a.resume != nil && a.resume.blocked {
		a.collaboration.err = "会话存储不可用"
		return
	}
	if a.collaboration.store != nil {
		return
	}
	a.collaboration.store, a.collaboration.err = nil, ""
	s, e := collaboration.Open(filepath.Dir(prefPath()))
	if e != nil {
		a.collaboration.err = e.Error()
	} else {
		a.collaboration.store = s
	}
}
func (a *App) collaborationSpace(s *session) string {
	if ref, ok := a.catalogRefForSession(s); ok {
		return ref.EntryID
	}
	return ""
}
func (a *App) collaborationOwner(repository, pageID string) (*session, *page, error) {
	return a.discussionWorkspaces().Owner(repository, pageID, (*session).current)
}
func (a *App) beginCollaboration(v *collaborationIntent) (feature.Start, error) {
	start := feature.Start{Target: v.change.Target(), Release: v.change.Release}
	if v.page == nil {
		return start, nil
	}
	binding, err := a.bindingForTask(a.executionForLocation(v.page.repo.Location()))
	if err != nil {
		return feature.Start{}, err
	}
	start.Binding = binding
	start.Guard = a.historyOwnerGuard(v.owner, v.page)
	start.Target.Owner = start.Guard.Owner
	start.Target.Path = a.collaborationSpace(v.owner)
	return start, nil
}

// The store, page and kernel fences must all still identify the source
// captured at admission. Verification always returns to this check.
func (a *App) applyCollaboration(e *cmdexec.Execution) error {
	v := collaborationOf(e)
	if v == nil || a.closing || !v.change.SameStore(a.collaboration.store) {
		return fmt.Errorf("协作执行目标已失效")
	}
	if v.page == nil {
		return a.applyPagelessCollaboration(e, v)
	}
	s, p, err := a.collaborationOwner(a.repositoryCommandKey(v.owner), v.page.ID())
	if err != nil || s != v.owner || p != v.page {
		return fmt.Errorf("协作页面已关闭")
	}
	if check, ok := v.change.Verification(); ok {
		repo := p.repo
		a.taskRepo(p.sourceReadSlot(), repo, check.Task(), func(ctx context.Context) (func(), error) {
			result, err := check.Read(ctx, repo)
			if err != nil {
				return nil, err
			}
			return func() {
				if failed := v.change.Accept(result, p.repo == repo, p.notes, func() discussion.Content { return discussionContent(p) }); failed != nil {
					e.Fail(failed.Code, failed.Message)
					return
				}
				if err := a.applyCollaboration(e); err != nil {
					e.Fail(check.FailureCode(), err.Error())
				}
			}, nil
		})
		return nil
	}
	if err := v.change.CheckView(); err != nil {
		return err
	}
	guard := e.Kernel.Guard
	live := a.liveOpenPageGuard(s, p)
	if !guard.Matches(live) {
		return fmt.Errorf("协作页面已变化，草稿保留")
	}
	before := v.change.Target()
	before.Owner, before.Path = guard.Owner, a.collaborationSpace(s)
	effect, err := v.change.Commit(before)
	if err != nil {
		if local, recovery, pending := v.change.PendingDraft(a.collaboration.local, before); pending {
			_ = e.Kernel.CommitGuard(guard, live, []cmdkernel.Effect{recovery}, func() cmdkernel.StateToken {
				a.collaboration.local = local
				return a.uiStateToken()
			})
		}
		return err
	}
	var applied discussion.Update
	err = e.Kernel.CommitGuard(guard, live, []cmdkernel.Effect{effect}, func() cmdkernel.StateToken {
		applied = v.change.Applied(p.ID(), p.Kind(), p.notes, a.collaboration.local)
		a.discussionWorkspaces().Resumed(s, applied, func(q *page) string { return q.notes.Editing() }, func(q *page) { q.finishEditor("") })
		p.notes, a.collaboration.local = applied.State, applied.Local
		if applied.ShowDetails {
			p.installDetailState(p.info.WithHidden(false))
		}
		a.todoFindSerial = max(a.todoFindSerial, applied.Reveal)
		if applied.Split != 0 {
			layout := a.tabLayouts[p.Kind()]
			layout.PaneSplit = applied.Split
			a.setTabLayout(p.Kind(), layout)
		}
		return a.uiStateToken()
	})
	if err == nil && applied.RecheckLocations {
		a.maintainWorkingCommentLocations(s, p)
	}
	if err == nil && applied.RecheckBranch {
		a.maintainCollaborationIndex(s, p)
	}
	if err == nil && applied.Split != 0 {
		err = a.checkpoint(true)
	}
	if err == nil {
		e.Result.Data = v.change.Data()
	}
	return err
}
func (a *App) submitCollaboration(id string, r collaboration.Request) cmdexec.Result {
	if r.RequestID == "" {
		r.RequestID = collaboration.ID()
	}
	raw, _ := json.Marshal(r)
	return a.invokeRawCommand(id, "button", raw)
}

func (r *collaborationRuntime) snapshot() collaboration.State {
	if r.store == nil {
		return collaboration.State{}
	}
	rev, _, _, _ := r.store.Summary()
	if r.cached.Version == 0 || r.cached.Revision != rev {
		r.cached = r.store.Snapshot()
	}
	return r.cached
}

// Only the admitted CLI command carries these local publication details.
func (a *App) beginTodoPublication(actor *collaboration.Actor, sourceRef, key string) {
	a.collaboration.actor, a.collaboration.cliPublication, a.collaboration.cliSourceRef, a.collaboration.cliCompositeKey = actor, true, sourceRef, key
}
func (a *App) endTodoPublication() {
	a.collaboration.actor, a.collaboration.cliPublication, a.collaboration.cliSourceRef, a.collaboration.cliCompositeKey = nil, false, "", ""
}

// The reader receives just the patch, never the store or its cached maps.
func (a *App) commentSnapshotPatch(s *session, p *page) (string, error) {
	return discussion.SnapshotPatch(a.collaboration.snapshot(), p.notes.Thread(), func() string { return a.collaborationSpace(s) })
}

func (a *App) discussionWorkspaces() discussion.Workspaces[*session, *page] {
	return discussion.Workspaces[*session, *page]{
		Sessions: func() iter.Seq2[int, *session] { return a.sessions.All() },
		Pages:    func(s *session) iter.Seq2[int, *page] { return s.pages.All() },
		Key:      a.repositoryCommandKey, Space: a.collaborationSpace,
		Identity: func(s *session) string { return s.repo.Identity() }, ID: func(p *page) string { return p.ID() },
	}
}
