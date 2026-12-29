package history

import (
	"fmt"
	"strings"

	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/searchterm"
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

func (args Plan) ValidateEdit() error {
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
func EditEffectiveTerms(terms []gitread.HistoryTerm, args Plan) ([]gitread.HistoryTerm, error) {
	updated, err := applyTermEdit(terms, args)
	if err != nil {
		return nil, &feature.Rejection{Code: "invalid_arguments", Message: err.Error()}
	}
	return updated, nil
}

func applyTermEdit(terms []gitread.HistoryTerm, args Plan) ([]gitread.HistoryTerm, error) {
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

func (p State) filterTermChange(args Plan) (string, string, error) {
	terms := p.Terms()
	if args.Mode == "set" && args.Query == nil {
		return "", "", fmt.Errorf("请指定新的筛选表达式")
	}
	if args.Mode == "expression" || args.Mode == "set" {
		text := p.Draft().Text()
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
		terms, err = EditEffectiveTerms(terms, args)
		if err != nil {
			return "", "", err
		}
	} else if args.Mode == "convert" {
		if !p.Find().Enabled {
			return "", "", &feature.Rejection{Code: "invalid_arguments", Message: "尚未启用定位"}
		}
		extra, err := searchterm.Resolve(p.Find())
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
		kind, text, re := p.Draft().Kind(), p.Draft().Text(), p.Draft().Regexp()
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

// SearchField allows a new search term to choose its own kind and pattern.
// FindField uses the current search settings instead.
func SearchField(field string, v map[string]string) bool {
	return termField(field, v, true)
}

func FindField(field string, v map[string]string) bool {
	return termField(field, v, false)
}

func termField(field string, v map[string]string, allowKind bool) bool {
	fields := fieldsForTermEdit(v["mode"])
	edit := fields != (termEditFields{})
	effective := v["scope"] == "effective"
	switch field {
	case "scope":
		return edit
	case "join":
		return fields.join && (effective || v["mode"] == "join")
	}
	if edit {
		switch field {
		case "target":
			return fields.target
		case "query":
			return fields.expression
		case "kind", "regexp":
			return fields.expression && !effective && allowKind
		case "direction":
			return false
		}
	}
	return true
}

func (s State) DraftIsExpression() bool {
	return searchterm.IsExpression(searchterm.KindID(s.draft.Kind()), s.draft.Text(), s.draft.Regexp())
}

func (p State) CheckSearch(args Plan, c Conditions) error {
	// A term operation belongs to the applied history even when the
	// separate input field is currently set to Go To or code search.
	if args.Mode != "" {
		if !c.History {
			return fmt.Errorf("当前页面不支持历史筛选")
		}
		return nil
	}
	kind, text := searchterm.Kind(args.Kind), p.Draft().Text()
	if kind == "" {
		kind = p.Draft().Kind()
	}
	if args.Query != nil {
		text = *args.Query
	}
	if c.Search && kind != "版本代码" {
		return fmt.Errorf("当前页面不支持历史筛选")
	}
	if kind == "提交 ID / 引用" && strings.TrimSpace(text) == "" {
		return fmt.Errorf("请输入提交 ID、分支或 tag")
	}
	if kind == "版本代码" && text == "" && !c.Search {
		return fmt.Errorf("请输入要查找的代码文本")
	}
	return nil
}
