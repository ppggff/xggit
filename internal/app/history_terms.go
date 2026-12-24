package app

import (
	"fmt"
	"strconv"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/workspacesnapshot"
)

func termIndex(target string, n int) (int, error) {
	i, err := strconv.Atoi(target)
	if err != nil || i < 0 || i >= n {
		return 0, fmt.Errorf("搜索条件已变化")
	}
	return i, nil
}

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
		extra, err := parseHistoryExpression(*args.Query, nil)
		if err != nil {
			return nil, err
		}
		if args.Mode == "append" {
			return appendHistoryTerms(terms, extra, args.Join == "or")
		}
		if len(extra) != 1 || extra[0].Open != "" || extra[0].Exclude {
			return nil, fmt.Errorf("替换需要单个条件，分组和排除单独修改")
		}
		term = extra[0]
	}
	return changeTerms(terms, args.Mode, args.Target, args.Join, term)
}

func replacementTerm(old, value gitread.HistoryTerm) gitread.HistoryTerm {
	value.Or, value.Exclude, value.Open, value.Close = old.Or, old.Exclude, old.Open, old.Close
	return value
}

func changeTerms(terms []gitread.HistoryTerm, mode, target, join string, term gitread.HistoryTerm) ([]gitread.HistoryTerm, error) {
	switch mode {
	case "group", "ungroup", "remove-group", "negate-group":
		return changeGroup(terms, mode, target)
	case "append", "pin":
		if strings.TrimSpace(term.Text) == "" {
			return nil, fmt.Errorf("请输入搜索内容")
		}
		return appendHistoryTerms(terms, []gitread.HistoryTerm{term}, false)
	case "replace", "remove", "exclude", "join":
		i, err := termIndex(target, len(terms))
		if err != nil {
			return nil, err
		}
		switch mode {
		case "replace":
			terms[i] = replacementTerm(terms[i], term)
		case "remove":
			terms = deleteTerms(terms, i, i)
		case "exclude":
			terms[i].Exclude = !terms[i].Exclude
		case "join":
			if i == 0 {
				return nil, fmt.Errorf("首条件没有连接符")
			}
			if join == "" {
				terms[i].Or = !terms[i].Or
			} else {
				terms[i].Or = join == "or"
			}
		}
	default:
		return nil, fmt.Errorf("未知条件操作")
	}
	return terms, gitread.ValidateTerms(terms)
}

// Both a validated term and a validated group target start with the first
// removed index. Keep editing the same operand when earlier chips disappear.
func remapFindEdit(find *workspacesnapshot.AppListFind, target string, removed int) {
	if find.Editing == "" {
		return
	}
	start, _, _ := strings.Cut(target, ":")
	first, _ := strconv.Atoi(start)
	index, _ := strconv.Atoi(find.Editing)
	switch {
	case index >= first+removed:
		find.Editing = strconv.Itoa(index - removed)
	case index >= first:
		find.Editing, find.Query, find.Kind, find.Regexp = "", "", "", false
	}
}

func historyFindDraftTerms(find workspacesnapshot.AppListFind, terms []gitread.HistoryTerm) ([]gitread.HistoryTerm, error) {
	if expressionDraft(find.Kind, find.Query, find.Regexp) && find.Editing == "" {
		return parseHistoryExpression(find.Query, terms)
	}
	if strings.TrimSpace(find.Query) != "" {
		kind := commandSearchKind(find.Kind)
		if kind == "" {
			kind = "提交"
		}
		t := gitread.HistoryTerm{Kind: kind, Text: find.Query, Regexp: find.Regexp}
		if i, err := termIndex(find.Editing, len(terms)); err == nil {
			terms[i] = replacementTerm(terms[i], t)
		} else {
			return appendHistoryTerms(terms, []gitread.HistoryTerm{t}, false)
		}
	}
	return terms, nil
}

// Keep the parse error alongside the previous usable terms. A draft may
// preserve highlights without authorizing movement or retry.
func resolveFindTerms(find workspacesnapshot.AppListFind) ([]gitread.HistoryTerm, error) {
	terms, _ := gitread.DecodeTerms(find.Pinned)
	ready, err := historyFindDraftTerms(find, terms)
	if err == nil {
		return ready, nil
	}
	if find.PreviousTerms != "" {
		terms, _ = gitread.DecodeTerms(find.PreviousTerms)
	}
	return terms, err
}

func findTerms(find workspacesnapshot.AppListFind) []gitread.HistoryTerm {
	terms, _ := resolveFindTerms(find)
	return terms
}

// The scheduler, table and status queries borrow the same immutable terms.
// Editing commands still use findTerms to obtain their own writable slices.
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
	terms, err := resolveFindTerms(find)
	p.locateConditions = &historyLocateConditions{input: find, terms: terms, key: gitread.EncodeTerms(terms), draftErr: err}
	return p.locateConditions
}

// Adding a condition combines two complete expressions. Their internal OR
// groups must retain their meaning when joined with AND.
func appendHistoryTerms(terms, extra []gitread.HistoryTerm, or bool) ([]gitread.HistoryTerm, error) {
	if len(terms) != 0 {
		if !or {
			for _, set := range [][]gitread.HistoryTerm{terms, extra} {
				if err := groupDisjunction(set); err != nil {
					return nil, err
				}
			}
		}
		extra[0].Or = or
	}
	terms = append(terms, extra...)
	return terms, gitread.ValidateTerms(terms)
}
func groupDisjunction(ts []gitread.HistoryTerm) error {
	depth := 0
	for _, t := range ts {
		if depth == 0 && t.Or {
			return wrapTerms(ts, 0, len(ts)-1, false)
		}
		depth += len(t.Open) - t.Close
	}
	return nil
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
		parsed, err := parseHistoryExpression(text, nil)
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
		extra, err := resolveFindTerms(p.historyFind)
		if err != nil {
			return "", "", err
		}
		if len(extra) == 0 {
			return "", "", fmt.Errorf("定位条件为空")
		}
		terms, err = appendHistoryTerms(terms, extra, false)
		if err != nil {
			return "", "", err
		}
	} else {
		kind, text, re := p.draft.Kind(), p.draft.Text(), p.draft.Regexp()
		if kind == gitread.ExpressionKind {
			kind, text, re = "提交", "", false
		}
		if args.Kind != "" {
			kind = commandSearchKind(args.Kind)
		}
		if args.Query != nil {
			text = *args.Query
		}
		if args.Regexp != nil {
			re = *args.Regexp
		}
		var err error
		if args.Mode == "append" && expressionDraft(commandSearchKindID(kind), text, re) {
			terms, err = parseHistoryExpression(text, terms)
		} else {
			terms, err = changeTerms(terms, args.Mode, args.Target, args.Join, gitread.HistoryTerm{Kind: kind, Text: text, Regexp: re})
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
