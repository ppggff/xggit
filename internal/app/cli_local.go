package app

// Cross-feature coordination. Resolve local shorthand and snapshot repository access.

import (
	"encoding/json"
	"strings"
	"xggit/internal/automation"
	"xggit/internal/collaboration"
	"xggit/internal/feature/cli"
)

type cliScope struct {
	ID       string
	Revision uint64
	write    bool
	Allows   func(string) bool
}

func (a *App) cliAccess(req automation.Request) (cliScope, *collaboration.CLIAuthorIdentity, error) {
	if !req.Local {
		g, author, err := a.collaboration.store.AuthenticateCLI(req.Grant, req.Author)
		return cliScope{g.ID, g.Revision, g.CLIAccess == collaboration.CLICollaborate, g.Allows}, author, err
	}
	if !a.prefs.AutomationEnabled || a.catalog.Store() == nil {
		return cliScope{}, nil, collaboration.ErrCLIClient
	}
	catalog := a.catalog.Store().Snapshot()
	scope := cliScope{ID: collaboration.LocalCLI, write: true, Allows: func(id string) bool { e, ok := catalog.Entries[id]; return ok && !e.Archived }}
	create := req.Method == "cli.todo.create" || req.Method == "cli.todo.reply" || req.Method == "cli.todo.update"
	author, err := a.collaboration.store.LocalAuthor(create)
	return scope, &author, err
}
func (a *App) cliActorLive(actor collaboration.Actor, repo string, revision uint64, navigationRequired bool) bool {
	if actor.ClientID == collaboration.LocalCLI {
		if a.catalog.Store() == nil || !a.prefs.AutomationEnabled || actor.ID != collaboration.LocalCLI {
			return false
		}
		e, ok := a.catalog.Store().Snapshot().Entries[repo]
		return ok && !e.Archived
	}
	if navigationRequired {
		return a.collaboration.store.CLIAuthorMayNavigate(actor.ClientID, actor.ID, repo, revision)
	}
	return a.collaboration.store.CLIAuthorAllowed(actor.ClientID, actor.ID, repo, revision)
}

// Freeze shorthand before the first asynchronous handoff.
func (a *App) prepareLocalRequest(req *automation.Request) automation.Response {
	if failure := a.cliSourceIdentity(*req); failure.Error != nil {
		return failure
	}
	var value any
	var repo *string
	switch {
	case strings.HasPrefix(req.Method, "cli.todo."):
		r, err := automation.DecodeTodoRequest(*req)
		if err != nil {
			return cli.Error("invalid_arguments")
		}
		for _, field := range []*string{&r.Target, &r.Parent} {
			if !strings.HasPrefix(*field, "xggit://") {
				continue
			}
			ref, err := a.objectDiscussion(*field, req.Instance)
			if err != nil {
				return cli.Failure("invalid_target", err)
			}
			*field = ref
		}
		if r.Repository == "" && (strings.HasPrefix(r.Target, "xggit:") || strings.HasPrefix(r.AtRef, "xggit:")) {
			req.Arguments, _ = json.Marshal(r)
			return automation.Response{}
		}
		value, repo = &r, &r.Repository
	case req.Method == "cli.git.read":
		r, err := automation.DecodeGitRequest(*req)
		if err != nil {
			return cli.Error("invalid_arguments")
		}
		if r.AtRef != "" {
			return automation.Response{}
		}
		value, repo = &r, &r.Repository
	case strings.HasPrefix(req.Method, "cli.ui."):
		r, err := automation.DecodeUIRequest(*req)
		if err != nil {
			return cli.Error("invalid_arguments")
		}
		if r.View == "" && (req.Method == "cli.ui.show" || req.Method == "cli.ui.mark.set" || req.Method == "cli.ui.find") {
			s := a.current()
			if s == nil || s.current() == nil {
				return cli.Error("no_active_repo")
			}
			if r.Find != nil {
				g, _, err := a.cliAccess(*req)
				if err != nil {
					return cli.Error("access_disabled")
				}
				r.View = a.cliFindGuard(s, s.current(), g, true).token
			} else {
				r.View = a.cliViewToken(s, s.current())
			}
			req.Arguments, _ = json.Marshal(r)
		}
		return automation.Response{}
	default:
		return cli.Error("invalid_arguments")
	}
	target, err := a.objectRepo(*repo)
	if err != nil {
		return cli.Failure("repository_unavailable", err)
	}
	*repo = target.ID
	req.Arguments, _ = json.Marshal(value)
	return automation.Response{}
}
