package app

// Cross-feature coordination. Bind a Todo or comment to the workspace and revalidate the
// actual discussion before opening it.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/feature/discussion"
)

func (a *App) prepareDiscussionRead(plan discussion.Plan) (*readLifecycleIntent, error) {
	if plan.VisitKind() == discussion.VisitItem {
		return a.resolveTodoItemOpen(plan)
	}
	v, err := a.readingOrigin(plan.Command, cmdexec.Address{Repository: plan.Repository, Page: plan.Page})
	if err != nil {
		return nil, err
	}
	v.noteTarget = plan.Target
	visit, err := plan.Visit(a.collaboration.store, func() string { return a.collaborationSpace(v.owner) }, v.origin.restorePending)
	if err != nil {
		return nil, err
	}
	a.guardPageRead(v, false)
	if visit.LocateComment {
		v.commentLocation, err = a.prepareCommentLocation(v.owner, v.origin, v.noteTarget)
		if err != nil {
			return nil, err
		}
		target := v.commentLocation.page
		v.guard, v.location = a.liveOpenPageGuard(v.owner, target), target.repo.Location()
		v.operation = readValue((*App).openCollaborationLocation)
	} else {
		v.newTodo = visit.NewTodo
		v.operation = readValue((*App).applyTodoOpen)
	}
	return a.finishReadPreparation(v)
}
func (a *App) applyTodoOpen(v *readLifecycleIntent) error {
	if err := discussion.CheckOpen(a.collaboration.store, a.collaborationSpace(v.owner), v.noteTarget); err != nil {
		return err
	}
	return a.openTodoPage(v.owner, v.origin, v.noteTarget, v.newTodo)
}
