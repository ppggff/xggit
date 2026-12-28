package app

// Cross-feature coordination. Bind Todo references to workspace or CLI navigation.

import (
	"xggit/internal/feature/discussion"

	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/pagekind"
)

func (a *App) resolveTodoItemOpen(args discussion.Plan) (*readLifecycleIntent, error) {
	s, p, err := a.commandOwnerPageByID(cmdexec.Address{Repository: args.Repository, Page: args.Page}, func(p *page) bool { return p.Kind() == pagekind.Todo })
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
	plan, failure := a.cliSources().LocalItem(space, a.cliViewToken(s, p), state, todo, item)
	if failure != nil {
		return nil, &feature.Rejection{Code: failure.Code, Message: failure.Message}
	}
	return a.prepareShowIntent("todo.item.open", s, p, plan)
}

func (a *App) todoItemDestinationCurrent(repo, id, item string, revision uint64, source bool, entry, comment string) bool {
	state := a.collaboration.store.Published(map[string]bool{repo: true})
	return discussion.ItemCurrent(state, id, item, revision, source, entry, comment)
}
