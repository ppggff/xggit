package app

import (
	"fmt"
	"slices"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/searchterm"
)

// A bounded fact identifies the exact accepted inputs, never a successful read.
type historyInputsSummary struct {
	Key     string `json:"key"`
	Kind    string `json:"kind"`
	Filters int    `json:"filterCount"`
	Regexp  bool   `json:"regexp"`
}

var historyInputsFact = cmdkernel.NewFact[historyInputsSummary](20, "historyInputs")

type historyInputIntent struct {
	before, after historyread.Inputs
	draft, next   historyread.Draft
	applied       string
	request       gitread.Query
}

func historyInputSnapshot(p *page) historyread.Inputs {
	return historyInputsFor(p, p.query)
}
func historyInputsFor(p *page, q gitread.Query) historyread.Inputs {
	d := p.draft
	return historyread.Inputs{Text: d.Text(), Kind: d.Kind(), Regexp: d.Regexp(), Path: q.Path, Since: q.Since, Until: q.Until, Filters: slices.Clone(q.Filters), Draft: d.Filter()}
}

// readHistoryQuery starts a new traversal of an explicit query over the
// reference scope it builds on.
func (a *App) readHistoryQuery(s *session, p *page, q gitread.Query) {
	scope := p.scopeBase(s)
	q = p.historyRangeFor(q, &scope).resolve(s, p.repo)
	q.Skip, q.Limit = 0, a.historyBatchSize()
	a.historyMode(s, p, false, a.prefs.HistoryBatch == 0, q)
}
func historyInputFact(v historyread.Inputs) *historyInputsSummary {
	return &historyInputsSummary{Key: cmdkernel.Key(v), Kind: v.Kind, Filters: len(v.Filters), Regexp: v.Regexp}
}
func prepareHistoryInputs(id string, args cmdexec.Args, p *page) (*historyInputIntent, error) {
	change := historyread.InputChange{File: p.kind == pagekind.File}
	switch id {
	case "history.search":
		change.Mode = "search"
		if args.Mode == "" && args.Query == nil && args.Kind == "" && p.draftIsExpression() {
			args.Mode = "append"
		}
		if args.Mode != "" {
			text, kind, err := filterTermChange(p, args)
			if err != nil {
				return nil, err
			}
			change.Text, change.Kind, change.TextSet, change.KindSet, change.RegexpSet = text, kind, true, true, true
			break
		}
		if args.Query != nil {
			change.Text, change.TextSet = *args.Query, true
		}
		if args.Regexp != nil {
			change.Regexp, change.RegexpSet = *args.Regexp, true
		}
		if args.Kind != "" {
			kind := searchterm.Kind(args.Kind)
			change.Kind, change.KindSet = kind, true
		}
	case "history.filter.add":
		change.Mode, change.Filter = "add", gitread.HistoryFilter{Path: args.Path, Since: args.Since, Until: args.Until}
	case "history.filters.clear":
		change.Mode = "clear"
	default:
		return nil, nil
	}
	if hasHistory(p) {
		if err := p.historyFilter().checkEdit(); err != nil {
			return nil, err
		}
	} else if id != "history.search" || p.kind != pagekind.Search || p.restoreUnfinished() {
		return nil, fmt.Errorf("当前页面不支持历史筛选")
	}
	request := p.conditionBase()
	before := historyInputsFor(p, request)
	if id == "history.search" && args.Mode == "" && args.Query != nil && args.Kind == "" && before.Kind == gitread.ExpressionKind {
		change.Kind, change.KindSet = "提交", true
	}
	base := before
	if id == "history.search" && args.Mode == "set" {
		base = historyread.Inputs{}
	}
	after, err := historyread.PrepareInputs(base, change)
	if p.kind == pagekind.File && (id == "history.filters.clear" || id == "history.search" && args.Mode == "set") {
		after.Path = p.query.Path
	}
	if err != nil {
		return nil, err
	}
	request.Path, request.Since, request.Until = after.Path, after.Since, after.Until
	request.Filters = slices.Clone(after.Filters)
	intent := &historyInputIntent{before: before, draft: p.draft, applied: cmdkernel.Key(p.query)}
	if id == "history.filter.add" {
		intent.after, intent.next, intent.request = after, p.draft.WithFilter(after.Draft), request
		return intent, nil
	}
	switch after.Kind {
	case "文件路径", "日期范围", "提交 ID", "分支或标签":
		if after.Text != "" {
			after.Text = gitread.EncodeTerms([]gitread.HistoryTerm{{Kind: after.Kind, Text: after.Text, Regexp: after.Regexp}})
			after.Kind, after.Regexp = gitread.ExpressionKind, false
		}
	}
	request.Text, request.Kind, request.Regexp = after.Text, after.Kind, after.Regexp
	intent.after, intent.request = after, request
	intent.next = historyread.RestoreDraft(after.Text, after.Kind, after.Regexp, "", after.Draft)
	return intent, nil
}
func (a *App) applyHistoryInputs(e *cmdexec.Execution) error {
	if e == nil || a.commands.active != e {
		return fmt.Errorf("缺少原正式历史输入执行")
	}
	v := lifecycleOf(e)
	if v == nil || v.inputs == nil || !v.originGuard.Matches(a.liveOpenPageGuard(v.owner, v.origin)) || v.origin.draft != v.inputs.draft || cmdkernel.Key(v.origin.query) != v.inputs.applied {
		return fmt.Errorf("历史输入已变化，请重新执行")
	}
	p := v.origin
	next := v.inputs.after
	b := cmdkernel.Target{Facts: cmdkernel.Facts{historyInputsFact.Of(historyInputFact(v.inputs.before))}}
	z := cmdkernel.Target{Facts: cmdkernel.Facts{historyInputsFact.Of(historyInputFact(next))}}
	if *historyInputsFact.In(b) != *historyInputsFact.In(z) {
		if !a.publishReadModel(e, "history.inputs.applied", b, z, func() {
			p.draft = v.inputs.next
			p.termSelection = termSelection{}
			if v.args.Mode == "convert" {
				p.historyFind.Enabled = false
				p.historyFindRevision++
			}
		}) {
			return fmt.Errorf("历史输入发布已失效")
		}
		if err := a.checkpoint(true); err != nil {
			e.Fail("history_inputs_save_failed", err.Error())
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
	a.readHistoryQuery(v.owner, p, v.inputs.request)
	return nil
}
