package app

import (
	"fmt"
	"strconv"
	"time"

	"xggit/internal/automation"
	"xggit/internal/gitread"
)

// Public indices refer to the effective terms, including a valid live locate
// query. The wire format for stored queries is deliberately private.
func cliTerms(ts []gitread.HistoryTerm) objectData {
	terms, groups := []objectData{}, []objectData{}
	for i, t := range ts {
		v := objectData{"index": i, "field": historyAlias(t.Kind), "text": t.Text, "regexp": t.Regexp, "exclude": t.Exclude}
		if i != 0 {
			v["join"] = "and"
			if t.Or {
				v["join"] = "or"
			}
		}
		terms = append(terms, v)
	}
	for _, g := range termGroups(ts) {
		groups = append(groups, objectData{"target": g.target(), "first": g.first, "last": g.last, "depth": g.depth, "exclude": g.negative})
	}
	return objectData{"expression": formatExpression(ts), "terms": terms, "groups": groups}
}
func cliFilterDescription(q gitread.Query) objectData {
	out := cliTerms(q.Terms())
	out["text"] = q.Text
	if q.Kind == gitread.ExpressionKind {
		out["text"] = out["expression"]
	}
	out["filters"], out["path"], out["since"], out["until"] = q.Filters, q.Path, q.Since, q.Until
	return out
}
func cliFilterStatus(p *page) string {
	if p.historyJob.busy {
		return "running"
	}
	if v := p.failedQuery; v != nil && v.Kind == "history" {
		if v.Status == "interrupted" {
			return "canceled"
		}
		return "failed"
	}
	return "complete"
}
func cliScanError(p *page) string {
	if p.scan.failure != "" {
		return p.scan.failure
	}
	return p.scan.task.err
}
func cliLocateStatus(p *page) string {
	f := p.historyFind
	if !f.Enabled {
		return "inactive"
	}
	if expressionDraft(f.Kind, f.Query, f.Regexp) && f.Editing == "" {
		base, _ := gitread.DecodeTerms(f.Pinned)
		if _, err := parseHistoryExpression(f.Query, base); err != nil {
			return "invalid"
		}
	}
	key := gitread.EncodeTerms(findTerms(f))
	if key == "" {
		return "complete"
	}
	switch {
	case p.scan.canceledFor(key):
		return "canceled"
	case !p.scanMatches(key):
		return "running"
	case p.scan.failure != "" || p.scan.task.err != "":
		return "failed"
	case !p.scan.ready || p.scan.task.busy || p.scan.pending != "" || p.scan.step != "":
		return "running"
	}
	return "complete"
}
func cliProgress(out objectData, status string, progress *gitread.HistoryProgress) {
	out["status"], out["complete"] = status, status == "complete"
	if status == "running" {
		if done, total := progress.Counts(); total > 0 {
			out["termsDone"], out["termsTotal"] = done, total
		}
	}
}
func cliBackground(s *session, p *page) objectData {
	b := &p.enrich
	out := objectData{"status": "idle", "paused": s.enrichmentPaused}
	if b.index != p.historyIndex {
		return out
	}
	out["loaded"], out["total"], out["hidden"], out["attempt"] = b.done, b.total, b.hidden, b.attempt
	if b.complete {
		out["status"], out["loaded"] = "complete", b.total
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
		out["status"], out["error"] = "failed", b.failure
		if !b.retry.IsZero() {
			out["status"], out["retryAt"] = "retrying", b.retry
		}
	}
	return out
}
func cliHistorySearch(s *session, p *page, view cliUIFindView) objectData {
	filter := cliFilterDescription(p.query)
	cliProgress(filter, cliFilterStatus(p), p.filterProgress)
	w := historyWindow(p)
	filter["window"] = w
	if filter["complete"] == true && w.TotalKnown {
		filter["matchCount"] = w.Total
	}
	if r := p.requestedQuery; r != nil && r.Kind == "history" && r.Status != "applied" {
		filter["requested"] = cliFilterDescription(r.Query)
	}
	if f := p.failedQuery; f != nil && f.Kind == "history" {
		filter["canRetry"] = retryQueryDisabled(p) == ""
		if f.Status != "interrupted" {
			filter["error"] = f.Error
		}
	}
	locate := cliTerms(findTerms(p.historyFind))
	status := cliLocateStatus(p)
	cliProgress(locate, status, p.scan.progress)
	if status == "failed" || status == "canceled" {
		locate["error"], locate["canRetry"] = cliScanError(p), true
	}
	if status == "invalid" {
		locate["error"] = historySearchState(s, p).SyntaxHint
	}
	if view.Availability == "available" {
		locate["matchCount"], locate["currentIndex"], locate["currentTarget"] = view.Count, view.Index, view.Target
	} else {
		view.Mode = "filter"
		if p.historyFind.Enabled {
			view.Mode = "locate"
		}
	}
	return objectData{"availability": view.Availability, "mode": view.Mode, "viewToken": view.ViewToken, "filter": filter, "locate": locate, "background": cliBackground(s, p)}
}

