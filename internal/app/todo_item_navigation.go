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
	source, err := args.ResolveItem(a.collaboration.store, err == nil && a.foregroundPage(s, p), func() string { return p.todoListValue().Selected }, a.workspaceModalOpen, func() string { return a.collaborationSpace(s) })
	if err != nil {
		return nil, err
	}
	plan, failure := a.cliSources().LocalItem(source.Space, a.cliViewToken(s, p), source.State, source.Todo, source.Item)
	if failure != nil {
		return nil, &feature.Rejection{Code: failure.Code, Message: failure.Message}
	}
	return a.prepareShowIntent("todo.item.open", s, p, plan)
}

func (a *App) todoItemDestinationCurrent(repo, id, item string, revision uint64, source bool, entry, comment string) bool {
	state := a.collaboration.store.Published(map[string]bool{repo: true})
	return discussion.ItemCurrent(state, id, item, revision, source, entry, comment)
}
