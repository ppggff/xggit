package history

import (
	"fmt"
	"strconv"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/historyview"
	"xggit/internal/searchterm"
)

func (controls Controls) TermChips(timeline State, v *historyview.Values, terms []gitread.HistoryTerm, locate bool) {
	id := "history.search"
	if locate {
		id = "history.find"
	}
	scope, copyTarget := "filter", "expression"
	if locate {
		scope, copyTarget = "locate", "locate-expression"
	}
	selected := timeline.SelectionForTerms(scope, terms)
	groups := searchterm.Groups(terms)
	copyAction := controls.Item(controls.Text("复制搜索表达式"), "clipboard.copy", MenuInput{Kind: "condition", Target: copyTarget}, false, false)
	for i, t := range terms {
		target := strconv.Itoa(i)
		label := controls.Text(t.Kind)
		if t.Kind == "提交" {
			label = controls.Text("综合")
		}
		if t.Regexp {
			label = ".* " + label
		}
		if t.Exclude {
			label = "NOT " + label
		}
		label += "：" + t.Text
		click := controls.Control(label, "search", "search.input", MenuInput{Target: "term:" + target}, false, false)
		if locate {
			click = controls.Control(label, "search", id, MenuInput{Mode: "edit", Target: target}, false, false)
		}
		if locate == v.LocateMode {
			v.LastTerm = click
		}
		control := func(name, mode, icon string) historyview.Control {
			return controls.Control(name, icon, id, MenuInput{Mode: mode, Target: target}, false, false)
		}
		menu := []historyview.MenuItem{controls.Item(controls.Text("排除"), id, MenuInput{Mode: "exclude", Target: target}, false, t.Exclude)}
		marked := selected.Anchor >= 0 && i >= min(selected.Anchor, selected.End) && i <= max(selected.Anchor, selected.End)
		mark := controls.Item(controls.Text("选择条件"), "search.input", MenuInput{Target: "mark:" + scope + ":" + target}, false, false)
		if marked {
			menu = append(menu, controls.Item(controls.Text("添加分组"), id, MenuInput{Mode: "group", Target: selected.RangeTarget()}, false, false))
		}
		menu = append(menu, mark, copyAction)
		chip := historyview.Condition{Key: click.Key, Disabled: click.Disabled, Label: label, Accessible: label, Tooltip: label + " · " + controls.Text("Shift 点击选择范围"), Icon: "search", Remove: control(controls.Text("移除筛选条件：")+label, "remove", "close"), Menu: menu, Mark: mark.Key, Highlighted: marked}
		for _, g := range groups {
			if g.First != i && g.Last != i {
				continue
			}
			target := g.Target()
			groupMenu := []historyview.MenuItem{
				controls.Item(controls.Text("取消分组"), id, MenuInput{Mode: "ungroup", Target: target}, false, false),
				controls.Item(controls.Text("排除整组"), id, MenuInput{Mode: "negate-group", Target: target}, false, g.Negative),
				controls.Item(controls.Text("删除整组"), id, MenuInput{Mode: "remove-group", Target: target}, false, false),
				copyAction,
			}
			marker := func(label string) historyview.GroupMark {
				item := controls.Item(label, "search.input", MenuInput{Target: "pair:" + scope + ":" + target}, false, selected.Pair == target)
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
			chip.Prefix = controls.Text("定位")
		}
		if i > 0 {
			join := "AND"
			if t.Or {
				join = "OR"
			}
			chip.Join = control(controls.Text(join), "join", "")
			chip.Join.Selected = t.Or
			chip.Join.Tooltip = controls.Text("同时满足两侧条件，点击切换为 OR")
			if t.Or {
				chip.Join.Tooltip = controls.Text("满足任一条件，点击切换为 AND")
			}
		}
		v.Conditions = append(v.Conditions, chip)
	}
}

func (controls Controls) SearchBar(timeline State, v *historyview.Values, locate LocateView, count int, filter FilterStatus, cancel func() MenuInput) {
	if v.LocalSearch {
		return
	}

	if v.LocateMode {
		find := timeline.Find()
		v.Kind, v.Regexp = find.Kind, find.Regexp
		if v.Kind == "" {
			v.Kind = "commit"
		}
		v.RegexpControl = controls.Control(controls.Text("正则表达式"), "regex", "history.find", MenuInput{Regexp: cmdexec.Bool(!find.Regexp)}, false, find.Regexp)
		v.Pin = controls.Control("＋", "", "history.find", MenuInput{Mode: "pin"}, strings.TrimSpace(find.Query) == "", false)
		v.Pin.Tooltip = controls.Text("固定定位条件") + " ⌘↵"
		terms, _ := gitread.DecodeTerms(find.Pinned)
		controls.TermChips(timeline, v, terms, true)
		if locate.HasTerms() {
			v.More = append(v.More, controls.Item(controls.Text("将定位条件转为过滤"), "history.search", MenuInput{Mode: "convert"}, locate.DraftError() != nil, false))
		}
		switch locate.Action {
		case "retry":
			v.Progress = controls.Text("未完成")
			if locate.Status == "canceled" {
				v.Progress = controls.Text("已取消")
			}
			v.ProgressAction = controls.Control(controls.Text("重试"), "refresh", "history.find", MenuInput{Mode: locate.Action}, false, false)
			if locate.Failure != "" {
				v.ProgressAction.Tooltip += " " + locate.Failure
			}
		case "cancel":
			v.Progress = controls.Text("搜索中…")
			v.ProgressAction = controls.Control(controls.Text("取消定位"), "stop", "history.find", MenuInput{Mode: locate.Action}, false, false)
		}
		if locate.Incomplete() && count == 0 {
			v.FindStatus = ""
		}
	} else {
		if timeline.Draft().Kind() == gitread.ExpressionKind {
			v.Query.Value = ""
			v.Kind = "commit"
			v.Regexp = false
		}
		if timeline.Criteria().Kind == gitread.ExpressionKind && timeline.Criteria().Text != "" {
			v.Query.Placeholder = controls.Text("继续添加条件…")
		}
		if v.Kind != "ref" && v.Kind != "code" {
			mode := "append"
			// Legacy queries still show the applied text inside the editable field.
			// Replacing that text must not silently add the previous value as a term.
			if timeline.Criteria().Text != "" && timeline.Criteria().Kind != gitread.ExpressionKind && !searchterm.IsExpression(v.Kind, v.Query.Value, v.Regexp) {
				mode = ""
			}
			if timeline.Draft().Term() != "" {
				mode = "replace"
			}
			v.Search = controls.Control(controls.Text("搜索"), "search", "history.search", MenuInput{Mode: mode, Target: timeline.Draft().Term()}, false, false)
			v.ClearQuery = controls.Control(controls.Text("清除历史搜索"), "close", "search.input", MenuInput{Query: cmdexec.Text("")}, false, false)
		}

		if filter.Action == "cancel" {
			v.Progress = controls.Text("筛选中…")

			v.ProgressAction = controls.Control(controls.Text("取消筛选"), "stop", "task.cancel", cancel(), false, false)
		} else if failed := filter.Failure; failed != nil && filter.Inline {
			label, tip := controls.Text("重试失败查询"), failed.Error
			v.Progress = controls.Text("筛选失败")
			if filter.Status == "canceled" {
				v.Progress, label, tip = controls.Text("已取消"), controls.Text("重试"), controls.Text("重试")
			}
			v.ProgressAction = controls.Control(label, "refresh", "page.query.retry", MenuInput{}, filter.Action != "retry", false)
			v.ProgressAction.Tooltip = tip
		}
	}
	v.ShowRegexp = v.Kind != "ref" && v.Kind != "path" && v.Kind != "date"
	v.Expression = searchterm.IsExpression(v.Kind, v.Query.Value, v.Regexp) && ((v.LocateMode && timeline.Find().Editing == "") || (!v.LocateMode && timeline.Draft().Term() == ""))
	var syntax error
	if v.LocateMode {
		syntax = locate.DraftError()
	} else if v.Expression {
		_, syntax = searchterm.Parse(v.Query.Value, timeline.Terms())
	}
	if syntax != nil {
		v.Search.Disabled = true
		v.Pin.Disabled = true
		v.SyntaxHint = controls.Text(syntax.Error())
		v.FindStatus = ""
	}
	for _, word := range []string{"and", "or", "not", "(", ")", "expr", "regex"} {
		label := strings.ToUpper(word)
		if word == "expr" {
			label = controls.Text("整行表达式")
		}
		if word == "regex" {
			label = controls.Text("正则条件")
		}
		v.Kinds = append(v.Kinds, historyview.Choice{ID: "syntax:" + word, Label: label})
	}
	if v.Kind == "date" {
		v.Query.Placeholder = "2026-01-01..2026-01-31"
	}
	if v.Kind == "path" {
		v.Query.Placeholder = controls.Text("文件路径")
	}
	if n := len(v.Conditions); n > 1 || n == 1 && !v.Conditions[0].Applied {
		label, icon := controls.Text("收起已应用条件"), "up"
		if timeline.ConditionsHidden() {
			label, icon = fmt.Sprintf(controls.Text("条件 · %d"), n), ""
		}
		v.HideConditions = controls.Control(label, icon, "layout.panel", MenuInput{Panel: "conditions", Visible: cmdexec.Bool(timeline.ConditionsHidden())}, false, false)
		if timeline.ConditionsHidden() {
			v.HideConditions.Tooltip = controls.Text("展开已应用条件")
		}
	}
}

type SearchSummary struct {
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

// SearchSummary is shared by the CLI and the UI state query. Reading a
// summary does not start a locate scan or submit a draft.
func (timeline State) SearchSummary(filter FilterStatus, enrichment Enrichment, paused bool, locate func() LocateView) *SearchSummary {
	progress := enrichment.Progress()
	v := &SearchSummary{CanEdit: filter.Editable, FilterStatus: filter.Status, FilterAction: filter.Action, Terms: timeline.Terms(), Paused: paused, Edit: timeline.Draft().Term(), Hidden: enrichment.Hidden(), Loaded: progress.Done, Total: progress.Total, Retry: progress.Attempt}
	selected := timeline.SelectionForTerms("filter", v.Terms)
	find := timeline.Find()
	pinned, _ := gitread.DecodeTerms(find.Pinned)
	if find.Enabled {
		if other := timeline.SelectionForTerms("locate", pinned); other.Anchor >= 0 {
			selected = other
		}
	}
	if selected.Anchor >= 0 {
		v.Selection, v.Pair, v.SelectionMode = selected.RangeTarget(), selected.Pair, selected.Scope
	}
	if find.Enabled {
		l := locate()
		v.Locate = l.Terms()
		v.LocateStatus, v.LocateAction = l.Status, l.Action
		v.Incomplete, v.Stopped, v.Failure = l.Incomplete(), l.Status == "canceled", l.Failure
		if l.DraftError() != nil {
			v.SyntaxHint = l.DraftError().Error()
		}
	} else {
		if searchterm.IsExpression(searchterm.KindID(timeline.Draft().Kind()), timeline.Draft().Text(), timeline.Draft().Regexp()) {
			if _, err := searchterm.Parse(timeline.Draft().Text(), v.Terms); err != nil {
				v.SyntaxHint = err.Error()
			}
		}
		v.Incomplete = v.SyntaxHint != "" || filter.Inline && filter.Status != "complete"
		if failed := filter.Failure; failed != nil && filter.Inline {
			v.Stopped = filter.Status == "canceled"
			if !v.Stopped {
				v.Failure = failed.Error
			}
		}
	}
	return v
}
