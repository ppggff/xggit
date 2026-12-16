package app

import (
	"fmt"
	"strconv"
	"strings"
	"xggit/internal/gitread"
	"xggit/internal/historyview"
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
	selected := f.page.selectionForTerms(scope, terms)
	groups := termGroups(terms)
	copyAction := f.item(f.tr("复制搜索表达式"), "clipboard.copy", uiCommandArgs{Kind: "condition", Target: copyTarget}, false, false)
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
		click := f.control(label, "search", "search.input", uiCommandArgs{Target: "term:" + target}, false, false)
		if locate {
			click = f.control(label, "search", id, uiCommandArgs{Mode: "edit", Target: target}, false, false)
		}
		if locate == v.LocateMode {
			v.LastTerm = click
		}
		control := func(name, mode, icon string) historyview.Control {
			return f.control(name, icon, id, uiCommandArgs{Mode: mode, Target: target}, false, false)
		}
		menu := []historyview.MenuItem{f.item(f.tr("排除"), id, uiCommandArgs{Mode: "exclude", Target: target}, false, t.Exclude)}
		marked := selected.anchor >= 0 && i >= min(selected.anchor, selected.end) && i <= max(selected.anchor, selected.end)
		mark := f.item(f.tr("选择条件"), "search.input", uiCommandArgs{Target: "mark:" + scope + ":" + target}, false, false)
		if marked {
			menu = append(menu, f.item(f.tr("添加分组"), id, uiCommandArgs{Mode: "group", Target: selected.rangeTarget()}, false, false))
		}
		menu = append(menu, mark, copyAction)
		chip := historyview.Condition{Key: click.Key, Label: label, Accessible: label, Tooltip: label + " · " + f.tr("Shift 点击选择范围"), Icon: "search", Remove: control(f.tr("移除筛选条件：")+label, "remove", "close"), Menu: menu, Mark: mark.Key, Highlighted: marked}
		for _, g := range groups {
			if g.first != i && g.last != i {
				continue
			}
			target := g.target()
			groupMenu := []historyview.MenuItem{
				f.item(f.tr("取消分组"), id, uiCommandArgs{Mode: "ungroup", Target: target}, false, false),
				f.item(f.tr("排除整组"), id, uiCommandArgs{Mode: "negate-group", Target: target}, false, g.negative),
				f.item(f.tr("删除整组"), id, uiCommandArgs{Mode: "remove-group", Target: target}, false, false),
				copyAction,
			}
			marker := func(label string) historyview.GroupMark {
				item := f.item(label, "search.input", uiCommandArgs{Target: "pair:" + scope + ":" + target}, false, selected.pair == target)
				return historyview.GroupMark{Key: item.Key, Label: label, Active: item.Checked, Depth: g.depth, Menu: groupMenu}
			}
			if g.first == i {
				open := "("
				if g.negative {
					open = "NOT ("
				}
				chip.OpenGroups = append(chip.OpenGroups, marker(open))
			}
			if g.last == i {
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
func (a *App) historySearchBar(f *historyFrame, v *historyview.Values) {
	if v.LocalSearch {
		return
	}
	p := f.page
	if v.LocateMode {
		find := p.historyFind
		v.Kind, v.Regexp = find.Kind, find.Regexp
		if v.Kind == "" {
			v.Kind = "commit"
		}
		v.RegexpControl = f.control(f.tr("正则表达式"), "regex", "history.find", uiCommandArgs{Regexp: uiBool(!find.Regexp)}, false, find.Regexp)
		v.Pin = f.control("＋", "", "history.find", uiCommandArgs{Mode: "pin"}, strings.TrimSpace(find.Query) == "", false)
		v.Pin.Tooltip = f.tr("固定定位条件") + " ⌘↵"
		terms, _ := gitread.DecodeTerms(find.Pinned)
		f.termChips(v, terms, true)
		if len(findTerms(find)) > 0 {
			v.SearchMode = append(v.SearchMode, f.item(f.tr("将定位条件转为过滤"), "history.search", uiCommandArgs{Mode: "convert"}, false, false))
			if p.historyIndex != nil {
				scan := &p.scan
				switch {
				case scan.failure != "" || scan.stopped:
					v.Progress = f.tr("未完成")
					if scan.stopped {
						v.Progress = f.tr("已取消")
					}
					v.ProgressAction = f.control(f.tr("重试"), "refresh", "history.find", uiCommandArgs{Mode: "retry"}, false, false)
					v.ProgressAction.Tooltip = f.tr("重试") + " " + scan.failure
				case !scan.ready || scan.task.busy || scan.pending != "" || scan.step != "":
					v.Progress = f.tr("搜索中…")
					v.ProgressAction = f.control(f.tr("取消定位"), "stop", "history.find", uiCommandArgs{Mode: "cancel"}, false, false)
				}
				if v.Progress != "" && v.FindTarget == "" && len(p.historyFindResults().hits) == 0 {
					v.FindStatus = ""
				}
			}
		}
	} else {
		if p.queryKind == gitread.ExpressionKind {
			v.Query.Value = ""
			v.Kind = "commit"
			v.Regexp = false
		}
		if p.query.Kind == gitread.ExpressionKind && p.query.Text != "" {
			v.Query.Placeholder = f.tr("继续添加条件…")
		}
		if v.Kind != "ref" && v.Kind != "code" {
			mode := "append"
			// Legacy queries still show the applied text inside the editable field.
			// Replacing that text must not silently add the previous value as a term.
			if p.query.Text != "" && p.query.Kind != gitread.ExpressionKind && !expressionDraft(v.Kind, v.Query.Value, v.Regexp) {
				mode = ""
			}
			if p.editingTerm != "" {
				mode = "replace"
			}
			v.Search = f.control(f.tr("搜索"), "search", "history.search", uiCommandArgs{Mode: mode, Target: p.editingTerm}, false, false)
			v.ClearQuery = f.control(f.tr("清除历史搜索"), "close", "search.input", uiCommandArgs{Query: uiText("")}, false, false)
		}
		if p.historyJob.busy && p.filterRunning {
			v.Progress = f.tr("筛选中…")
			v.ProgressAction = f.control(f.tr("取消筛选"), "stop", "task.cancel", a.cancelArguments(p.jobRefs(f.owner)[pageHistorySlot]), false, false)
		} else if failed := failedQuery(p); failed != nil && p.filterRunning {
			label, tip := f.tr("重试失败查询"), failed.Error
			v.Progress = f.tr("筛选失败")
			if failed.Status == "interrupted" {
				v.Progress, label, tip = f.tr("已取消"), f.tr("重试"), f.tr("重试")
			}
			v.ProgressAction = f.control(label, "refresh", "page.query.retry", uiCommandArgs{}, retryQueryDisabled(p) != "", false)
			v.ProgressAction.Tooltip = tip
		}
	}
	v.ShowRegexp = v.Kind != "ref" && v.Kind != "path" && v.Kind != "date"
	v.Expression = expressionDraft(v.Kind, v.Query.Value, v.Regexp) && ((v.LocateMode && p.historyFind.Editing == "") || (!v.LocateMode && p.editingTerm == ""))
	if v.Expression {
		var base []gitread.HistoryTerm
		if v.LocateMode {
			base, _ = gitread.DecodeTerms(p.historyFind.Pinned)
		} else {
			base = p.query.Terms()
		}
		if _, err := parseHistoryExpression(v.Query.Value, base); err != nil {
			v.Search.Disabled = true
			v.Pin.Disabled = true
			v.SyntaxHint = f.tr(err.Error())
			v.FindStatus = ""
		}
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
	if len(v.Conditions) > 0 {
		v.Filters.Label = fmt.Sprintf(f.tr("条件 · %d"), len(v.Conditions))
	}
}

type UIHistorySearch struct {
	Selection     string                `json:"selection,omitempty"`
	Pair          string                `json:"pair,omitempty"`
	SelectionMode string                `json:"selectionMode,omitempty"`
	SyntaxHint    string                `json:"syntaxHint,omitempty"`
	Terms         []gitread.HistoryTerm `json:"terms,omitempty"`
	Locate        []gitread.HistoryTerm `json:"locate,omitempty"`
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
	v := &UIHistorySearch{Terms: p.query.Terms(), Paused: s.enrichmentPaused, Edit: p.editingTerm, Hidden: b.hidden, Loaded: b.done, Total: b.total, Retry: b.attempt}
	selected := p.selectionForTerms("filter", v.Terms)
	find := p.historyFind
	pinned, _ := gitread.DecodeTerms(find.Pinned)
	if find.Enabled {
		if other := p.selectionForTerms("locate", pinned); other.anchor >= 0 {
			selected = other
		}
	}
	if selected.anchor >= 0 {
		v.Selection, v.Pair, v.SelectionMode = selected.rangeTarget(), selected.pair, selected.scope
	}
	draftKind, text, re, base := commandSearchKindID(p.queryKind), p.queryText, p.searchRegexp, v.Terms
	if find.Enabled {
		draftKind, text, re, base = find.Kind, find.Query, find.Regexp, pinned
	}
	if expressionDraft(draftKind, text, re) {
		if _, err := parseHistoryExpression(text, base); err != nil {
			v.SyntaxHint = err.Error()
		}
	}
	if p.historyFind.Enabled {
		v.Locate = findTerms(p.historyFind)
		v.Incomplete = len(v.Locate) > 0 && (!p.scan.ready || p.scan.task.busy || p.scan.pending != "" || p.scan.step != "" || p.scan.failure != "")
		v.Stopped, v.Failure = p.scan.stopped, p.scan.failure
	} else {
		v.Incomplete = p.filterRunning && (p.historyJob.busy || p.failedQuery != nil)
		if failed := p.failedQuery; failed != nil && p.filterRunning && !p.historyJob.busy {
			v.Stopped = failed.Status == "interrupted"
			if !v.Stopped {
				v.Failure = failed.Error
			}
		}
	}
	v.Incomplete = v.Incomplete || v.SyntaxHint != ""
	return v
}
