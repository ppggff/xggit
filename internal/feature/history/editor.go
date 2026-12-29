package history

import (
	"encoding/json"
	"fmt"
	"strings"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/searchterm"
)

// DraftView contains the cross-feature facts used to edit an input without
// executing its query. HasCondition only considers non-reference conditions.
type DraftView struct {
	History, Search bool
	RecordFilter    string
	FocusSerial     uint64
	HasCondition    func(key string) bool
}

type DraftEdit struct {
	Target, Kind string
	Query        *string
	Regexp       *bool
}

// DraftChange holds a detached replacement. RecordFilter belongs to the
// record list rather than the text of the query.
type DraftChange struct {
	Next          State
	Before, After feature.PresentationSummary
	Focus         bool
	FilterRecords bool
	RecordFilter  string
}

func (s State) EditDraft(args DraftEdit, v DraftView) (DraftChange, error) {
	field := args.Target
	switch {
	case !v.History && !v.Search:
		return DraftChange{}, fmt.Errorf("当前页面没有搜索输入")
	case v.History && (strings.HasPrefix(field, "mark:") || strings.HasPrefix(field, "pair:")):
		chosen, err := s.SelectTerms(field)
		if err != nil {
			return DraftChange{}, err
		}
		describe := func(s State) feature.PresentationSummary {
			return feature.TextPresentation("history-term-selection", "range", s.TermSelection().Token())
		}
		next := s.WithTermSelection(chosen)
		return DraftChange{Next: next, Before: describe(s), After: describe(next)}, nil
	case v.History && strings.HasPrefix(field, "term:"):
		terms := s.Terms()
		key := strings.TrimPrefix(field, "term:")
		i, err := searchterm.Index(key, len(terms))
		if err != nil {
			return DraftChange{}, err
		}
		next := s.WithDraft(s.Draft().EditTerm(key, terms[i])).WithConditionFocus("text")
		before := feature.TextPresentation("search-input", "text", s.Draft().Text())
		after := feature.TextPresentation("search-input", "text", next.Draft().Text())
		after.Serial = v.FocusSerial + 1
		return DraftChange{Next: next, Before: before, After: after, Focus: true}, nil
	}
	if field == "" {
		field = "text"
	}
	switch {
	case args.Kind != "" && v.Search:
		return DraftChange{}, fmt.Errorf("代码结果页不切换搜索类型")
	case field != "text" && (args.Kind != "" || args.Regexp != nil):
		return DraftChange{}, fmt.Errorf("筛选字段不接受搜索类型或正则设置")
	case args.Query == nil && args.Kind == "" && args.Regexp == nil && args.Target == "":
		return DraftChange{}, fmt.Errorf("请指定输入内容")
	case field == "text" && args.Query != nil || args.Kind != "" || args.Regexp != nil:
		return s.editDraftText(args), nil
	case field == "search-records" && args.Query != nil:
		describe := func(value string) feature.PresentationSummary {
			return feature.TextPresentation("search-record-filter", field, value)
		}
		return DraftChange{Next: s, Before: describe(v.RecordFilter), After: describe(*args.Query), FilterRecords: true, RecordFilter: *args.Query}, nil
	case !v.History:
		return DraftChange{}, fmt.Errorf("当前页面不支持历史筛选")
	case args.Query != nil:
		return s.editFilter(field, *args.Query)
	default:
		return s.focusDraft(field, v)
	}
}

func (s State) editDraftText(args DraftEdit) DraftChange {
	draft := s.Draft()
	describe := func(s State) feature.PresentationSummary {
		d := s.Draft()
		value := feature.TextPresentation("search-input", "text", d.Text())
		value.Value = searchterm.KindID(d.Kind())
		value.Regexp = d.Regexp()
		return value
	}
	text, kind, regexp := draft.Text(), draft.Kind(), draft.Regexp()
	if kind == gitread.ExpressionKind {
		text, kind, regexp = "", "提交", false
	}
	if args.Query != nil {
		text = *args.Query
	}
	if args.Kind != "" {
		kind = searchterm.Kind(args.Kind)
		if args.Kind == "date" || args.Kind == "path" {
			regexp = false
		}
	}
	if args.Regexp != nil {
		regexp = *args.Regexp
	}
	draft = draft.WithText(text).WithKind(kind).WithRegexp(regexp)
	if args.Query != nil && text == "" {
		draft = draft.StopTermEdit()
	}
	next := s.WithDraft(draft)
	return DraftChange{Next: next, Before: describe(s), After: describe(next)}
}

func (s State) editFilter(field, value string) (DraftChange, error) {
	filter := s.Draft().Filter()
	var input *string
	switch field {
	case "path":
		input = &filter.Path
	case "since":
		input = &filter.Since
	case "until":
		input = &filter.Until
	default:
		return DraftChange{}, fmt.Errorf("未知筛选输入字段")
	}
	describe := func() feature.PresentationSummary { return feature.TextPresentation("filter-input", field, *input) }
	before := describe()
	*input = value
	return DraftChange{Next: s.WithDraft(s.Draft().WithFilter(filter)), Before: before, After: describe()}, nil
}

// Focusing an applied condition never submits the draft or changes the
// active query. A named filter updates only its editable copy.
func (s State) focusDraft(field string, v DraftView) (DraftChange, error) {
	draft := s.Draft().Filter()
	applied := func() gitread.HistoryFilter {
		q := s.Criteria()
		return gitread.HistoryFilter{Path: q.Path, Since: q.Since, Until: q.Until}
	}
	switch field {
	case "text":
	case "path", "since", "until":
		draft = applied()
	default:
		if v.HasCondition == nil || !v.HasCondition(field) {
			return DraftChange{}, fmt.Errorf("筛选条件已变化，请重新选择")
		}
		if strings.HasPrefix(field, "filter:") {
			_ = json.Unmarshal([]byte(strings.TrimPrefix(field, "filter:")), &draft)
		} else {
			draft = applied()
		}
		field = "path"
	}
	describe := func(s State) feature.PresentationSummary {
		return feature.PresentationSummary{Kind: "filter-focus", Field: s.ConditionFocus(), Visible: s.FiltersOpen()}
	}
	next := s.WithDraft(s.Draft().WithFilter(draft)).WithConditionFocus(field).WithFiltersOpen(field != "text" || s.FiltersOpen())
	after := describe(next)
	after.Target = 1
	return DraftChange{Next: next, Before: describe(s), After: after, Focus: true}, nil
}

func (s State) EditorContext(kind pagekind.Kind, records string, serial uint64, text func(string) string) DraftView {
	return DraftView{History: kind.Traits().List == pagekind.Commits, Search: kind == pagekind.Search, RecordFilter: records, FocusSerial: serial, HasCondition: func(field string) bool {
		for _, c := range s.PageFilters(kind, text) {
			if c.Key == field && c.Reference() == "" {
				return true
			}
		}
		return false
	}}
}
