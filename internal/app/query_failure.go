package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"xggit/internal/gitread"
)

// QueryFailure records a submitted request, independently of successful results
// and editable inputs. No result rows, task handles or executor are persisted.
type QueryFailure struct {
	Status   string        `json:"status,omitempty"`
	Scope    *filterState  `json:"scope,omitempty"`
	Kind     string        `json:"kind"`
	Query    gitread.Query `json:"query"`
	Revision string        `json:"revision,omitempty"`
	All      bool          `json:"all"`
	Error    string        `json:"error"`
}

func cloneQueryFailure(v *QueryFailure) *QueryFailure {
	if v == nil {
		return nil
	}
	out := *v
	out.Query = cloneUIQuery(v.Query)
	out.Scope = cloneFilterState(v.Scope)
	return &out
}
func failedQuery(p *page) *QueryFailure {
	if p == nil {
		return nil
	}
	return cloneQueryFailure(p.failedQuery)
}
func beginQuery(p *page, request QueryFailure) *QueryFailure {
	pending := cloneQueryFailure(&request)
	pending.Status = "running"
	p.requestedQuery = pending
	p.failedQuery = nil
	return pending
}
func trackQuery(p *page, request QueryFailure) {
	pending := beginQuery(p, request)
	p.historyJob.onResult = func(err error) { settleQuery(p, pending, err) }
}
func settleQuery(p *page, pending *QueryFailure, err error) {
	if pending == nil || p.requestedQuery != pending {
		return
	}
	if err == nil {
		pending.Status = "applied"
		pending.Error = ""
		p.failedQuery = nil
		return
	}
	pending.Status = "failed"
	if errors.Is(err, context.Canceled) {
		pending.Status = "interrupted"
	}
	pending.Error = err.Error()
	if len(pending.Error) > 8192 {
		pending.Error = strings.ToValidUTF8(pending.Error[:8192], "�") + "…"
	}
	p.failedQuery = cloneQueryFailure(pending)
}
func retryQueryDisabled(p *page) string {
	f := failedQuery(p)
	if f == nil {
		return "没有可重试的失败查询"
	}
	if p.historyJob.busy || p.detailJob.busy || p.fileJob.busy || p.restore != nil || p.restoreIdentity != nil || p.restoreDetail != nil || p.restoreSearch != nil {
		return "请等待读取或恢复完成"
	}
	if f.Kind == "code" && (p.kind != "search" || f.Revision != p.sourceRev || len(p.searchSubset) > 0) || f.Kind == "history" && !hasHistory(p) {
		return "失败查询与当前页面不匹配"
	}
	if f.Kind != "code" && f.Kind != "history" {
		return "失败查询类型不受支持"
	}
	return ""
}
func (a *App) retryQuery(s *session, p *page) error {
	if reason := retryQueryDisabled(p); reason != "" {
		return fmt.Errorf("%s", reason)
	}
	f := failedQuery(p)
	if a.current() == s && s.current() == p {
		s.locateJob.stop()
	}
	// The existing readers capture submitted inputs synchronously. Restore live
	// drafts immediately; their asynchronous publication never submits those drafts.
	live := captureInputs(p)
	defer applyInputs(p, live)
	p.queryText, p.queryKind, p.searchRegexp = f.Query.Text, f.Query.Kind, f.Query.Regexp
	p.queryPath, p.since, p.until, p.follow = f.Query.Path, f.Query.Since, f.Query.Until, f.Query.Follow
	p.historyFilters = append([]gitread.HistoryFilter(nil), f.Query.Filters...)
	if f.Kind == "code" {
		a.search(p)
	} else {
		p.retryHistory = cloneQueryFailure(f)
		p.recordSearch = true
		a.historyMode(s, p, false, f.All)
	}
	return nil
}

type UIQueryFailure struct {
	QueryFailure
	CanRetry bool   `json:"canRetry"`
	Disabled string `json:"disabledReason,omitempty"`
}

func queryFailureState(p *page) *UIQueryFailure {
	f := failedQuery(p)
	if f == nil {
		return nil
	}
	reason := retryQueryDisabled(p)
	return &UIQueryFailure{QueryFailure: *f, CanRetry: reason == "", Disabled: reason}
}

// The applied code query is separate from both the failed request and drafts.
type UIAppliedCodeQuery struct {
	Text     string `json:"text"`
	Regexp   bool   `json:"regexp"`
	Revision string `json:"revision"`
}

func appliedCodeQueryState(p *page) *UIAppliedCodeQuery {
	if p == nil || p.kind != "search" || p.searchReading.index == nil {
		return nil
	}
	return &UIAppliedCodeQuery{Text: p.searchReading.text, Regexp: p.searchReading.regexp, Revision: p.sourceRev}
}

// A saved running request cannot resume its old task after process exit.
func savedRequestedQuery(p *page) *QueryFailure {
	v := cloneQueryFailure(p.requestedQuery)
	if v != nil && v.Status == "running" {
		v.Status = "interrupted"
		v.Error = "查询在保存时尚未完成，请重试"
	}
	return v
}
