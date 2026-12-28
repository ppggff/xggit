package app

// Cross-feature coordination. Bind Todo references to workspace or CLI navigation.

import (
	"xggit/internal/feature/cli"
	"xggit/internal/feature/discussion"

	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/feature"
	"xggit/internal/pagekind"
)

func (a *App) resolveTodoItemOpen(args discussion.Plan) (*readLifecycleIntent, error) {
	s, p, err := a.commandOwnerPageByID(cmdexec.Address{Repository: args.Repository, Page: args.Page}, func(p *page) bool { return p.kind == pagekind.Todo })
	if err != nil || !a.foregroundPage(s, p) || p.todoListValue().Selected != args.Source || a.workspaceModalOpen() || a.collaboration.store == nil {
		return nil, &feature.Rejection{Code: "view_changed", Message: "原组合事项已离开前台"}
	}
	space := a.collaborationSpace(s)
	state := a.collaboration.store.Published(map[string]bool{space: true})
	todo := state.Todos[args.Source]
	item, err := discussion.Item(todo, args.Revision, args.Target)
	if err != nil {
		return nil, err
	}
	plan := &cliShowAdmission{local: true, repo: space, originalView: a.cliViewToken(s, p)}
	if err := a.prepareTodoItemDestination(plan, state, todo, item, true); err != nil {
		return nil, &feature.Rejection{Code: err.Code, Message: err.Message}
	}
	return a.prepareShowIntent("todo.item.open", s, p, plan)
}

func (a *App) prepareTodoItemDestination(plan *cliShowAdmission, state collaboration.State, todo collaboration.Todo, item collaboration.TodoItem, contentRead bool) *automation.Error {
	target := collaboration.DescribeTodoItem(state, todo.Space, item)
	if !target.Available {
		return cli.TodoError("target_unavailable", "源条目不可用")
	}
	plan.todoID, plan.itemID, plan.todoRevision = todo.ID, item.ID, todo.Revision
	if item.Kind != "git" {
		plan.todoEntry, plan.todoComment = target.Entry, target.Comment
		return nil
	}
	if !contentRead {
		return cli.TodoError("permission_denied", "需开启正文权限")
	}
	binding, err := a.cliSources().Default(todo.Space)
	if err != nil {
		return cli.TodoError("repository_unavailable", err.Error())
	}
	if binding.Identity != item.Source.Identity {
		return cli.TodoError("source_changed", "仓库来源已变化")
	}
	plan.binding, plan.source, plan.target = binding, true, cli.SavedTodoTarget(item.Source)
	return nil
}

func (a *App) todoItemDestinationCurrent(plan *cliShowAdmission) bool {
	if plan.todoID == "" {
		return true
	}
	state := a.collaboration.store.Published(map[string]bool{plan.repo: true})
	return discussion.ItemCurrent(state, plan.todoID, plan.itemID, plan.todoRevision, plan.source, plan.todoEntry, plan.todoComment)
}