// Reuse the editor's term operations. Submitting the resulting expression
// once keeps a multi-term append atomic, even when either side contains OR.
func cliEditTerms(ts []gitread.HistoryTerm, r *automation.UIFindRequest) ([]gitread.HistoryTerm, error) {
	switch r.Action {
	case "add":
		extra, err := parseHistoryExpression(*r.Expr, nil)
		if err != nil {
			return nil, err
		}
		if len(ts) > 0 {
			if r.Join != "or" {
				for _, side := range [][]gitread.HistoryTerm{ts, extra} {
					if err := groupDisjunction(side); err != nil {
						return nil, err
					}
				}
			}
			extra[0].Or = r.Join == "or"
		}
		ts = append(ts, extra...)
		return ts, gitread.ValidateTerms(ts)
	case "replace":
		extra, err := parseHistoryExpression(*r.Expr, nil)
		if err != nil {
			return nil, err
		}
		if len(extra) != 1 || extra[0].Open != "" || extra[0].Exclude {
			return nil, fmt.Errorf("替换需要单个条件，分组和排除单独修改")
		}
		return changeTerms(ts, "replace", r.Target, extra[0])
	case "join":
		i, err := termIndex(r.Target, len(ts))
		if err != nil || i == 0 {
			return nil, fmt.Errorf("请选择有连接符的条件")
		}
		ts[i].Or = r.Join == "or"
		return ts, gitread.ValidateTerms(ts)
	}
	return changeTerms(ts, r.Action, r.Target, gitread.HistoryTerm{})
}

func (a *App) cliHistoryCommand(s *session, p *page, r *automation.UIFindRequest) (string, uiCommandArgs, error) {
	args := uiCommandArgs{Repository: a.repositoryCommandKey(s), Page: p.id}
	if r.Scope == "background" {
		args.Mode, args.Generation = r.Action, strconv.FormatUint(p.enrich.version, 10)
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
		if !p.historyFind.Enabled {
			return "", args, fmt.Errorf("尚未启用定位")
		}
		id, args.Mode = "history.search", "convert"
	case "cancel", "retry":
		if filter {
			if r.Action == "cancel" {
				if !p.filterRunning || !p.historyJob.busy {
					return "", args, fmt.Errorf("没有进行中的筛选")
				}
				return "task.cancel", a.cancelArguments(p.jobRefs(s)[pageHistorySlot]), nil
			}
			return "page.query.retry", args, nil
		}
		status := cliLocateStatus(p)
		if r.Action == "retry" && status != "failed" && status != "canceled" || r.Action == "cancel" && status != "running" {
			return "", args, fmt.Errorf("定位状态已变化")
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
		ts := p.query.Terms()
		if !filter {
			if cliLocateStatus(p) == "invalid" {
				return "", args, fmt.Errorf("请先补全定位表达式")
			}
			ts = findTerms(p.historyFind)
		}
		ts, err := cliEditTerms(ts, r)
		if err != nil {
			return "", args, err
		}
		if len(ts) == 0 {
			if filter {
				args.Kind, args.Query, args.Regexp = "commit", uiText(""), uiBool(false)
			} else {
				args.Mode = "clear"
			}
		} else {
			args.Mode, args.Query = "expression", uiText(formatExpression(ts))
		}
	}
	return id, args, nil
}
