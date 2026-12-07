package app

import (
	"fmt"
	"slices"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

type historyInputIntent struct{ before, after historyread.Inputs }

// A bounded fact identifies the exact accepted inputs, never a successful read.
type commandKernelHistoryInputs struct {
	Key     string `json:"key"`
	Kind    string `json:"kind"`
	Filters int    `json:"filterCount"`
	Regexp  bool   `json:"regexp"`
}

func historyInputSnapshot(p *page) historyread.Inputs {
	return historyread.Inputs{Text: p.queryText, Kind: p.queryKind, Regexp: p.searchRegexp, Path: p.queryPath, Since: p.since, Until: p.until, Filters: slices.Clone(p.historyFilters), Draft: p.filterDraft}
}
func historyInputFact(v historyread.Inputs) *commandKernelHistoryInputs {
	return &commandKernelHistoryInputs{Key: preferenceKey(v), Kind: v.Kind, Filters: len(v.Filters), Regexp: v.Regexp}
}
func prepareHistoryInputs(id string, args uiCommandArgs, p *page) (*historyInputIntent, error) {
	change := historyread.InputChange{File: p.kind == "file"}
	switch id {
	case "history.search":
		change.Mode = "search"
		if args.Query != nil {
			change.Text, change.TextSet = *args.Query, true
		}
		if args.Regexp != nil {
			change.Regexp, change.RegexpSet = *args.Regexp, true
		}
		if args.Kind != "" {
			kind := commandSearchKind(args.Kind)
			change.Kind, change.KindSet = kind, true
		}
	case "history.filter.add":
		change.Mode, change.Filter = "add", gitread.HistoryFilter{Path: args.Path, Since: args.Since, Until: args.Until}
	case "history.filters.clear":
		change.Mode = "clear"
	default:
		return nil, nil
	}
	if !hasHistory(p) && !(id == "history.search" && p.kind == "search") || p.restore != nil || p.restoreIdentity != nil || p.restoreDetail != nil {
		return nil, fmt.Errorf("当前页面不支持历史筛选")
	}
	before := historyInputSnapshot(p)
	after, err := historyread.PrepareInputs(before, change)
	if err != nil {
		return nil, err
	}
	return &historyInputIntent{before: before, after: after}, nil
}
func (a *App) applyHistoryInputs(e *uiCommandExecution) error {
	if e == nil || a.commands.active != e {
		return fmt.Errorf("缺少原正式历史输入执行")
	}
	v := e.lifecycle
	if v == nil || v.inputs == nil || !v.originGuard.matches(a.liveOpenPageGuard(v.owner, v.origin)) || preferenceKey(historyInputSnapshot(v.origin)) != preferenceKey(v.inputs.before) {
		return fmt.Errorf("历史输入已变化，请重新执行")
	}
	p := v.origin
	next := v.inputs.after
	b := commandKernelTarget{HistoryInputs: historyInputFact(v.inputs.before)}
	z := commandKernelTarget{HistoryInputs: historyInputFact(next)}
	if *b.HistoryInputs != *z.HistoryInputs {
		if !a.publishReadModel(e, "history.inputs.applied", b, z, func() {
			p.queryText, p.queryKind, p.searchRegexp = next.Text, next.Kind, next.Regexp
			p.queryPath, p.since, p.until = next.Path, next.Since, next.Until
			p.historyFilters, p.filterDraft = slices.Clone(next.Filters), next.Draft
		}) {
			return fmt.Errorf("历史输入发布已失效")
		}
		if err := a.checkpoint(true); err != nil {
			e.fail("history_inputs_save_failed", err.Error())
			return err
		}
	}
	if v.route == "code.search" {
		return a.applyPageCreation(v)
	}
	if v.id == "history.search" && next.Kind == "版本代码" {
		a.search(p)
		return nil
	}
	p.recordSearch = v.id == "history.search"
	a.history(v.owner, p, false)
	return nil
}
