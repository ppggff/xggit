package history

import (
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/historyorder"
	"xggit/internal/historyview"
	"xggit/internal/searchterm"
)

// FieldBinding asks the current page for the input's native lifetime.
type FieldBinding func(name, value, label, placeholder string) historyview.Field
type ToolbarSource struct {
	RecordFilter            string
	Remote                  bool
	Index                   *gitread.HistoryIndex
	LaneSpacing, HashLength int
}

func EditBlocked(local bool, filter FilterStatus) bool {
	return !local && !filter.Editable
}
func (controls Controls) Toolbar(v *historyview.Values, timeline State, source ToolbarSource, field FieldBinding, revision func() string, short func(string) string) {
	draft := timeline.Draft()
	v.Kind, v.Regexp = searchterm.KindID(draft.Kind()), draft.Regexp()
	v.Follow, v.FiltersOpen, v.ConditionsHidden = timeline.Follow(), timeline.FiltersOpen(), timeline.ConditionsHidden()
	v.ShowRegexp = draft.Kind() != "提交 ID / 引用"
	v.Count = timeline.CountLabel(source.Remote, source.Index, controls.Text)
	v.CountTooltip = timeline.CountDetail(v.Shallow, controls.Text)
	v.Scope = timeline.SearchScope(revision, controls.Text)
	v.Lanes = timeline.Lanes()
	v.GraphLaneSpacing = historyview.NormalizeGraphLaneSpacing(source.LaneSpacing)
	v.HashWidth = float32(min(180, max(80, source.HashLength*7)))
	v.FocusField = timeline.ConditionFocus()
	if v.FocusField == "text" {
		v.FocusField = "query"
	}
	v.Query = field("query", timeline.Draft().Text(), "历史搜索", "输入搜索内容，按 / 选择类型…")
	v.FindInputDisabled = controls.EditBlocked && v.LocateMode
	v.SearchMode = []historyview.MenuItem{
		controls.Item(controls.Text("过滤"), "history.find", MenuInput{Mode: "filter"}, false, !v.LocateMode),
		controls.Item(controls.Text("定位"), "history.find", MenuInput{Mode: "locate"}, false, v.LocateMode),
	}
	if timeline.ReferenceInput() {
		v.Query.Placeholder = controls.Text("提交 ID、分支或标签…")
	}
	if timeline.Draft().Kind() == "版本代码" {
		v.Query.Placeholder = controls.Text("搜索版本代码…")
		v.CodeRevision = short(revision())
	}
	v.Path = field("path", timeline.Draft().Filter().Path, "文件路径", "文件路径（可留空）")
	v.Since = field("since", timeline.Draft().Filter().Since, "起始日期", "起始日期")
	v.Until = field("until", timeline.Draft().Filter().Until, "结束日期", "结束日期")
	v.RecordFilter = field("search-records", source.RecordFilter, "筛选搜索记录", "筛选搜索记录…")
	for _, kind := range []string{"提交", "提交信息", "作者", "提交者", "提交 ID", "分支或标签", "文件路径", "日期范围", "代码变更", "提交 ID / 引用", "版本代码"} {
		if v.LocateMode && (kind == "提交 ID / 引用" || kind == "版本代码") {
			continue
		}
		label := kind
		if kind == "提交" {
			label = "综合"
		} else if kind == "提交 ID / 引用" {
			label = "跳转"
		}
		v.Kinds = append(v.Kinds, historyview.Choice{ID: searchterm.KindID(kind), Label: controls.Text(label)})
	}
}

func (controls Controls) SearchCommands(v *historyview.Values, timeline State, status MenuStatus) {
	v.Search = controls.Control(controls.Text("搜索"), "search", "history.search", MenuInput{}, false, false)
	clearID := "history.search"
	if timeline.ReferenceInput() || timeline.Draft().Kind() == "版本代码" {
		clearID = "search.input"
	}
	v.ClearQuery = controls.Control(controls.Text("清除历史搜索"), "close", clearID, MenuInput{Query: cmdexec.Text("")}, false, false)
	v.RegexpControl = controls.Control(controls.Text("正则表达式"), "regex", "search.input", MenuInput{Regexp: cmdexec.Bool(!timeline.Draft().Regexp())}, false, timeline.Draft().Regexp())
	v.Records = controls.Control(controls.Text("搜索记录与收藏"), "clock", "layout.panel", MenuInput{Panel: "search-records", Visible: cmdexec.Bool(!v.RecordsOpen)}, false, false)
	v.AddFilter = controls.Control(controls.Text("添加筛选"), "", "history.filter.add", MenuInput{Path: timeline.Draft().Filter().Path, Since: timeline.Draft().Filter().Since, Until: timeline.Draft().Filter().Until}, timeline.Draft().Filter() == (gitread.HistoryFilter{}), false)
	v.CloseFilters = controls.Control(controls.Text("关闭筛选条"), "close", "layout.panel", MenuInput{Panel: "filters", Visible: cmdexec.Bool(false)}, false, false)
	v.OnlyFileControl = controls.Control(controls.Text("详情仅看此文件"), "", "file.history.configure", MenuInput{OnlyFile: cmdexec.Bool(!v.OnlyFile)}, false, v.OnlyFile)
	v.FollowControl = controls.Control(controls.Text("追溯改名前的历史"), "", "file.history.configure", MenuInput{Follow: cmdexec.Bool(!timeline.Follow())}, false, timeline.Follow())
	orders, selected := historyorder.Choices(), OrderDefault(timeline)
	v.More = make([]historyview.MenuItem, 0, len(orders)+3)
	for _, order := range orders {
		v.More = append(v.More, controls.Item(controls.Text(order.Label), "history.order", MenuInput{Sort: order.Value}, false, order.Value == selected))
	}
	v.More = append(v.More, historyview.MenuItem{Separator: true}, controls.Item(controls.Text("路径与日期…"), "layout.panel", MenuInput{Panel: "filters", Visible: cmdexec.Bool(!timeline.FiltersOpen())}, false, timeline.FiltersOpen()), controls.Item(controls.Text("清除历史条件"), "history.filters.clear", MenuInput{}, false, false))
	v.ResultMenu = controls.ResultMenu(status)
}
