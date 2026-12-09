package app

import (
	"encoding/json"

	"xggit/internal/automation"
	"xggit/internal/collaboration"
)

type cliUIFindView struct {
	Availability string           `json:"availability"`
	ViewToken    string           `json:"viewToken,omitempty"`
	Page         string           `json:"page,omitempty"`
	Mode         string           `json:"mode,omitempty"`
	Count        int              `json:"matchCount"`
	Index        int              `json:"currentIndex"`
	Target       *cliUIViewTarget `json:"currentTarget,omitempty"`
}

func (a *App) cliUIFindAvailability(s *session, p *page, g collaboration.Grant, registered bool) string {
	switch {
	case g.CLIAccess != collaboration.CLICollaborate || !registered:
		return "collaboration_access_required"
	case !a.foregroundPage(s, p):
		return "view_not_foreground"
	case p.todo == nil && !p.hasCommitTable():
		return "unsupported_page"
	case p.hasCommitTable() && !a.prefs.AutomationContentRead:
		return "content_read_disabled"
	case s.unavailable != nil || p.historyJob.busy || p.restore != nil || p.restoreIdentity != nil ||
		p.loadingSnapshot || a.workspaceModalOpen() || a.commands.panel.open:
		return "view_not_ready"
	}
	if p.todo != nil && p.todo.Branch != "" {
		_, key := a.todoFindProjection(s, p, *p.todo)
		if !p.collaborationIndex.ready || p.collaborationIndex.key != key {
			return "view_not_ready"
		}
	}
	return "available"
}

func (a *App) cliUIFindView(instance string, s *session, p *page, g collaboration.Grant, registered bool) cliUIFindView {
	v := cliUIFindView{Availability: a.cliUIFindAvailability(s, p, g, registered)}
	if v.Availability != "available" {
		return v
	}
	v.Mode, v.Page = "filter", p.id
	base := a.cliViewToken(s, p)
	if p.todo == nil {
		find := *p.activeHistoryFind()
		v.ViewToken = preferenceKey([]any{base, a.automation.ui.findRevision, p.historyListProjection().key, p.historyRevealSerial, p.historyFindRevision, find})
		if find.Enabled {
			v.Mode = "locate"
			v.Index, v.Count = listFindCount(p.historyFindResults().hits, find.Current)
			if v.Index > 0 {
				v.Target = &cliUIViewTarget{Kind: "commit", Commit: find.Current}
			}
		}
		return v
	}
	todo := p.todoListValue()
	projection, indexKey := a.todoFindProjection(s, p, todo)
	v.ViewToken = preferenceKey([]any{base, a.automation.ui.findRevision, a.todoFindSerial, projection.generation, indexKey,
		p.todoFindRevision, todo.Find, todo.Query, todo.Filter, todo.Tag, todo.Branch})
	if todo.Find.Enabled {
		v.Mode = "locate"
		rows, _ := p.todoListRows(projection, todo, indexKey)
		results := p.todoFindResults(projection, rows, todo, indexKey)
		v.Index, v.Count = listFindCount(results.hits, todo.Find.Current)
		if v.Index > 0 {
			row := rows[results.hits[v.Index-1].row]
			obj := (cliTodoScope{}).row(row, a.collaborationSpace(s))
			if obj.number != 0 {
				v.Target = &cliUIViewTarget{Kind: obj.kind, Ref: obj.ref(instance)}
			}
		}
	}
	return v
}

func (a *App) cliListSearchInputPending(s *session, p *page) bool {
	if p.todo == nil {
		return a.historyUI.QueryPending(a.historyScene(s, p))
	}
	mount := a.collaborationInputMount
	return mount.page == p && mount.live(a) && a.collaborationUI.SearchPending(mount.scene)
}

func (a *App) cliUIFind(req automation.Request, r automation.UIRequest, g collaboration.Grant) automation.Response {
	s := a.current()
	if g.CLIAccess != collaboration.CLICollaborate || s == nil || s.current() == nil || !a.cliUIRepository(g, a.collaborationSpace(s)) {
		return automationError("permission_denied")
	}
	p := s.current()
	view := a.cliUIFindView(req.Instance, s, p, g, true)
	if view.Availability != "available" {
		return automationError(view.Availability)
	}
	if view.ViewToken != r.View {
		return automationError("view_changed")
	}
	if a.cliListSearchInputPending(s, p) {
		return automationError("input_in_progress")
	}
	find := r.Find
	if (find.Action == "next" || find.Action == "previous") && view.Mode != "locate" {
		return automationError("locate_disabled")
	}
	command := UICommandRequest{Version: UICommandSchema, Source: "automation"}
	if p.todo == nil {
		command.ID = "history.find"
		args := uiCommandArgs{Repository: a.repositoryCommandKey(s), Page: p.id}
		switch find.Action {
		case "set":
			args.Mode, args.Query = "locate", find.Query
		case "mode":
			args.Mode = find.Mode
		default:
			args.Direction = find.Action
		}
		command.Arguments = commandArguments(args)
	} else {
		command.ID = "collaboration.view"
		args := collaboration.Request{Repository: a.repositoryCommandKey(s), Page: p.id}
		switch find.Action {
		case "set":
			args.Kind, args.Target, args.Title = "find-query", "locate", *find.Query
		case "mode":
			args.Kind, args.Target = "find-mode", find.Mode
		default:
			args.Kind, args.Target = "find-move", find.Action
		}
		command.Arguments, _ = json.Marshal(args)
	}
	if result := a.ExecuteUICommand(command); result.Status != "completed" {
		if result.Error != nil {
			return automationError(result.Error.Code)
		}
		return automationError("execution_failed")
	}
	a.automation.ui.findRevision++
	return automationResponse(a.cliUIFindView(req.Instance, s, p, g, true), true)
}
