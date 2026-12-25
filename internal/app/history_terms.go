package app

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/searchterm"
	"xggit/internal/workspacesnapshot"
)

// The form and both command routes use the same operand requirements.
type termEditFields struct{ target, expression, join bool }

func fieldsForTermEdit(mode string) termEditFields {
	switch mode {
	case "append":
		return termEditFields{expression: true, join: true}
	case "replace":
		return termEditFields{expression: true, target: true}
	case "join":
		return termEditFields{target: true, join: true}
	case "remove", "exclude", "group", "ungroup", "negate-group", "remove-group":
		return termEditFields{target: true}
	}
	return termEditFields{}
}

func validateHistoryTermEdit(args cmdexec.Args) error {
	if args.Scope == "" && args.Join == "" {
		return nil // A chip without a join value toggles its existing operator.
	}
	fields := fieldsForTermEdit(args.Mode)
	if fields == (termEditFields{}) || args.Scope == "" && args.Mode != "join" ||
		args.Kind != "" || args.Regexp != nil || args.Direction != "" ||
		fields.target != (args.Target != "") || fields.expression != (args.Query != nil) ||
		!fields.join && args.Join != "" || args.Mode == "join" && args.Join == "" {
		return &feature.Rejection{Code: "invalid_arguments", Message: "请单独指定条件操作和相应的目标、表达式或连接词"}
	}
	return nil
}

// An effective edit targets the terms exposed by the state query, including
// any valid locate draft. A chip instead addresses the pinned list and leaves
// its input field live. Both operate on a detached slice in command preparation.
func editEffectiveTerms(terms []gitread.HistoryTerm, args cmdexec.Args) ([]gitread.HistoryTerm, error) {
	updated, err := applyTermEdit(terms, args)
	if err != nil {
		return nil, &feature.Rejection{Code: "invalid_arguments", Message: err.Error()}
	}
	return updated, nil
}

func applyTermEdit(terms []gitread.HistoryTerm, args cmdexec.Args) ([]gitread.HistoryTerm, error) {
	var term gitread.HistoryTerm
	if args.Mode == "append" || args.Mode == "replace" {
		if args.Query == nil {
			return nil, fmt.Errorf("请输入搜索内容")
		}
		extra, err := searchterm.Parse(*args.Query, nil)
		if err != nil {
			return nil, err
		}
		if args.Mode == "append" {
			return searchterm.Append(terms, extra, args.Join == "or")
		}
		if len(extra) != 1 || extra[0].Open != "" || extra[0].Exclude {
			return nil, fmt.Errorf("替换需要单个条件，分组和排除单独修改")
		}
		term = extra[0]
	}
	return searchterm.Change(terms, args.Mode, args.Target, args.Join, term)
}

// The scheduler, table and status queries borrow the same immutable terms.
// Editing commands still use searchterm.Of to obtain their own writable slices.
type historyLocateConditions struct {
	input    workspacesnapshot.AppListFind
	terms    []gitread.HistoryTerm
	key      string
	draftErr error
}

func (p *page) resolveLocate(find workspacesnapshot.AppListFind) *historyLocateConditions {
	find.Current = "" // Moving within the results does not edit the query.
	if cached := p.locateConditions; cached != nil && cached.input == find {
		return cached
	}
	terms, err := searchterm.Resolve(find)
	p.locateConditions = &historyLocateConditions{input: find, terms: terms, key: gitread.EncodeTerms(terms), draftErr: err}
	return p.locateConditions
}

func filterTermChange(p *page, args cmdexec.Args) (string, string, error) {
	terms := p.query.Terms()
	if args.Mode == "set" && args.Query == nil {
		return "", "", fmt.Errorf("请指定新的筛选表达式")
	}
	if args.Mode == "expression" || args.Mode == "set" {
		text := p.draft.Text()
		if args.Query != nil {
			text = *args.Query
		}
		parsed, err := searchterm.Parse(text, nil)
		if err != nil {
			return "", "", err
		}
		return gitread.EncodeTerms(parsed), gitread.ExpressionKind, nil
	}
	if args.Scope == "effective" {
		var err error
		terms, err = editEffectiveTerms(terms, args)
		if err != nil {
			return "", "", err
		}
	} else if args.Mode == "convert" {
		if !p.historyFind.Enabled {
			return "", "", &feature.Rejection{Code: "invalid_arguments", Message: "尚未启用定位"}
		}
		extra, err := searchterm.Resolve(p.historyFind)
		if err != nil {
			return "", "", err
		}
		if len(extra) == 0 {
			return "", "", fmt.Errorf("定位条件为空")
		}
		terms, err = searchterm.Append(terms, extra, false)
		if err != nil {
			return "", "", err
		}
	} else {
		kind, text, re := p.draft.Kind(), p.draft.Text(), p.draft.Regexp()
		if kind == gitread.ExpressionKind {
			kind, text, re = "提交", "", false
		}
		if args.Kind != "" {
			kind = searchterm.Kind(args.Kind)
		}
		if args.Query != nil {
			text = *args.Query
		}
		if args.Regexp != nil {
			re = *args.Regexp
		}
		var err error
		if args.Mode == "append" && searchterm.IsExpression(searchterm.KindID(kind), text, re) {
			terms, err = searchterm.Parse(text, terms)
		} else {
			terms, err = searchterm.Change(terms, args.Mode, args.Target, args.Join, gitread.HistoryTerm{Kind: kind, Text: text, Regexp: re})
		}
		if err != nil {
			return "", "", err
		}
	}
	if len(terms) == 0 {
		return "", "提交", nil
	}
	return gitread.EncodeTerms(terms), gitread.ExpressionKind, nil
}
