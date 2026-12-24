package app

import (
	"fmt"
	"slices"
	"strconv"

	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/collaborationview"
	"xggit/internal/feature"
	"xggit/internal/pagekind"
)

func (a *App) resolveTodoItemOpen(args cmdexec.Args) (*readLifecycleIntent, error) {
	s, p, err := a.commandOwnerPageByID(args, func(p *page) bool { return p.kind == pagekind.Todo })
	if err != nil || !a.foregroundPage(s, p) || p.todoListValue().Selected != args.Source || a.workspaceModalOpen() || a.collaboration.store == nil {
		return nil, &feature.Rejection{Code: "view_changed", Message: "原组合事项已离开前台"}
	}
	space := a.collaborationSpace(s)
	state := a.collaboration.store.Published(map[string]bool{space: true})
	todo := state.Todos[args.Source]
	revision, _ := strconv.ParseUint(args.Revision, 10, 64)
	index := slices.IndexFunc(todo.Items, func(item collaboration.TodoItem) bool { return item.ID == args.Target })
	if todo.Revision != revision || index < 0 {
		return nil, &feature.Rejection{Code: "revision_conflict", Message: "事项引用已变化，请重新选择"}
	}
	plan := &cliShowAdmission{local: true, repo: space, originalView: a.cliViewToken(s, p)}
	if err := a.prepareTodoItemDestination(plan, state, todo, todo.Items[index], true); err != nil {
		return nil, &feature.Rejection{Code: err.Code, Message: err.Message}
	}
	return a.prepareShowIntent("todo.item.open", s, p, plan)
}

func (a *App) prepareTodoItemDestination(plan *cliShowAdmission, state collaboration.State, todo collaboration.Todo, item collaboration.TodoItem, contentRead bool) *automation.Error {
	target := collaboration.DescribeTodoItem(state, todo.Space, item)
	if !target.Available {
		return cliTodoError("target_unavailable", "源条目不可用")
	}
	plan.todoID, plan.itemID, plan.todoRevision = todo.ID, item.ID, todo.Revision
	if item.Kind != "git" {
		plan.todoEntry, plan.todoComment = target.Entry, target.Comment
		return nil
	}
	if !contentRead {
		return cliTodoError("permission_denied", "需开启正文权限")
	}
	binding, err := a.cliSourceBinding(todo.Space)
	if err != nil {
		return cliTodoError("repository_unavailable", err.Error())
	}
	if binding.identity != item.Source.Identity {
		return cliTodoError("source_changed", "仓库来源已变化")
	}
	plan.binding, plan.source, plan.target = binding, true, savedTodoTarget(item.Source)
	return nil
}

func (a *App) todoItemDestinationCurrent(plan *cliShowAdmission) bool {
	if plan.todoID == "" {
		return true
	}
	state := a.collaboration.store.Published(map[string]bool{plan.repo: true})
	todo := state.Todos[plan.todoID]
	return todo.ID != "" && todo.Revision == plan.todoRevision && slices.ContainsFunc(todo.Items, func(item collaboration.TodoItem) bool {
		if item.ID != plan.itemID {
			return false
		}
		target := collaboration.DescribeTodoItem(state, plan.repo, item)
		return target.Available && (plan.source || target.Entry == plan.todoEntry && target.Comment == plan.todoComment)
	})
}

func todoReferenceValues(state collaboration.State, todo collaboration.Todo) []collaborationview.TodoReference {
	var out []collaborationview.TodoReference
	for _, item := range todo.Items {
		target := collaboration.DescribeTodoItem(state, todo.Space, item)
		row := collaborationview.TodoReference{ID: item.ID, Number: item.PublicNumber, Title: target.Title, TargetNumber: target.Number,
			Note: item.Note, SourceMark: item.SourceMark, Excerpt: item.Excerpt}
		if !target.Available {
			row.Status = "unavailable"
		} else if item.Kind == "git" {
			q := item.Source
			start, end := q.Anchor.Line, q.Anchor.EndLine
			if start == 0 {
				start, end = q.Start, q.End
			}
			if start > 0 {
				row.Title += fmt.Sprintf(" · L%d", start)
				if end > start {
					row.Title += fmt.Sprintf("–%d", end)
				}
			}
			if q.Scope != "" || q.Anchor.Worktree != "" || q.Version == "worktree" || q.Version == "index" {
				row.Status = "needs_check"
			}
		}
		out = append(out, row)
	}
	return out
}
