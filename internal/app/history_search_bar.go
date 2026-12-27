package app

// Native mount. Assemble search controls and the visible term selections for the history
// frame.

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/historyview"
	"xggit/internal/searchterm"
)

func (f *historyFrame) termChips(v *historyview.Values, terms []gitread.HistoryTerm, locate bool) {
	id := "history.search"
	if locate {
		id = "history.find"
	}
	scope, copyTarget := "filter", "expression"
	if locate {
		scope, copyTarget = "locate", "locate-expression"
	}
	selected := f.page.timeline.SelectionForTerms(scope, terms)
	groups := searchterm.Groups(terms)
	copyAction := f.item(f.tr("复制搜索表达式"), "clipboard.copy", historyMenuInput{Kind: "condition", Target: copyTarget}, false, false)
	for i, t := range terms {
		target := strconv.Itoa(i)
		label := f.tr(t.Kind)
		if t.Kind == "提交" {
			label = f.tr("综合")
		}
		if t.Regexp {
			label = ".* " + label
		}
		if t.Exclude {
			label = "NOT " + label
		}
		label += "：" + t.Text
		click := f.control(label, "search", "search.input", historyMenuInput{Target: "term:" + target}, false, false)
		if locate {
			click = f.control(label, "search", id, historyMenuInput{Mode: "edit", Target: target}, false, false)
		}
		if locate == v.LocateMode {
			v.LastTerm = click
		}
		control := func(name, mode, icon string) historyview.Control {
			return f.control(name, icon, id, historyMenuInput{Mode: mode, Target: target}, false, false)
		}
		menu := []historyview.MenuItem{f.item(f.tr("排除"), id, historyMenuInput{Mode: "exclude", Target: target}, false, t.Exclude)}
		marked := selected.Anchor >= 0 && i >= min(selected.Anchor, selected.End) && i <= max(selected.Anchor, selected.End)
		mark := f.item(f.tr("选择条件"), "search.input", historyMenuInput{Target: "mark:" + scope + ":" + target}, false, false)
		if marked {
			menu = append(menu, f.item(f.tr("添加分组"), id, historyMenuInput{Mode: "group", Target: selected.RangeTarget()}, false, false))
		}
		menu = append(menu, mark, copyAction)
		chip := historyview.Condition{Key: click.Key, Disabled: click.Disabled, Label: label, Accessible: label, Tooltip: label + " · " + f.tr("Shift 点击选择范围"), Icon: "search", Remove: control(f.tr("移除筛选条件：")+label, "remove", "close"), Menu: menu, Mark: mark.Key, Highlighted: marked}
		for _, g := range groups {
			if g.First != i && g.Last != i {
				continue
			}
			target := g.Target()
			groupMenu := []historyview.MenuItem{
				f.item(f.tr("取消分组"), id, historyMenuInput{Mode: "ungroup", Target: target}, false, false),
				f.item(f.tr("排除整组"), id, historyMenuInput{Mode: "negate-group", Target: target}, false, g.Negative),
				f.item(f.tr("删除整组"), id, historyMenuInput{Mode: "remove-group", Target: target}, false, false),
				copyAction,
			}
			marker := func(label string) historyview.GroupMark {
				item := f.item(label, "search.input", historyMenuInput{Target: "pair:" + scope + ":" + target}, false, selected.Pair == target)
				return historyview.GroupMark{Key: item.Key, Label: label, Active: item.Checked, Depth: g.Depth, Menu: groupMenu}
			}
			if g.First == i {
				open := "("
				if g.Negative {
					open = "NOT ("
				}
				chip.OpenGroups = append(chip.OpenGroups, marker(open))
			}
			if g.Last == i {
				chip.CloseGroups = append([]historyview.GroupMark{marker(")")}, chip.CloseGroups...)
			}
		}
		if locate && i == 0 {
			chip.Prefix = f.tr("定位")
		}
		if i > 0 {
			join := "AND"
			if t.Or {
				join = "OR"
			}
			chip.Join = control(f.tr(join), "join", "")
			chip.Join.Selected = t.Or
			chip.Join.Tooltip = f.tr("同时满足两侧条件，点击切换为 OR")
			if t.Or {
				chip.Join.Tooltip = f.tr("满足任一条件，点击切换为 AND")
			}
		}
		v.Conditions = append(v.Conditions, chip)
	}
}
func (a *App) historySearchBar(f *historyFrame, v *historyview.Values, locate historyLocateState, count int) {
	if v.LocalSearch {
		return
	}
	p := f.page
	if v.LocateMode {
		find := p.timeline.Find()
		v.Kind, v.Regexp = find.Kind, find.Regexp
		if v.Kind == "" {
			v.Kind = "commit"
		}
		v.RegexpControl = f.control(f.tr("正则表达式"), "regex", "history.find", historyMenuInput{Regexp: cmdexec.Bool(!find.Regexp)}, false, find.Regexp)
		v.Pin = f.control("＋", "", "history.find", historyMenuInput{Mode: "pin"}, strings.TrimSpace(find.Query) == "", false)
		v.Pin.Tooltip = f.tr("固定定位条件") + " ⌘↵"
		terms, _ := gitread.DecodeTerms(find.Pinned)
		f.termChips(v, terms, true)
		if len(locate.terms) > 0 {
			v.More = append(v.More, f.item(f.tr("将定位条件转为过滤"), "history.search", historyMenuInput{Mode: "convert"}, locate.draftErr != nil, false))
		}
		switch locate.action {
		case "retry":
			v.Progress = f.tr("未完成")
			if locate.status == "canceled" {
				v.Progress = f.tr("已取消")
			}
			v.ProgressAction = f.control(f.tr("重试"), "refresh", "history.find", historyMenuInput{Mode: locate.action}, false, false)
			if locate.failure != "" {
				v.ProgressAction.Tooltip += " " + locate.failure
			}
		case "cancel":
			v.Progress = f.tr("搜索中…")
			v.ProgressAction = f.control(f.tr("取消定位"), "stop", "history.find", historyMenuInput{Mode: locate.action}, false, false)
		}
		if locate.incomplete() && count == 0 {
			v.FindStatus = ""
		}
	} else {
		if p.timeline.Draft().Kind() == gitread.ExpressionKind {
			v.Query.Value = ""
			v.Kind = "commit"
			v.Regexp = false
		}
		if p.timeline.Criteria().Kind == gitread.ExpressionKind && p.timeline.Criteria().Text != "" {
			v.Query.Placeholder = f.tr("继续添加条件…")
		}
		if v.Kind != "ref" && v.Kind != "code" {
			mode := "append"
			// Legacy queries still show the applied text inside the editable field.
			// Replacing that text must not silently add the previous value as a term.
			if p.timeline.Criteria().Text != "" && p.timeline.Criteria().Kind != gitread.ExpressionKind && !searchterm.IsExpression(v.Kind, v.Query.Value, v.Regexp) {
				mode = ""
			}
			if p.timeline.Draft().Term() != "" {
				mode = "replace"
			}
			v.Search = f.control(f.tr("搜索"), "search", "history.search", historyMenuInput{Mode: mode, Target: p.timeline.Draft().Term()}, false, false)
			v.ClearQuery = f.control(f.tr("清除历史搜索"), "close", "search.input", historyMenuInput{Query: cmdexec.Text("")}, false, false)
		}
		filter := p.historyFilter()
		if filter.action == "cancel" {
			v.Progress = f.tr("筛选中…")
			job := a.cancelArguments(p.jobRefs(f.owner)[pageHistorySlot])
			v.ProgressAction = f.control(f.tr("取消筛选"), "stop", "task.cancel", historyMenuInput{Job: job.Job, Generation: job.Generation, Repository: job.Repository, Page: job.Page}, false, false)
		} else if failed := filter.failure; failed != nil && filter.inline {
			label, tip := f.tr("重试失败查询"), failed.Error
			v.Progress = f.tr("筛选失败")
			if filter.status == "canceled" {
				v.Progress, label, tip = f.tr("已取消"), f.tr("重试"), f.tr("重试")
			}
			v.ProgressAction = f.control(label, "refresh", "page.query.retry", historyMenuInput{}, filter.action != "retry", false)
			v.ProgressAction.Tooltip = tip
		}
	}
	v.ShowRegexp = v.Kind != "ref" && v.Kind != "path" && v.Kind != "date"
	v.Expression = searchterm.IsExpression(v.Kind, v.Query.Value, v.Regexp) && ((v.LocateMode && p.timeline.Find().Editing == "") || (!v.LocateMode && p.timeline.Draft().Term() == ""))
	var syntax error
	if v.LocateMode {
		syntax = locate.draftErr
	} else if v.Expression {
		_, syntax = searchterm.Parse(v.Query.Value, p.timeline.Terms())
	}
	if syntax != nil {
		v.Search.Disabled = true
		v.Pin.Disabled = true
		v.SyntaxHint = f.tr(syntax.Error())
		v.FindStatus = ""
	}
	for _, word := range []string{"and", "or", "not", "(", ")", "expr", "regex"} {
		label := strings.ToUpper(word)
		if word == "expr" {
			label = f.tr("整行表达式")
		}
		if word == "regex" {
			label = f.tr("正则条件")
		}
		v.Kinds = append(v.Kinds, historyview.Choice{ID: "syntax:" + word, Label: label})
	}
	if v.Kind == "date" {
		v.Query.Placeholder = "2026-01-01..2026-01-31"
	}
	if v.Kind == "path" {
		v.Query.Placeholder = f.tr("文件路径")
	}
	if n := len(v.Conditions); n > 1 || n == 1 && !v.Conditions[0].Applied {
		label, icon := f.tr("收起已应用条件"), "up"
		if p.timeline.ConditionsHidden() {
			label, icon = fmt.Sprintf(f.tr("条件 · %d"), n), ""
		}
		v.HideConditions = f.control(label, icon, "layout.panel", historyMenuInput{Panel: "conditions", Visible: cmdexec.Bool(p.timeline.ConditionsHidden())}, false, false)
		if p.timeline.ConditionsHidden() {
			v.HideConditions.Tooltip = f.tr("展开已应用条件")
		}
	}
}

