package history

import (
	"fmt"
	"slices"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/searchterm"
)

// A bounded fact identifies the exact accepted inputs, never a successful read.
type InputsSummary struct {
	Key     string `json:"key"`
	Kind    string `json:"kind"`
	Filters int    `json:"filterCount"`
	Regexp  bool   `json:"regexp"`
}

var InputsFact = cmdkernel.NewFact[InputsSummary](20, "historyInputs")

type InputChange struct {
	before, after historyread.Inputs
	draft, next   historyread.Draft
	applied       string
	request       gitread.Query
}

func (s State) InputSnapshot() historyread.Inputs { return s.inputsFor(s.query) }
func (p State) inputsFor(q gitread.Query) historyread.Inputs {
	d := p.Draft()
	return historyread.Inputs{Text: d.Text(), Kind: d.Kind(), Regexp: d.Regexp(), Path: q.Path, Since: q.Since, Until: q.Until, Filters: slices.Clone(q.Filters), Draft: d.Filter()}
}

func historyInputFact(v historyread.Inputs) *InputsSummary {
	return &InputsSummary{Key: cmdkernel.Key(v), Kind: v.Kind, Filters: len(v.Filters), Regexp: v.Regexp}
}
func (p State) PrepareInputs(id string, args Plan, c Conditions, baseQuery gitread.Query) (*InputChange, error) {
	change := historyread.InputChange{File: c.File}
	switch id {
	case "history.search":
		change.Mode = "search"
		if args.Mode == "" && args.Query == nil && args.Kind == "" && p.DraftIsExpression() {
			args.Mode = "append"
		}
		if args.Mode != "" {
			text, kind, err := p.filterTermChange(args)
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
	if c.History {
		if !c.Editable {
			return nil, &feature.Rejection{Code: "view_not_ready", Message: ReadingReason}
		}
	} else if id != "history.search" || !c.Search || c.Restoring {
		return nil, fmt.Errorf("当前页面不支持历史筛选")
	}
	request := cloneQuery(baseQuery)
	before := p.inputsFor(request)
	if id == "history.search" && args.Mode == "" && args.Query != nil && args.Kind == "" && before.Kind == gitread.ExpressionKind {
		change.Kind, change.KindSet = "提交", true
	}
	base := before
	if id == "history.search" && args.Mode == "set" {
		base = historyread.Inputs{}
	}
	after, err := historyread.PrepareInputs(base, change)
	if c.File && (id == "history.filters.clear" || id == "history.search" && args.Mode == "set") {
		after.Path = p.Criteria().Path
	}
	if err != nil {
		return nil, err
	}
	request.Path, request.Since, request.Until = after.Path, after.Since, after.Until
	request.Filters = slices.Clone(after.Filters)
	intent := &InputChange{before: before, draft: p.Draft(), applied: cmdkernel.Key(p.query)}
	if id == "history.filter.add" {
		intent.after, intent.next, intent.request = after, p.Draft().WithFilter(after.Draft), request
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

func (v *InputChange) Matches(s State) bool {
	return s.draft == v.draft && cmdkernel.Key(s.query) == v.applied
}
func (v *InputChange) Request() gitread.Query { return cloneQuery(v.request) }
func (v *InputChange) Kind() string           { return v.after.Kind }
func (v *InputChange) Text() string           { return v.after.Text }
func (v *InputChange) Regexp() bool           { return v.after.Regexp }
func (v *InputChange) Targets() (cmdkernel.Target, cmdkernel.Target, bool) {
	before, after := historyInputFact(v.before), historyInputFact(v.after)
	return cmdkernel.Target{Facts: cmdkernel.Facts{InputsFact.Of(before)}}, cmdkernel.Target{Facts: cmdkernel.Facts{InputsFact.Of(after)}}, *before != *after
}
func (s State) EditedInputs(change *InputChange, convert bool) State {
	s.draft, s.termSelection = change.next, Terms{}
	if convert {
		s.historyFind.Enabled = false
	}
	return s
}
