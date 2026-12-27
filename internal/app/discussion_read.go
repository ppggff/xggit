package app

// Cross-feature coordination. Bind a Todo or comment to the workspace and revalidate the
// actual discussion before opening it.

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/discussion"
)

func (a *App) prepareDiscussionRead(plan discussion.Plan) (*readLifecycleIntent, error) {
	if plan.Command == "todo.item.open" {
		return a.resolveTodoItemOpen(plan)
	}
	v, err := a.readingOrigin(plan.Command, cmdexec.Address{Repository: plan.Repository, Page: plan.Page})
	if err != nil {
		return nil, err
	}
	v.noteTarget = plan.Target
	switch plan.Command {
	case "todo.open":
		if err := discussion.CheckOpen(a.collaboration.store, a.collaborationSpace(v.owner), plan.Target); err != nil {
			return nil, err
		}
		v.newTodo = plan.Mode == "new"
		v.operation = readValue((*App).applyTodoOpen)
		a.guardPageRead(v, false)
	case "comment.locate":
		if v.origin.restorePending() {
			return nil, fmt.Errorf("请等待读取完成")
		}
		a.guardPageRead(v, false)
		v.commentLocation, err = a.prepareCommentLocation(v.owner, v.origin, v.noteTarget)
		if err != nil {
			return nil, err
		}
		target := v.commentLocation.page
		v.guard, v.location = a.liveOpenPageGuard(v.owner, target), target.repo.Location()
		v.operation = readValue((*App).openCollaborationLocation)
	default:
		return nil, fmt.Errorf("missing formal reading resolver: %s", plan.Command)
	}
	return a.finishReadPreparation(v)
}
func (a *App) applyTodoOpen(v *readLifecycleIntent) error {
	if err := discussion.CheckOpen(a.collaboration.store, a.collaborationSpace(v.owner), v.noteTarget); err != nil {
		return err
	}
	return a.openTodoPage(v.owner, v.origin, v.noteTarget, v.newTodo)
}