type UIHistorySearch struct {
	CanEdit       bool                  `json:"canEdit"`
	FilterStatus  string                `json:"filterStatus"`
	FilterAction  string                `json:"filterAction,omitempty"`
	Selection     string                `json:"selection,omitempty"`
	Pair          string                `json:"pair,omitempty"`
	SelectionMode string                `json:"selectionMode,omitempty"`
	SyntaxHint    string                `json:"syntaxHint,omitempty"`
	Terms         []gitread.HistoryTerm `json:"terms,omitempty"`
	Locate        []gitread.HistoryTerm `json:"locate,omitempty"`
	LocateStatus  string                `json:"locateStatus,omitempty"`
	LocateAction  string                `json:"locateAction,omitempty"`
	Incomplete    bool                  `json:"incomplete"`
	Stopped       bool                  `json:"stopped,omitempty"`
	Failure       string                `json:"failure,omitempty"`
	Paused        bool                  `json:"paused,omitempty"`
	Hidden        bool                  `json:"hidden,omitempty"`
	Loaded        int                   `json:"loaded"`
	Total         int                   `json:"total"`
	Retry         int                   `json:"retry,omitempty"`
	Edit          string                `json:"edit,omitempty"`
}

func historySearchState(s *session, p *page) *UIHistorySearch {
	if !hasHistory(p) || p.hasComparisonTable() {
		return nil
	}
	b := &p.enrich
	filter := p.historyFilter()
	v := &UIHistorySearch{CanEdit: filter.editable, FilterStatus: filter.status, FilterAction: filter.action, Terms: p.timeline.Terms(), Paused: s.suspension.Paused(), Edit: p.timeline.Draft().Term(), Hidden: b.state.Hidden(), Loaded: b.state.Progress().Done, Total: b.state.Progress().Total, Retry: b.state.Progress().Attempt}
	selected := p.timeline.SelectionForTerms("filter", v.Terms)
	find := p.timeline.Find()
	pinned, _ := gitread.DecodeTerms(find.Pinned)
	if find.Enabled {
		if other := p.timeline.SelectionForTerms("locate", pinned); other.Anchor >= 0 {
			selected = other
		}
	}
	if selected.Anchor >= 0 {
		v.Selection, v.Pair, v.SelectionMode = selected.RangeTarget(), selected.Pair, selected.Scope
	}
	if find.Enabled {
		l := p.historyLocate()
		v.Locate = slices.Clone(l.terms)
		v.LocateStatus, v.LocateAction = l.status, l.action
		v.Incomplete, v.Stopped, v.Failure = l.incomplete(), l.status == "canceled", l.failure
		if l.draftErr != nil {
			v.SyntaxHint = l.draftErr.Error()
		}
	} else {
		if searchterm.IsExpression(searchterm.KindID(p.timeline.Draft().Kind()), p.timeline.Draft().Text(), p.timeline.Draft().Regexp()) {
			if _, err := searchterm.Parse(p.timeline.Draft().Text(), v.Terms); err != nil {
				v.SyntaxHint = err.Error()
			}
		}
		v.Incomplete = v.SyntaxHint != "" || filter.inline && filter.status != "complete"
		if failed := filter.failure; failed != nil && filter.inline {
			v.Stopped = filter.status == "canceled"
			if !v.Stopped {
				v.Failure = failed.Error
			}
		}
	}
	return v
}
