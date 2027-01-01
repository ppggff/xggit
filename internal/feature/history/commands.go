package history

import (
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/historyorder"
)

const (
	undoFilter    feature.Undo = "filter"
	undoScope     feature.Undo = "scope"
	undoCondition feature.Undo = "condition"
)

// Host supplies the applied projection, coordinates a read with other
// features and persists the application-wide graph preference.
type Host interface {
	feature.Host
	Conditions() Conditions
	SelectionPage(SelectRequest) (Projection, map[string]bool, error)
	InstallSelection(*Choice) (feature.Intent[Host], error)
	Coordinate(Plan) (feature.Intent[Host], error)
	LaneSpacing() int
	SetSpacing(*cmdexec.Execution, Spacing) error
}

func Feature() feature.Feature[Host] {
	str := func(name, title string, required bool) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string", Required: required}
	}
	choice := func(name, title string, values ...string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string", Required: true, Enum: values}
	}

	text := func(name, title string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string"}
	}
	mode := text("mode", "选择方式")
	mode.Required = true
	mode.Enum = []string{"replace", "all", "clear", "toggle", "range", "ranges"}
	op := text("operation", "区间操作")
	op.Enum = []string{"replace", "add", "remove"}
	ranges := feature.Parameter{Name: "ranges", Title: "区间操作数组", Type: "object[]", Fields: []feature.Parameter{feature.From(text("first", "起点提交"), feature.FromCommit), feature.From(text("last", "终点提交"), feature.FromCommit), op}}

	return feature.Feature[Host]{Name: "history", Inverses: []feature.Inverse{Inverse{}, Inverse{scope: true}}, Policies: []feature.UndoPolicy{{ID: undoFilter, Kinds: []string{"filter"}, Condition: "当前历史条件实际变化且主历史读取成功后；新建结果页不产生此撤销项"}, {ID: undoScope, Kinds: []string{"filter", "scope"}, Condition: "引用范围实际变化且主历史读取成功后；同时应用了被取代的筛选时撤销筛选"}, {ID: undoCondition, Kinds: []string{"filter", "scope"}, Condition: "仅移除引用条件时撤销引用范围；其它条件变化撤销筛选，均等待主历史读取成功"}}, Parts: []feature.Part{
		feature.NewPart("AppSavedPage", Restore), feature.NewPart("AppPageInputs", RestoreInputs), feature.NewPart("AppPageReading", RestoreReading),
	}, Rules: rules(), Commands: []feature.Command[Host]{
		feature.NewCommand(feature.Definition{Availability: feature.AvailableBase, State: feature.StateHistory, Result: feature.ResultSelection, Admission: feature.AdmitForeground, ID: "history.select", Target: feature.TargetPolicy{Page: feature.NamedPage}, Exports: feature.HistoryExports(), Title: "选择历史提交", Parameters: []feature.Parameter{
			mode, text("repository", "仓库 ID"), text("page", "页面 ID"), text("projectionToken", "历史行版本"), text("selectionToken", "选集版本"),
			{Name: "commits", Title: "提交数组", Type: "string[]"}, feature.From(text("target", "提交 ID"), feature.FromCommit), feature.From(text("first", "起点提交"), feature.FromCommit), feature.From(text("last", "终点提交"), feature.FromCommit), op, ranges, feature.From(text("cursor", "焦点提交"), feature.FromCommit),
		}, Action: "select-commit"}, selectRows),
		feature.NewCommand(feature.Definition{ID: "history.columns", Candidate: true, Title: "设置历史列布局", Action: "layout", Needs: feature.NeedsPage, Availability: feature.AvailableBase, State: feature.StateTabLayout, Result: feature.ResultReading, Admission: feature.AdmitExplicitOwner, Parameters: feature.ColumnParameters("历史")}, arrange),
		feature.NewCommand(feature.Definition{ID: "history.graph.spacing", Title: "设置分支图间距", Action: "settings", Needs: feature.NeedsNothing, Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateSettings, Result: feature.ResultAuxiliary, ApplicationControl: true, Parameters: []feature.Parameter{str("value", "分支线间距（16–48 点）", true)}}, spacing),
		feature.NewCommand(feature.Definition{ID: "history.fold", Candidate: true, Title: "折叠或展开历史图", Action: "graph-fold", Needs: feature.NeedsPage, Admission: feature.AdmitExplicitOwner, Availability: availableFold, State: feature.StateHistory, Result: feature.ResultReading, Parameters: []feature.Parameter{choice("mode", "历史图操作", "collapse", "expand", "collapse-all", "expand-all", "reveal"), feature.From(str("target", "合并提交完整 ID", false), feature.FromCommit), str("repository", "仓库身份", false), str("page", "页面 ID", false), str("projectionToken", "历史行版本", false)}}, prepareHistoryFold),
		feature.NewCommand(feature.Definition{ID: "history.latest", Exports: feature.HistoryExports(), Candidate: true, Title: "定位主历史首条提交", Action: "locate", Needs: feature.NeedsRepository, Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateHistory, Result: feature.ResultSelection, Async: true, Parameters: []feature.Parameter{str("repository", "仓库 ID", false), str("page", "页面 ID", false)}}, prepareHistoryLatest),
		feature.NewCommand(feature.Definition{ID: "history.locate", Target: feature.TargetPolicy{Page: feature.NamedPage}, Exports: feature.HistoryExports(), Candidate: true, Title: "定位引用或提交", Action: "locate", Needs: feature.NeedsRepository, Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateHistory, Result: feature.ResultSelection, Async: true, Parameters: []feature.Parameter{feature.From(str("target", "引用或提交", true), feature.FromCommit), str("repository", "仓库 ID", false), str("page", "页面 ID", false), str("worktree", "工作区路径", false), feature.From(str("revision", "预期提交 ID", false), feature.FromCommit)}}, prepareHistoryLocate),
		feature.NewCommand(feature.Definition{ID: "history.search", Sequence: feature.Grouped, Group: feature.GroupCondition{Argument: "kind", Check: CheckReversibleSearch}, Exports: feature.HistoryExports(), Title: "执行搜索", Action: "search", Needs: feature.NeedsPage, Admission: feature.AdmitExplicitOwner, Availability: availableInput, State: feature.StateHistory, Result: feature.ResultSelection, Async: true, Undo: undoFilter, Parameters: []feature.Parameter{feature.Parameter{Name: "mode", Title: "条件操作", Type: "string", Enum: []string{"set", "append", "replace", "remove", "exclude", "join", "convert", "group", "ungroup", "negate-group", "remove-group", "expression"}}, str("target", "条件序号", false), feature.Parameter{Name: "scope", Title: "有效条件编辑", Type: "string", Enum: []string{"effective"}}, feature.Parameter{Name: "join", Title: "指定连接词", Type: "string", Enum: []string{"and", "or"}}, str("query", "搜索内容", false), feature.Parameter{Name: "kind", Title: "搜索类型", Type: "string", Enum: []string{"commit", "message", "author", "committer", "pickaxe", "ref", "code", "hash", "branch", "path", "date"}}, feature.Parameter{Name: "regexp", Title: "正则表达式", Type: "boolean"}, str("repository", "仓库 ID", false), str("page", "页面 ID", false)}}, prepareHistorySearch),
		feature.NewCommand(feature.Definition{ID: "history.background", Candidate: true, Title: "历史后台补全", Action: "layout", Needs: feature.NeedsPage, Admission: feature.AdmitResolved, Availability: feature.AvailablePresentation, State: feature.StateHistory, Result: feature.ResultReading, Parameters: []feature.Parameter{choice("mode", "操作", "pause", "resume", "hide", "retry"), str("generation", "任务代次", false), str("repository", "仓库 ID", false), str("page", "页面 ID", false)}}, prepareHistoryBackground),
		feature.NewCommand(feature.Definition{ID: "history.find", Candidate: true, Title: "定位历史列表中的匹配项", Action: "search", Needs: feature.NeedsPage, Admission: feature.AdmitResolved, Availability: feature.AvailablePresentation, State: feature.StateHistory, Result: feature.ResultReading, Parameters: []feature.Parameter{feature.Parameter{Name: "mode", Title: "搜索模式", Type: "string", Enum: []string{"filter", "locate", "set", "clear", "step", "pin", "edit", "append", "replace", "remove", "exclude", "join", "group", "ungroup", "negate-group", "remove-group", "expression", "retry", "cancel", "discard"}}, str("target", "条件序号", false), feature.Parameter{Name: "scope", Title: "有效条件编辑", Type: "string", Enum: []string{"effective"}}, feature.Parameter{Name: "join", Title: "指定连接词", Type: "string", Enum: []string{"and", "or"}}, feature.Parameter{Name: "kind", Title: "定位类型", Type: "string", Enum: []string{"commit", "message", "author", "committer", "hash", "branch", "path", "date", "pickaxe"}}, feature.Parameter{Name: "regexp", Title: "正则表达式", Type: "boolean"}, str("query", "定位内容", false), feature.Parameter{Name: "direction", Title: "移动方向", Type: "string", Enum: []string{"previous", "next"}}, str("repository", "仓库 ID", false), str("page", "页面 ID", false)}}, prepareHistoryFind),
		feature.NewCommand(feature.Definition{ID: "history.filter.add", Sequence: feature.Grouped, Candidate: true, Title: "添加路径与时间条件", Action: "filter", Needs: feature.NeedsPage, Admission: feature.AdmitExplicitOwner, Availability: availableInput, State: feature.StateHistory, Result: feature.ResultReading, Async: true, Undo: undoFilter, Parameters: []feature.Parameter{feature.From(str("path", "路径", false), feature.FromPath), str("since", "起始时间", false), str("until", "结束时间", false)}}, prepareHistoryFilterAdd),
		feature.NewCommand(feature.Definition{ID: "history.filters.clear", Sequence: feature.Grouped, Candidate: true, Title: "清除历史条件", Action: "filter", Needs: feature.NeedsPage, Admission: feature.AdmitExplicitOwner, Availability: availableInput, State: feature.StateHistory, Result: feature.ResultReading, Async: true, Undo: undoFilter}, prepareHistoryFiltersClear),
		feature.NewCommand(feature.Definition{ID: "history.scope", Target: feature.TargetPolicy{Page: feature.NamedPage}, Sequence: feature.Grouped, Exports: feature.PageExports(), Candidate: true, Title: "设置历史引用范围", Action: "scope", Needs: feature.NeedsRepository, Admission: feature.AdmitExplicitOwner, Availability: availableScope, State: feature.StateHistory, Result: feature.ResultReading, Async: true, Undo: undoScope, Parameters: []feature.Parameter{choice("mode", "引用范围操作", "only", "include", "hide", "restore", "all"), str("target", "完整引用名称", false), feature.Parameter{Name: "enabled", Title: "包含或隐藏", Type: "boolean"}, str("repository", "仓库身份", false), str("page", "页面 ID", true)}}, prepareHistoryScope),
		feature.NewCommand(feature.Definition{ID: "history.order", Candidate: true, Title: "设置历史排序", Action: "filter", Needs: feature.NeedsPage, Admission: feature.AdmitExplicitOwner, Availability: feature.AvailableBase, State: feature.StateHistory, Result: feature.ResultReading, Async: true, Undo: undoFilter, Parameters: []feature.Parameter{choice("sort", "历史顺序", historyorder.Values()...), str("repository", "仓库身份", false), str("page", "页面 ID", false)}}, prepareHistoryOrder),
		feature.NewCommand(feature.Definition{ID: "history.load", Candidate: true, Title: "加载历史", Action: "load-history", Needs: feature.NeedsPage, Admission: feature.AdmitExplicitOwner, Availability: availableLoad, State: feature.StateHistory, Result: feature.ResultReading, Async: true, Parameters: []feature.Parameter{choice("mode", "加载方式", "next", "all"), str("repository", "仓库身份", false), str("page", "页面 ID", false)}}, prepareHistoryLoad),
		feature.NewCommand(feature.Definition{ID: "history.condition.remove", Sequence: feature.Grouped, Candidate: true, Title: "移除历史条件", Action: "filter", Needs: feature.NeedsPage, Admission: feature.AdmitExplicitOwner, Availability: feature.AvailableBase, State: feature.StateHistory, Result: feature.ResultReading, Async: true, Undo: undoCondition, Parameters: []feature.Parameter{str("target", "条件键或 all", true), str("repository", "仓库身份", false), str("page", "页面 ID", false)}}, prepareHistoryConditionRemove),
		feature.NewCommand(feature.Definition{ID: "history.main", Target: feature.TargetPolicy{Page: feature.NoPageAddress}, Exports: feature.PageExports(), Candidate: true, Title: "回到主历史", Action: "switch-page", Needs: feature.NeedsRepository, Admission: feature.AdmitExplicitOwner, Availability: feature.AvailableBase, State: feature.StateHistory, Result: feature.ResultReading}, prepareHistoryMain),
		feature.NewCommand(feature.Definition{ID: "search.navigate", Exports: feature.HistoryExports(), Candidate: true, Title: "上一个或下一个结果", Action: "search-navigation", Needs: feature.NeedsPage, Admission: feature.AdmitResolved, Availability: feature.AvailableResult, SharedResults: true, State: feature.StateHistory, Result: feature.ResultSelection, Async: true, Parameters: []feature.Parameter{choice("direction", "移动方向", "previous", "next"), str("repository", "仓库 ID", false), str("page", "页面 ID", false), str("projectionToken", "结果列表版本", false), str("selectionToken", "结果选集版本", false)}}, prepareSearchNavigate),
		feature.NewCommand(feature.Definition{ID: "file.history.configure", Candidate: true, Title: "文件历史选项", Action: "layout", Needs: feature.NeedsPage, Admission: feature.AdmitExplicitOwner, Availability: feature.AvailablePresentation, State: feature.StateFileReading, Result: feature.ResultReading, Async: true, Parameters: []feature.Parameter{feature.Parameter{Name: "onlyFile", Title: "仅此文件", Type: "boolean"}, feature.Parameter{Name: "follow", Title: "跟随重命名", Type: "boolean"}, str("repository", "仓库 ID", false), str("page", "页面 ID", false)}}, prepareFileHistoryConfigure),
		feature.NewCommand(feature.Definition{ID: "history.related.open", Candidate: true, Title: "在新标签页查看相关分支 / tag", Action: "new-search-tab", Needs: feature.NeedsPage, Admission: feature.AdmitExplicitOwner, Availability: feature.AvailableBase, State: feature.StateWorkspace, Result: feature.ResultRepository, Async: true, Parameters: []feature.Parameter{feature.From(str("target", "完整提交 ID", true), feature.FromCommit), str("repository", "仓库身份", false), str("page", "页面 ID", false)}}, prepareHistoryRelatedOpen),
		feature.NewCommand(feature.Definition{ID: "identity.search", Candidate: true, Title: "搜索提交身份", Action: "search", Needs: feature.NeedsPage, Admission: feature.AdmitExplicitOwner, Availability: feature.AvailableBase, State: feature.StateWorkspace, Result: feature.ResultRepository, Async: true, Undo: undoFilter, Parameters: []feature.Parameter{feature.Parameter{Name: "kind", Title: "身份类型", Type: "string", Required: true, Enum: []string{"author", "committer"}}, str("query", "身份搜索内容", false), feature.From(str("target", "提交 ID", false), feature.FromCommit), str("name", "显示姓名", false), feature.Parameter{Name: "mode", Title: "搜索位置", Type: "string", Enum: []string{"current", "new"}}, str("repository", "仓库身份", false), str("page", "页面 ID", false)}}, prepareIdentitySearch),
	}}
}

func selectRows(h Host, args SelectRequest) (feature.Intent[Host], error) {
	selected, err := args.Resolve(h.SelectionPage)
	if err != nil {
		return nil, err
	}
	return h.InstallSelection(selected)
}
