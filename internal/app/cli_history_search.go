// Cross-feature coordination. Observe history searches and submit the same navigation commands.
package app

import (
	"fmt"
	"strconv"
	"time"
	"xggit/internal/feature/cli"

	"xggit/internal/automation"
	"xggit/internal/cmdexec"
)

func cliBackground(s *session, p *page) cli.Data {
	b := &p.enrich
	out := cli.Data{"status": "idle", "paused": s.suspension.Paused()}
	if p.historyFilter().reading || !b.state.Current(p.historyIndex) {
		return out
	}
	out["loaded"], out["total"], out["hidden"], out["attempt"] = b.state.Progress().Done, b.state.Progress().Total, b.state.Hidden(), b.state.Progress().Attempt
	if b.state.Progress().Complete {
		out["status"], out["loaded"] = "complete", b.state.Progress().Total
		return out
	}
	_, _, action := b.status(s, time.Now())
	if action != "" {
		out["action"] = action
	}
	switch action {
	case "resume":
		out["status"] = "paused"
	case "pause":
		out["status"] = "running"
	case "retry":
		out["status"], out["error"] = "failed", b.state.Progress().Failure
		if !b.state.Progress().Retry.IsZero() {
			out["status"], out["retryAt"] = "retrying", b.state.Progress().Retry
		}
	}
	return out
}
func cliHistorySearch(s *session, p *page, view cliUIFindView) cli.Data {
	filter := cli.FilterDescription(p.timeline.Query())
	state := p.historyFilter()
	cli.Progress(filter, state.status, p.filterProgress)
	if state.action == "cancel" {
		filter["canCancel"] = true
	}
	w := historyWindow(p)
	filter["window"] = w
	if filter["complete"] == true && w.TotalKnown {
		filter["matchCount"] = w.Total
	}
	if r := p.requestedQuery; r != nil && r.Kind == "history" && r.Status != "applied" {
		filter["requested"] = cli.FilterDescription(r.Query)
	}
	if f := state.failure; f != nil {
		filter["canRetry"] = state.action == "retry"
		if state.status == "failed" {
			filter["error"] = f.Error
		}
	}
	l := p.historyLocate()
	locate := cli.Terms(l.terms)
	cli.Progress(locate, l.status, l.progress)
	if l.action == "retry" {
		locate["canRetry"] = true
	}
	if l.status == "failed" || l.status == "canceled" {
		locate["error"] = l.failure
	}
	if l.status == "invalid" {
		locate["error"] = l.draftErr.Error()
	}
	if view.Availability == "available" {
		locate["matchCount"], locate["currentIndex"], locate["currentTarget"] = view.Count, view.Index, view.Target
	} else {
		view.Mode = "filter"
		if p.timeline.Find().Enabled {
			view.Mode = "locate"
		}
	}
	return cli.Data{"availability": view.Availability, "mode": view.Mode, "viewToken": view.ViewToken, "filter": filter, "locate": locate, "background": cliBackground(s, p)}
}

func (a *App) cliHistoryCommand(s *session, p *page, r *automation.UIFindRequest) (string, cmdexec.Args, error) {
	args := cmdexec.Args{Repository: a.repositoryCommandKey(s), Page: p.id}
	if r.Scope == "background" {
		args.Mode, args.Generation = r.Action, strconv.FormatUint(p.enrich.state.Progress().Generation, 10)
		return "history.background", args, nil
	}
	id := "history.find"
	filter := r.Scope == "filter"
	if filter {
		id = "history.search"
	}
	switch r.Action {
	case "mode":
		args.Mode = r.Mode
	case "next", "previous":
		args.Direction = r.Action
	case "convert":
		id, args.Mode = "history.search", "convert"
	case "cancel", "retry":
		if filter {
			if r.Action == "cancel" {
				if p.historyFilter().action != "cancel" {
					return "", args, fmt.Errorf("没有进行中的筛选")
				}
				return "task.cancel", a.cancelArguments(p.jobRefs(s)[pageHistorySlot]), nil
			}
			return "page.query.retry", args, nil
		}
		args.Mode = r.Action
	case "clear":
		if filter {
			return "history.filters.clear", args, nil
		}
		args.Mode = "clear"
	case "set":
		if r.Query != nil {
			args.Mode, args.Query = "set", r.Query
			break
		}
		args.Mode, args.Query = "expression", r.Expr
		if filter {
			args.Mode = "set"
		}
	default:
		// Indices are relative to the effective terms returned by ui state.
		// Only the formal command resolves them against its admitted page.
		args.Scope, args.Mode, args.Target = "effective", r.Action, r.Target
		args.Query, args.Join = r.Expr, r.Join
		if args.Mode == "add" {
			args.Mode = "append"
		}
	}
	return id, args, nil
}
