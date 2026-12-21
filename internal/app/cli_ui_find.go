package app

import (
	"encoding/json"
	"fmt"

	"xggit/internal/automation"
	"xggit/internal/collaboration"
)

type cliUIFindView struct {
	Scope        string           `json:"scope,omitempty"`
	LocateStatus string           `json:"locateStatus,omitempty"`
	Status       string           `json:"status,omitempty"`
	Background   objectData       `json:"background,omitempty"`
	Window       *UIHistoryWindow `json:"window,omitempty"`
	CanRetry     bool             `json:"canRetry,omitempty"`
	Error        string           `json:"error,omitempty"`

	Incomplete   bool             `json:"incomplete,omitempty"`
	Availability string           `json:"availability"`
	ViewToken    string           `json:"viewToken,omitempty"`
	Page         string           `json:"page,omitempty"`
	Mode         string           `json:"mode,omitempty"`
	Count        int              `json:"matchCount"`
	Index        int              `json:"currentIndex"`
	Target       *cliUIViewTarget `json:"currentTarget,omitempty"`
}

func (a *App) cliUIFindAvailability(s *session, p *page, g cliScope, registered bool) string {
	switch {
	case !g.write || !registered:
		return "collaboration_access_required"
	case !a.foregroundPage(s, p):
		return "view_not_foreground"
	case p.todo == nil && !p.hasCommitTable():
		return "unsupported_page"
	case p.hasCommitTable() && !a.prefs.AutomationContentRead:
		return "content_read_disabled"
	case s.unavailable != nil || p.historyJob.busy && !p.filterRunning || p.restore != nil || p.restoreIdentity != nil ||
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

func (a *App) cliUIFindView(instance string, s *session, p *page, g cliScope, registered bool) cliUIFindView {
	v := cliUIFindView{Availability: a.cliUIFindAvailability(s, p, g, registered)}
	if v.Availability != "available" {
		return v
	}
	v.Mode, v.Page = "filter", p.id
	base := a.cliViewToken(s, p)
	if p.todo == nil {
		find := *p.activeHistoryFind()
		v.ViewToken = preferenceKey([]any{base, a.automation.ui.findRevision, p.historyListProjection().key, p.historyRevealSerial, p.historyFindRevision, find, historyInputFact(historyInputSnapshot(p)), p.enrich.version})
		if find.Enabled {
			v.Mode = "locate"
			if !p.hasComparisonTable() {
				l := p.historyLocate()
				v.Status, v.Incomplete, v.CanRetry = l.status, l.incomplete(), l.action == "retry"
			}
			v.Index, v.Count = p.historyFindResults().position(find.Current)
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

func (a *App) cliUIFind(req automation.Request, r automation.UIRequest, g cliScope) automation.Response {
	s := a.current()
	if !g.write || s == nil || s.current() == nil || !a.cliUIRepository(g, a.collaborationSpace(s)) {
		return automationError("permission_denied")
	}
	p := s.current()
	view := a.cliUIFindView(req.Instance, s, p, g, true)
	if !hasHistory(p) || p.hasComparisonTable() || p.todo != nil {
		if r.Find.Scope != "" || r.Find.Expr != nil || r.Find.Action != "set" && r.Find.Action != "mode" && r.Find.Action != "next" && r.Find.Action != "previous" {
			return automationError("unsupported_page")
		}
	}
	if p.historyJob.busy && !(r.Find.Scope == "filter" && r.Find.Action == "cancel") {
		return automationError("view_not_ready")
	}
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
	if (p.todo != nil || p.hasComparisonTable()) && (find.Action == "next" || find.Action == "previous") && view.Mode != "locate" {
		return automationError("locate_disabled")
	}
	command := UICommandRequest{Version: UICommandSchema, Source: "automation"}
	if p.todo == nil && !p.hasComparisonTable() {
		id, args, err := a.cliHistoryCommand(s, p, find)
		if err != nil {
			return cliFailure("invalid_arguments", err)
		}
		if args.Direction != "" && req.WaitMillis > 0 {
			args.Mode = "step"
		}
		command.ID, command.Arguments = id, commandArguments(args)
	} else if p.todo == nil {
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
	if result := a.ExecuteUICommand(command); result.Status != "completed" && result.Status != "accepted" {
		if result.Error != nil {
			return cliFailure(result.Error.Code, fmt.Errorf("%s", result.Error.Message))
		}
		return automationError("execution_failed")
	}
	a.automation.ui.findRevision++
	a.automation.ui.search = cliSearchReceipt{}
	if req.Local && r.Operation != "" && hasHistory(p) && !p.hasComparisonTable() {
		a.automation.ui.search = cliSearchReceipt{operation: r.Operation, page: p.commandInstance, intent: p.historyFindIntent, focus: a.navigationFocus(), action: find.Action, scope: find.Scope}
	}
	return a.cliSearchResponse(req, s, p, g, find)
}

func (a *App) cliSearchResponse(req automation.Request, s *session, p *page, g cliScope, r *automation.UIFindRequest) automation.Response {
	v := a.cliUIFindView(req.Instance, s, p, g, true)
	if v.Availability != "available" {
		return automationError(v.Availability)
	}
	if p.todo != nil || p.hasComparisonTable() {
		return automationResponse(v, true)
	}
	// The lightweight view describes locate. A response for a different
	// scope must only offer that scope's own retry action.
	v.CanRetry = false
	switch {
	case r.Scope == "background":
		v.Scope = "background"
		v.Background = cliBackground(s, p)
		return automationResponse(v, true)
	case r.Scope == "filter" || r.Action == "convert":
		if v.Mode == "locate" {
			v.LocateStatus = v.Status
		}
		v.Status = cliFilterStatus(p)
		// Mode describes the foreground editor. Scope describes the count.
		v.Scope, v.Index, v.Target = "filter", 0, nil
		// Replacing the list invalidates the locate scan. Wait for its final
		// revision before handing a guarded client the next view token.
		if v.Status == "complete" && v.LocateStatus == "running" {
			v.Status = "running"
		}
		v.Window = historyWindow(p)
		v.Count = -1
		if v.Status == "complete" && v.Window.TotalKnown {
			v.Count = v.Window.Total
		}
		if f := p.failedQuery; f != nil && f.Kind == "history" {
			v.CanRetry = retryQueryDisabled(p) == ""
			if f.Status != "interrupted" {
				v.Error = f.Error
			}
		}
		v.Incomplete = v.Status != "complete"
	default:
		v.Scope = "locate"
		l := p.historyLocate()
		v.Status, v.Error, v.CanRetry, v.Incomplete = l.status, l.failure, l.action == "retry", l.incomplete()
	}
	return automationResponse(v, v.Status != "running")
}

// Keep only the latest accepted history operation. Never retain the input,
// page pointer or Git data. A timeout or lost reply can only read this result.
type cliSearchReceipt struct {
	operation, action, scope string
	page, intent             uint64
	focus                    navigationFocus
}

func (a *App) cliUIFindResult(req automation.Request, id string, g cliScope) automation.Response {
	original := a.automation.ui.search
	if !req.Local || !g.write || id == "" || id != original.operation {
		return automationError("view_changed")
	}
	s := a.current()
	if s == nil || s.current() == nil || !a.cliUIRepository(g, a.collaborationSpace(s)) {
		return automationError("permission_denied")
	}
	p := s.current()
	if original.page != p.commandInstance || original.intent != p.historyFindIntent ||
		original.focus != a.navigationFocus() || !hasHistory(p) || p.hasComparisonTable() {
		return automationError("view_changed")
	}
	return a.cliSearchResponse(req, s, p, g, &automation.UIFindRequest{Action: original.action, Scope: original.scope})
}
