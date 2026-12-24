package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/feature/about"
)

type commandDefinition struct {
	handler     commandHandler
	formalRoute commandRoute
	contract    commandContract
	admission   feature.Admission
	undo        commandUndo
	UICommandSpec
	repository, page, async bool
	action                  string
}

func buildCommandDefinitions() []commandDefinition {
	str := func(name, title string, required bool) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string", Required: required}
	}
	boolean := func(name, title string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "boolean", Required: true}
	}
	choice := func(name, title string, values ...string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string", Required: true, Enum: values}
	}
	def := func(id string, handler commandHandler, admission feature.Admission, undo commandUndo, contract commandContract, title, action string, repo, page, async bool, args ...feature.Parameter) commandDefinition {
		return commandDefinition{handler: handler, contract: contract, admission: admission, undo: undo, UICommandSpec: UICommandSpec{ID: id, Title: title, Parameters: args}, repository: repo, page: page, async: async, action: action}
	}
	out := []commandDefinition{
		def("markdown.diagram", handleReadLifecycle, feature.AdmitResolved, undoNone, contract(availableBase, stateFileReading, feature.ResultReading), "设置图表显示模式", "layout", true, true, false, str("target", "图表块索引", true), choice("mode", "显示模式", "graph", "source"), str("revision", "图表内容摘要", false), str("repository", "仓库身份", false), str("page", "页面 ID", false)),
		def("layout.resize", handleReadLifecycle, feature.AdmitResolved, undoNone, contract(availableBase, stateWorkspace, feature.ResultReading), "设置分隔区域尺寸", "layout", false, false, false, choice("panel", "区域", "sidebar", "history", "files", "search-results", "diff-sides", "commit-info"), str("value", "尺寸或百分比", true), str("repository", "仓库身份", false), str("page", "页面 ID", false)),
		def("layout.reset", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availableBase, stateTabLayout, feature.ResultReading), "恢复此类标签的默认布局", "layout", true, true, false, str("repository", "仓库身份", true), str("page", "页面 ID", true)),
		def("reader.control", handleReader, feature.AdmitForeground, undoNone, contract(availableBase, stateReader, feature.ResultReader), "操作已加载的阅读区域", "content-reading", false, false, false, choice("scope", "阅读区域", "page", "diagnostic", "definition", "command-output"), choice("mode", "阅读操作", "find.open", "find.edit", "find.seed", "find.selection", "find", "find.move", "find.close", "find.all", "goto", "goto.apply", "goto.close", "folds.set"), str("folds", "折叠范围 JSON", false), str("target", "文本侧", false), str("source", "编辑器来源", false), str("repository", "仓库身份", false), str("page", "页面 ID", false), str("projectionToken", "阅读内容版本", false), str("query", "查找文本", false), str("line", "行[:列]", false), feature.Parameter{Name: "direction", Title: "匹配方向", Type: "string", Enum: []string{"next", "previous"}}, feature.Parameter{Name: "caseSensitive", Title: "区分大小写", Type: "boolean"}, feature.Parameter{Name: "wholeWord", Title: "全词匹配", Type: "boolean"}, feature.Parameter{Name: "regexp", Title: "正则表达式", Type: "boolean"}, feature.Parameter{Name: "inSelection", Title: "仅选中范围", Type: "boolean"}),
		def("automation.configure", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateSettings, feature.ResultAuxiliary), "设置本机 CLI 连接", "settings", false, false, false, feature.Parameter{Name: "enabled", Title: "启用本机 CLI 连接", Type: "boolean"}),
		def("automation.report", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateSettings, feature.ResultAuxiliary), "管理 CLI 使用报告", "settings", false, false, false, choice("kind", "报告操作", "show", "hide", "clear")),
		def("automation.context", handleQueryAutomationContext, feature.AdmitForeground, undoNone, contract(availableObservation, stateObservation, feature.ResultObservation), "查询已加载阅读上下文", "settings", false, false, false, str("run", "应用运行标识", true), str("repository", "仓库身份", true), str("page", "页面 ID", true), choice("mode", "上下文类型", "summary", "commit", "file", "diff-old", "diff-new"), str("revision", "正文版本", false), str("line", "起始行", false), str("count", "读取行数", false)),
		def("automation.status", handleQueryAutomationStatus, feature.AdmitForeground, undoNone, contract(availableObservation, stateObservation, feature.ResultObservation), "查询本机 CLI 连接", "settings", false, false, false),
		def("commands.sequence.cancel", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateCommandPanel, feature.ResultDefinitions), "取消组合运行", "command-sequence", false, false, false, str("target", "组合执行 ID", true)),
		def("commands.sequence.result", handleQueryCommandsSequenceResult, feature.AdmitForeground, undoNone, contract(availableObservation, stateObservation, feature.ResultObservation), "查询组合运行", "command-sequence", false, false, false, str("target", "组合执行 ID", true)),
		historySelectionDefinition(),
		def("history.graph.spacing", handleGraphSpacing, feature.AdmitResolved, undoNone, contract(availableBase, stateSettings, feature.ResultAuxiliary), "设置分支图间距", "settings", false, false, false, str("value", "分支线间距（16–48 点）", true)),
		def("interface.zoom", handleInterfaceZoom, feature.AdmitResolved, undoNone, contract(availableBase, stateSettings, feature.ResultAuxiliary), "界面缩放", "settings", false, false, false, choice("direction", "缩放方式", "in", "out", "reset")),
		historyColumnsDefinition(), filesColumnsDefinition(), blameColumnsDefinition(), searchColumnsDefinition(),
		def("commands.library.open", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateCommandPanel, feature.ResultAuxiliary), "命令库", "open-panel", false, false, false, str("target", "命令 ID", false), str("query", "搜索命令", false), feature.Parameter{Name: "kind", Title: "命令类型", Type: "string", Enum: []string{"all", "action", "query", "preset", "composite"}}, feature.Parameter{Name: "source", Title: "命令来源", Type: "string", Enum: []string{"all", "builtin", "user", "archived"}}, str("projectionToken", "命令库版本", false)),
		def("commands.library.filter", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateCommandPanel, feature.ResultAuxiliary), "筛选命令库", "command-library", false, false, false, str("query", "搜索命令", false), feature.Parameter{Name: "kind", Title: "命令类型", Type: "string", Enum: []string{"all", "action", "query", "preset", "composite"}}, feature.Parameter{Name: "source", Title: "命令来源", Type: "string", Enum: []string{"all", "builtin", "user", "archived"}}, str("projectionToken", "命令库版本", false)),
		def("commands.library.select", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateCommandPanel, feature.ResultAuxiliary), "选择库中命令", "command-library", false, false, false, str("target", "命令 ID", true), str("projectionToken", "命令库版本", false)),
		settingsDraftDefinition(),
		def("navigation.open", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateNavigator, feature.ResultAuxiliary), "快速跳转", "open-panel", false, false, false),
		def("navigation.input", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateNavigator, feature.ResultAuxiliary), "编辑快速跳转", "navigator-input", false, false, false, str("query", "跳转输入", false), feature.Parameter{Name: "category", Title: "跳转类型", Type: "string", Enum: navigatorCategories}, str("projectionToken", "跳转候选版本", false)),
		def("navigation.select", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateNavigator, feature.ResultAuxiliary), "选择跳转候选", "navigator-select", false, false, false, str("target", "跳转候选 ID", false), feature.Parameter{Name: "direction", Title: "移动方向", Type: "string", Enum: []string{"next", "previous"}}, str("projectionToken", "跳转候选版本", false)),
		def("commands.form", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateCommandPanel, feature.ResultAuxiliary), "编辑命令表单", "command-form", false, false, false, choice("mode", "表单操作", "select", "edit"), str("target", "命令 ID", false), feature.Parameter{Name: "fields", Title: "参数草稿", Type: "object[]", Fields: []feature.Parameter{str("name", "参数名", true), str("value", "草稿值", true)}}, str("projectionToken", "表单版本", false)),
		def("panel.close", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateCommandPanel, feature.ResultAuxiliary), "关闭辅助面板", "close-panel", false, false, false, choice("panel", "面板", "activity", "commands", "command-library", "catalog", "settings", "message", "operations", "navigator", "export-notice", "notification", "ssh", "updates", "diagnostics", "about"), str("projectionToken", "原面板或通知身份", false)),
		def("notification.history", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateCommandPanel, feature.ResultAuxiliary), "管理通知记录", "notification", false, false, false, choice("mode", "通知操作", "read", "clear-read"), str("projectionToken", "通知记录版本", true)),
		def("message.open", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateCommandPanel, feature.ResultAuxiliary), "完整提交信息", "open-message", false, false, false, str("target", "已读取的完整提交 ID", true), str("repository", "仓库身份", false), str("page", "页面 ID", false)),
		def("results.export", handleExport, feature.AdmitResolved, undoNone, contract(availableBase, stateExternalOutput, feature.ResultExternal), "保存历史或搜索结果", "export", true, true, true, choice("mode", "导出范围", "all", "selected"), choice("format", "导出格式", "csv", "json"), str("repository", "仓库身份", false), str("page", "页面 ID", false), str("projectionToken", "结果版本", false), str("selectionToken", "选集版本", false)),
		def("artifact.export", handleExport, feature.AdmitResolved, undoNone, contract(availableBase, stateExternalOutput, feature.ResultExternal), "保存 Diff 或 Patch", "export", true, true, true, str("repository", "仓库身份", false), str("page", "页面 ID", false), str("revision", "预期内容摘要", false)),
		def("clipboard.copy", handleClipboard, feature.AdmitResolved, undoNone, contract(availableBase, stateExternalOutput, feature.ResultExternal), "复制查看内容", "copy", false, false, false, feature.Parameter{Name: "scope", Title: "复制来源", Type: "string", Enum: []string{"page", "message-panel"}}, choice("kind", "复制内容", "hash", "short-hash", "message", "author-name", "author-email", "committer-name", "committer-email", "path", "file-name", "file-path", "file-absolute", "file-old-path", "ref-name", "ref-full", "worktree-path", "hunk-header", "hunk-section", "condition", "artifact", "tag-object", "tag-target", "submodule-recorded", "submodule-head", "command-result", "operation", "notification", "diagram", "markdown-code", "todo-number", "thread-number", "comment-number", "cli-connection", "cli-ai", "cli-usage"), str("target", "提交/条件/结果/记录身份", false), str("revision", "预期内容摘要", false), str("repository", "仓库身份", false), str("page", "页面 ID", false)),
		def("favorite.set", handleRepositoryPreferences, feature.AdmitResolved, undoFavorite, contract(availableBase, stateRepositoryPreferences, feature.ResultPreferences), "设置对象收藏", "favorite", true, false, false, choice("kind", "收藏对象类型", "branch", "remote", "tag", "commit", "file", "blame", "stash"), str("target", "收藏对象目标", true), str("path", "文件路径", false), str("name", "显示名称", false), boolean("enabled", "收藏"), str("repository", "仓库身份", false)),
		def("favorite.move", handleRepositoryPreferences, feature.AdmitResolved, undoNone, contract(availableBase, stateRepositoryPreferences, feature.ResultPreferences), "调整收藏顺序", "favorite-move", true, false, false, choice("kind", "收藏对象类型", "branch", "remote", "tag", "commit", "file", "blame", "stash"), str("target", "收藏对象目标", true), str("path", "文件路径", false), choice("direction", "移动方向", "up", "down", "first", "last"), str("repository", "仓库身份", false)),
		def("search.record.manage", handleRepositoryPreferences, feature.AdmitResolved, undoNone, contract(availableBase, stateRepositoryPreferences, feature.ResultPreferences), "管理搜索记录", "search-record", true, false, false, choice("mode", "记录操作", "star", "unstar", "delete", "clear-recent"), str("target", "搜索记录 ID", false), str("repository", "仓库身份", false)),
		def("sidebar.configure", handleRepositoryPreferences, feature.AdmitResolved, undoNone, contract(availableBase, stateRepositoryPreferences, feature.ResultPreferences), "设置侧栏表现", "sidebar-settings", true, false, false, str("query", "侧栏过滤", false), str("mode", "侧栏显示范围", false), str("sort", "侧栏排序", false), str("group", "侧栏分组 ID", false), feature.Parameter{Name: "foldersFirst", Title: "文件夹优先", Type: "boolean"}, feature.Parameter{Name: "starredFirst", Title: "收藏优先", Type: "boolean"}, feature.Parameter{Name: "reset", Title: "恢复分组默认", Type: "boolean"}, str("repository", "仓库身份", false), str("page", "页面 ID", true)),
		def("history.fold", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availableHistoryFold, stateHistory, feature.ResultReading), "折叠或展开历史图", "graph-fold", true, true, false, choice("mode", "历史图操作", "collapse", "expand", "collapse-all", "expand-all", "reveal"), str("target", "合并提交完整 ID", false), str("repository", "仓库身份", false), str("page", "页面 ID", false), str("projectionToken", "历史行版本", false)),
		activityPanelDefinition(),
		def("activity.configure", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateSettings, feature.ResultAuxiliary), "设置活动动画", "settings", false, false, false, boolean("enabled", "启用动画"), str("projectionToken", "标题栏设置版本", false)),
		def("ui.state", handleQueryUiState, feature.AdmitForeground, undoNone, contract(availableObservation, stateObservation, feature.ResultObservation), "查询 UI 状态", "", false, false, false), def("ui.commands", handleQueryUiCommands, feature.AdmitForeground, undoNone, contract(availableObservation, stateObservation, feature.ResultObservation), "查询命令列表", "", false, false, false), def("ui.result", handleQueryUiResult, feature.AdmitForeground, undoNone, contract(availableObservation, stateObservation, feature.ResultObservation), "查询命令结果", "", false, false, false, str("requestId", "请求 ID", true)),
		def("sidebar.navigate", handleSidebar, feature.AdmitForeground, undoNone, contract(availableModal, stateWorkspace, feature.ResultRepository), "侧栏键盘导航", "focus", true, false, false, choice("direction", "导航方式", "next", "previous", "open", "close", "activate"), str("target", "侧栏条目 ID", false), str("repository", "仓库身份", false), str("page", "页面 ID", false), str("projectionToken", "侧栏视图版本", false)),
		def("ui.show", handleReadLifecycle, feature.AdmitResolved, undoNone, contract(availableBase, stateWorkspace, feature.ResultRepository), "显示已验证的代码或讨论", "new-search-tab", true, true, true, str("repository", "仓库身份", false), str("page", "来源页", true), str("projectionToken", "前台现场", true)),
		def("todo.item.open", handleReadLifecycle, feature.AdmitResolved, undoNone, contract(availableBase, stateWorkspace, feature.ResultRepository), "打开 Todo 引用", "new-search-tab", true, true, true, str("repository", "仓库身份", false), str("page", "来源页", true), str("source", "所属 Todo", true), str("target", "引用条目 ID", true), str("revision", "事项修订", true)),
		def("ui.mark.set", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateCLIMarks, feature.ResultAuxiliary), "显示 AI 标记", "layout", false, false, false, str("target", "组编号", true), str("revision", "新组修订", true)),
		def("ui.mark.clear", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateCLIMarks, feature.ResultAuxiliary), "清除 AI 标记", "layout", false, false, false, str("target", "组编号", true), str("revision", "组修订", true), str("repository", "仓库身份", false), str("page", "标记页", false), str("projectionToken", "前台现场", false)),
		def("ui.focus", handleReadLifecycle, feature.AdmitResolved, undoNone, contract(availableObservation, stateWorkspace, feature.ResultReading), "聚焦区域", "focus", true, false, false, choice("target", "焦点区域", "sidebar", "history", "files", "content", "history-search", "file-filter", "sidebar-filter", "blame", "search-results", "search-input", "search-context")),
		def("commands.output", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableOutput, stateCommandPanel, feature.ResultAuxiliary), "展开或收起命令结果", "layout", false, false, false, boolean("expanded", "展开完整结果"), str("projectionToken", "命令结果版本", false)),
		def("toolbar.configure", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateSettings, feature.ResultAuxiliary), "设置标题栏快捷入口数", "settings", false, false, false, choice("count", "快捷入口数", "0", "1", "2", "3", "4", "5"), str("projectionToken", "标题栏设置版本", false)),
		def("commands.open", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateCommandPanel, feature.ResultAuxiliary), "命令与状态", "open-panel", false, false, false, str("target", "命令 ID", false), str("operation", "操作记录 ID", false), feature.Parameter{Name: "fields", Title: "参数草稿", Type: "object[]", Fields: []feature.Parameter{str("name", "参数名", true), str("value", "草稿值", true)}}),
		def("repo.ssh.dialog", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateSettingsDraft, feature.ResultAuxiliary), "打开 SSH 仓库…", "open-panel", false, false, false),
		def("repo.ssh.help", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableSSHHelp, stateExternalOutput, feature.ResultExternal), "SSH 配置说明", "open-link", false, false, false),
		def("repo.ssh.probe", handleExecutionConfiguration, feature.AdmitForeground, undoNone, contract(availableExecution, stateExecution, feature.ResultExecution), "测试 SSH 连接", "open-panel", false, false, true, str("host", "SSH 主机", true), str("user", "SSH 用户", false), str("port", "SSH 端口", false), str("git", "远端 Git", false), str("python", "远端 Python", false), str("adapter", "SSH 策略", false)),
		def("repo.ssh.open", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availableSSHOpen, stateWorkspace, feature.ResultRepository), "连接 SSH 仓库", "open-repository", false, false, true, str("host", "SSH 主机", true), str("path", "远程仓库路径", true), str("user", "SSH 用户", false), str("port", "SSH 端口", false), str("git", "远端 Git", false), str("python", "远端 Python", false), str("adapter", "SSH 策略", false), str("projectionToken", "仓库浏览窗口版本", false)),
		def("repo.open", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availableRepositoryOpen, stateWorkspace, feature.ResultRepository), "打开仓库…", "open-repository", false, false, true, str("path", "仓库路径", false), str("projectionToken", "仓库浏览窗口版本", false)),
		def("repo.browse", handleRepositoryBrowse, feature.AdmitResolved, undoNone, contract(availableRepoBrowse, stateRepositoryBrowser, feature.ResultAuxiliary), "浏览仓库目录", "open-repository", false, false, true, choice("mode", "浏览操作", "close", "source", "address", "go", "up", "home", "refresh", "enter", "filter", "hidden", "select", "sort", "history", "catalog", "choose"), str("repository", "仓库条目 ID 或 new", false), str("target", "连接、目录或排序方式", false), str("path", "仓库目录", false), str("value", "输入内容", false), feature.Parameter{Name: "enabled", Title: "显示隐藏文件夹", Type: "boolean"}, str("projectionToken", "仓库浏览窗口版本", false)),
		def("repo.draft", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateSettingsDraft, feature.ResultAuxiliary), "编辑打开仓库草稿", "repository-draft", false, false, false, choice("target", "草稿类型", "local", "ssh"), feature.Parameter{Name: "fields", Title: "表单草稿", Type: "object[]", Required: true, Fields: []feature.Parameter{str("name", "字段", true), str("value", "草稿值", true)}}, str("projectionToken", "草稿版本", false)),
		def("repo.close", handleWorkspace, feature.AdmitResolved, undoNone, contract(availableRepoClose, stateWorkspace, feature.ResultRepository), "关闭当前仓库", "close-repository", true, false, false, str("repository", "仓库身份", false)),
		def("repo.activate", handleWorkspace, feature.AdmitResolved, undoNone, contract(availableBase, stateWorkspace, feature.ResultRepository), "切换仓库", "switch-repository", false, false, false, str("repository", "仓库身份", true)),
		def("page.activate", handleWorkspace, feature.AdmitResolved, undoNone, contract(availableBase, stateWorkspace, feature.ResultRepository), "切换页面", "switch-page", false, false, false, str("page", "页面 ID", true)),
		def("page.close", handleWorkspace, feature.AdmitResolved, undoClosePage, contract(availablePageClose, stateWorkspace, feature.ResultRepository), "关闭页面", "close-page", true, true, false, str("page", "页面 ID", false), str("repository", "仓库身份", false), feature.Parameter{Name: "mode", Title: "关闭范围", Type: "string", Enum: []string{"others", "left", "right"}}),
		def("task.cancel", handleCancel, feature.AdmitResolved, undoNone, contract(availableAnyTask, stateTasks, feature.ResultCancel), "取消任务", "cancel-read", false, false, false, str("job", "任务名称", true), str("repository", "仓库身份", false), str("page", "页面 ID", false), str("generation", "任务代次", false)),
		def("worktree.activate", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availableBase, stateWorkspace, feature.ResultRepository), "切换工作区", "switch-worktree", true, false, true, str("path", "工作区路径", true), str("repository", "仓库身份", false), str("page", "页面 ID", false)),
		def("history.latest", handleLocation, feature.AdmitResolved, undoNone, contract(availableBase, stateHistory, feature.ResultSelection), "定位主历史首条提交", "locate", true, false, true, str("repository", "仓库 ID", false), str("page", "页面 ID", false)),
		def("history.locate", handleLocation, feature.AdmitResolved, undoNone, contract(availableBase, stateHistory, feature.ResultSelection), "定位引用或提交", "locate", true, false, true, str("target", "引用或提交", true), str("repository", "仓库 ID", false), str("page", "页面 ID", false), str("worktree", "工作区路径", false), str("revision", "预期提交 ID", false)),
		def("history.search", handleHistorySearch, feature.AdmitExplicitOwner, undoFilter, contract(availableHistoryInput, stateHistory, feature.ResultSelection), "执行搜索", "search", true, true, true, feature.Parameter{Name: "mode", Title: "条件操作", Type: "string", Enum: []string{"set", "append", "replace", "remove", "exclude", "join", "convert", "group", "ungroup", "negate-group", "remove-group", "expression"}}, str("target", "条件序号", false), feature.Parameter{Name: "scope", Title: "有效条件编辑", Type: "string", Enum: []string{"effective"}}, feature.Parameter{Name: "join", Title: "指定连接词", Type: "string", Enum: []string{"and", "or"}}, str("query", "搜索内容", false), feature.Parameter{Name: "kind", Title: "搜索类型", Type: "string", Enum: []string{"commit", "message", "author", "committer", "pickaxe", "ref", "code", "hash", "branch", "path", "date"}}, feature.Parameter{Name: "regexp", Title: "正则表达式", Type: "boolean"}, str("repository", "仓库 ID", false), str("page", "页面 ID", false)),
		def("history.background", handleReadLifecycle, feature.AdmitResolved, undoNone, contract(availablePresentation, stateHistory, feature.ResultReading), "历史后台补全", "layout", true, true, false, choice("mode", "操作", "pause", "resume", "hide", "retry"), str("generation", "任务代次", false), str("repository", "仓库 ID", false), str("page", "页面 ID", false)),
		def("history.find", handleReadLifecycle, feature.AdmitResolved, undoNone, contract(availablePresentation, stateHistory, feature.ResultReading), "定位历史列表中的匹配项", "search", true, true, false, feature.Parameter{Name: "mode", Title: "搜索模式", Type: "string", Enum: []string{"filter", "locate", "set", "clear", "step", "pin", "edit", "append", "replace", "remove", "exclude", "join", "group", "ungroup", "negate-group", "remove-group", "expression", "retry", "cancel", "discard"}}, str("target", "条件序号", false), feature.Parameter{Name: "scope", Title: "有效条件编辑", Type: "string", Enum: []string{"effective"}}, feature.Parameter{Name: "join", Title: "指定连接词", Type: "string", Enum: []string{"and", "or"}}, feature.Parameter{Name: "kind", Title: "定位类型", Type: "string", Enum: []string{"commit", "message", "author", "committer", "hash", "branch", "path", "date", "pickaxe"}}, feature.Parameter{Name: "regexp", Title: "正则表达式", Type: "boolean"}, str("query", "定位内容", false), feature.Parameter{Name: "direction", Title: "移动方向", Type: "string", Enum: []string{"previous", "next"}}, str("repository", "仓库 ID", false), str("page", "页面 ID", false)),
		def("code.search", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availableBase, stateWorkspace, feature.ResultRepository), "搜索版本代码", "search", true, true, true, str("query", "搜索内容", true), feature.Parameter{Name: "regexp", Title: "正则表达式", Type: "boolean"}, str("repository", "仓库身份", false), str("page", "页面 ID", false)),
		def("page.top", handleReadLifecycle, feature.AdmitResolved, undoNone, contract(availablePresentation, statePageListReading, feature.ResultReading), "滚动到页面列表顶部", "layout", true, true, false, str("repository", "仓库 ID", false), str("page", "页面 ID", false)),
		def("history.filter.add", handleReadLifecycle, feature.AdmitExplicitOwner, undoFilter, contract(availableHistoryInput, stateHistory, feature.ResultReading), "添加路径与时间条件", "filter", true, true, true, str("path", "路径", false), str("since", "起始时间", false), str("until", "结束时间", false)),
		def("history.filters.clear", handleReadLifecycle, feature.AdmitExplicitOwner, undoFilter, contract(availableHistoryInput, stateHistory, feature.ResultReading), "清除历史条件", "filter", true, true, true),
		def("history.scope", handleReadLifecycle, feature.AdmitExplicitOwner, undoScope, contract(availableHistoryScope, stateHistory, feature.ResultReading), "设置历史引用范围", "scope", true, false, true, choice("mode", "引用范围操作", "only", "include", "hide", "restore", "all"), str("target", "完整引用名称", false), feature.Parameter{Name: "enabled", Title: "包含或隐藏", Type: "boolean"}, str("repository", "仓库身份", false), str("page", "页面 ID", true)),
		def("history.order", handleReadLifecycle, feature.AdmitExplicitOwner, undoFilter, contract(availableBase, stateHistory, feature.ResultReading), "设置历史排序", "filter", true, true, true, choice("sort", "历史顺序", "date", "topo"), str("repository", "仓库身份", false), str("page", "页面 ID", false)),
		def("history.load", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availableHistoryLoad, stateHistory, feature.ResultReading), "加载历史", "load-history", true, true, true, choice("mode", "加载方式", "next", "all"), str("repository", "仓库身份", false), str("page", "页面 ID", false)),
		def("comparison.inspect", handleReadLifecycle, feature.AdmitForeground, undoNone, contract(availableBase, stateFileReading, feature.ResultReading), "查看比较中的提交", "select-commit", false, false, false, str("target", "提交 ID", false), str("repository", "仓库身份", false), str("page", "页面 ID", false)),
		def("comparison.swap", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availableComparisonSwap, stateFileReading, feature.ResultReading), "交换比较方向", "compare-commits", true, true, true, str("repository", "仓库身份", false), str("page", "页面 ID", false)),
		def("history.condition.remove", handleReadLifecycle, feature.AdmitExplicitOwner, undoCondition, contract(availableBase, stateHistory, feature.ResultReading), "移除历史条件", "filter", true, true, true, str("target", "条件键或 all", true), str("repository", "仓库身份", false), str("page", "页面 ID", false)),
		def("comparison.configure", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availableBase, stateFileReading, feature.ResultReading), "设置比较范围", "compare-commits", true, true, true, feature.Parameter{Name: "scope", Title: "工作区范围", Type: "string", Enum: []string{"staged", "unstaged", "untracked", "conflicts", "all"}}, feature.Parameter{Name: "part", Title: "Stash 分段", Type: "string", Enum: []string{"all", "staged", "unstaged", "untracked"}}, str("parent", "父版本序号", false), feature.Parameter{Name: "ignoreSpace", Title: "忽略空白", Type: "boolean"}, str("repository", "仓库身份", false), str("page", "页面 ID", false)),
		def("history.main", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availableBase, stateHistory, feature.ResultReading), "回到主历史", "switch-page", true, false, false),
		def("workspace.open", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availableWorktree, stateWorkspace, feature.ResultRepository), "查看未提交", "open-working", true, false, true),
		def("page.refresh", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availablePageRefresh, stateWorkspace, feature.ResultRepository), "刷新当前页", "refresh", true, true, true, str("repository", "仓库身份", false), str("page", "页面 ID", false)),
		def("page.query.retry", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availableQueryRetry, stateWorkspace, feature.ResultRepository), "重试失败查询", "retry-query", true, true, true, str("repository", "仓库身份", false), str("page", "页面 ID", false)),
		def("page.cancel", handleCancel, feature.AdmitResolved, undoNone, contract(availablePageCancel, stateTasks, feature.ResultCancel), "取消读取", "cancel-read", true, true, false, feature.Parameter{Name: "target", Title: "取消目标", Type: "string", Enum: []string{"tree", "tag"}}, str("repository", "仓库身份", false), str("page", "页面 ID", false)),
		def("navigation.back", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availableBack, stateWorkspace, feature.ResultRepository), "后退", "navigate-history", true, true, true), def("navigation.forward", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availableForward, stateWorkspace, feature.ResultRepository), "前进", "navigate-history", true, true, true),
		def("navigation.recent.open", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availableBase, stateWorkspace, feature.ResultRepository), "重新打开最近页面", "open-file", true, false, true, str("target", "最近页面 ID", true), str("repository", "仓库身份", false)),
		def("file.history", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availableBase, stateWorkspace, feature.ResultRepository), "文件历史", "open-file", true, true, true, str("path", "文件路径", false), str("revision", "提交版本", false), str("repository", "仓库身份", false), str("page", "页面 ID", false)),
		def("file.blame", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availableBase, stateWorkspace, feature.ResultRepository), "查看 Blame", "open-file", true, true, true, str("path", "文件路径", false), str("revision", "提交版本", false), str("repository", "仓库身份", false), str("page", "页面 ID", false)),
		def("blame.select", handleReadLifecycle, feature.AdmitResolved, undoNone, contract(availableResult, stateHistory, feature.ResultSelection), "选择 Blame 行", "layout", true, true, false, str("line", "行号", true), str("repository", "仓库 ID", false), str("page", "页面 ID", false), str("projectionToken", "结果列表版本", false), str("selectionToken", "结果选集版本", false), str("target", "提交 ID", false), feature.Parameter{Name: "reveal", Title: "滚动到所选行", Type: "boolean"}),
		def("blame.move", handleReadLifecycle, feature.AdmitResolved, undoNone, contract(availableResult, stateHistory, feature.ResultSelection), "移动 Blame 选择", "layout", true, true, false, choice("direction", "移动方向", "previous", "next", "previous-commit", "next-commit", "first", "last"), str("repository", "仓库 ID", false), str("page", "页面 ID", false), str("projectionToken", "结果列表版本", false), str("selectionToken", "结果选集版本", false), feature.Parameter{Name: "reveal", Title: "滚动到所选行", Type: "boolean"}),
		def("blame.open", handleLocation, feature.AdmitResolved, undoNone, contract(availableResult, stateHistory, feature.ResultSelection), "打开归因提交", "locate", true, true, true, str("line", "行号", false), str("page", "页面 ID", false), str("repository", "仓库 ID", false), str("target", "提交 ID", false)),
		resultSelectionDefinition(),
		def("search.navigate", handleReadLifecycle, feature.AdmitResolved, undoNone, contract(availableResult, stateHistory, feature.ResultSelection), "上一个或下一个结果", "search-navigation", true, true, true, choice("direction", "移动方向", "previous", "next"), str("repository", "仓库 ID", false), str("page", "页面 ID", false), str("projectionToken", "结果列表版本", false), str("selectionToken", "结果选集版本", false)),
		def("search.open", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availableResult, stateWorkspace, feature.ResultRepository), "打开搜索结果", "open-file", true, true, true, str("path", "文件路径", false), str("line", "行号", false), str("repository", "仓库身份", false), str("page", "页面 ID", false)),
		def("layout.detail", handleReadLifecycle, feature.AdmitResolved, undoNone, contract(availableReading, stateFileReading, feature.ResultReading), "详情放大或返回", "layout", true, true, false, boolean("expanded", "放大详情"), str("repository", "仓库 ID", false), str("page", "页面 ID", false)),
		def("detail.mode", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availableReading, stateFileReading, feature.ResultReading), "切换详情模式", "layout", true, true, true, choice("mode", "详情模式", "changes", "tree"), str("repository", "仓库 ID", false), str("page", "页面 ID", false)),
		def("file.side", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availableReading, stateFileReading, feature.ResultReading), "切换文件版本", "select-file", true, true, true, choice("side", "文件版本", "new", "old", "worktree", "base", "ours", "theirs"), str("repository", "仓库 ID", false), str("page", "页面 ID", false)),
		def("file.view", handleReadLifecycle, feature.AdmitResolved, undoNone, contract(availableReading, stateFileReading, feature.ResultReading), "切换文件视图", "layout", true, true, false, choice("mode", "文件视图", "diff", "source", "preview"), str("repository", "仓库 ID", false), str("page", "页面 ID", false)),
		def("file.select", handleFileSelection, feature.AdmitResolved, undoNone, contract(availableReading, stateFileReading, feature.ResultSelection), "选择文件", "select-file", true, true, true, str("path", "文件路径", true), str("repository", "仓库 ID", false), str("page", "页面 ID", false)),
		filesFilterDefinition(), filesScopeDefinition(), filesSortDefinition(), filesLayoutDefinition(),
		def("tag.open", handleTag, feature.AdmitResolved, undoNone, contract(availableBase, stateWorkspace, feature.ResultRepository), "查看标签详情", "open-tag", true, false, true, str("target", "标签或对象 ID", true), str("repository", "仓库 ID", false), str("page", "页面 ID", false), str("worktree", "工作区路径", false), str("revision", "预期标签对象 ID", false)),
		def("diff.context", handleReadLifecycle, feature.AdmitResolved, undoNone, contract(availableDiff, stateFileReading, feature.ResultReading), "Diff 上下文", "layout", true, true, false, choice("context", "上下文行数", diffContextChoices...), str("repository", "仓库身份", false), str("page", "页面 ID", false), str("projectionToken", "Diff 阅读版本", false)),
		def("diff.expand", handleReadLifecycle, feature.AdmitResolved, undoNone, contract(availableDiff, stateFileReading, feature.ResultReading), "展开或折叠 Diff", "layout", true, true, false, choice("direction", "展开方式", "up", "down", "all", "collapse"), str("region", "折叠段起点", false), feature.Parameter{Name: "edge", Title: "保持位置的代码侧", Type: "string", Enum: []string{"above", "below"}}, str("repository", "仓库身份", false), str("page", "页面 ID", false), str("projectionToken", "Diff 阅读版本", false)),
		def("editor.configure", handleReadLifecycle, feature.AdmitResolved, undoNone, contract(availableBase, stateSettings, feature.ResultReading), "代码显示设置", "layout", false, false, false, choice("scope", "作用范围", "page", "defaults"), str("repository", "仓库身份", false), str("page", "页面 ID", false), feature.Parameter{Name: "context", Title: "默认 Diff 上下文", Type: "string", Enum: diffContextChoices}, feature.Parameter{Name: "whitespace", Title: "显示不可见字符", Type: "boolean"}, feature.Parameter{Name: "tabWidth", Title: "Tab 宽度", Type: "string", Enum: []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12", "13", "14", "15", "16"}}, feature.Parameter{Name: "columns", Title: "Diff 列数", Type: "string", Enum: []string{"1", "2"}}, feature.Parameter{Name: "wrap", Title: "自动换行", Type: "boolean"}, feature.Parameter{Name: "wrapEditor", Title: "换行视图", Type: "string", Enum: []string{"diff", "source"}}),
		def("layout.panel", handleReadLifecycle, feature.AdmitResolved, undoNone, contract(availableBase, stateWorkspace, feature.ResultReading), "面板显隐", "layout", false, false, false, choice("panel", "面板", "sidebar", "details", "files", "filters", "conditions", "commit-info", "search-records", "comparison-items", "comparison-compact", "comparison-metadata", "comparison-history", "comparison-common", "comparison-file-history"), boolean("visible", "显示"), str("repository", "仓库 ID", false), str("page", "页面 ID", false)),
		def("search.input", handleReadLifecycle, feature.AdmitResolved, undoNone, contract(availablePresentation, stateHistory, feature.ResultReading), "编辑搜索输入", "layout", true, true, false, str("target", "输入字段或条件键", false), str("query", "输入内容", false), feature.Parameter{Name: "kind", Title: "搜索类型", Type: "string", Enum: []string{"commit", "message", "author", "committer", "pickaxe", "ref", "code", "hash", "branch", "path", "date"}}, feature.Parameter{Name: "regexp", Title: "正则表达式", Type: "boolean"}, str("repository", "仓库 ID", false), str("page", "页面 ID", false)),
		def("image.zoom", handleReadLifecycle, feature.AdmitResolved, undoNone, contract(availablePresentation, stateFileReading, feature.ResultReading), "图片缩放", "layout", true, true, false, choice("direction", "缩放方式", "in", "out", "reset", "set", "fit"), str("value", "缩放比例", false), str("repository", "仓库 ID", false), str("page", "页面 ID", false)),
		def("markdown.toc", handleReadLifecycle, feature.AdmitResolved, undoNone, contract(availablePresentation, stateFileReading, feature.ResultReading), "Markdown 目录", "layout", true, true, false, feature.Parameter{Name: "visible", Title: "显示", Type: "boolean"}, str("query", "筛选标题", false), str("target", "标题位置", false), str("repository", "仓库 ID", false), str("page", "页面 ID", false)),
		def("diff.navigate", handleReadLifecycle, feature.AdmitResolved, undoNone, contract(availableBase, stateFileReading, feature.ResultReading), "跳转 Diff 改动", "content-reading", true, true, false, choice("direction", "方向", "previous", "next"), str("repository", "仓库 ID", false), str("page", "页面 ID", false)),
		def("file.history.configure", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availablePresentation, stateFileReading, feature.ResultReading), "文件历史选项", "layout", true, true, true, feature.Parameter{Name: "onlyFile", Title: "仅此文件", Type: "boolean"}, feature.Parameter{Name: "follow", Title: "跟随重命名", Type: "boolean"}, str("repository", "仓库 ID", false), str("page", "页面 ID", false)),
		def("file.load", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availablePresentation, stateFileReading, feature.ResultReading), "加载大文件", "select-file", true, true, true, str("repository", "仓库 ID", false), str("page", "页面 ID", false)),
		def("tree.retry", handleTree, feature.AdmitResolved, undoNone, contract(availableFiles, stateWorkspace, feature.ResultReading), "重试目录", "retry-directory", true, true, true, str("target", "目录路径（省略则重试全部失败目录）", false), str("repository", "仓库 ID", false), str("page", "页面 ID", false), str("projectionToken", "目录视图版本", false)),
		def("tree.expand", handleTree, feature.AdmitResolved, undoNone, contract(availableBase, stateWorkspace, feature.ResultReading), "展开或折叠目录", "layout", true, false, false, choice("tree", "目录区域", "sidebar", "files"), feature.Parameter{Name: "expanded", Title: "展开", Type: "boolean"}, feature.Parameter{Name: "treeChanges", Title: "文件目录批量意图", Type: "object[]", Fields: []feature.Parameter{{Name: "target", Title: "目录路径", Type: "string", Required: true}, {Name: "expanded", Title: "展开", Type: "boolean", Required: true}, {Name: "recursive", Title: "包括已知子目录", Type: "boolean"}}}, feature.Parameter{Name: "mode", Title: "目录展开范围", Type: "string", Enum: []string{"all", "loaded"}}, str("target", "目录路径或侧栏条目 ID", false), feature.Parameter{Name: "recursive", Title: "包括已知子目录", Type: "boolean"}, str("repository", "仓库 ID", false), str("page", "页面 ID", false), str("projectionToken", "目录视图版本", false)),
		def("diagnostics.open", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableDiagnosticOpen, stateLog, feature.ResultLog), "诊断控制台", "open-panel", false, false, true, feature.Parameter{Name: "projectionToken", Title: "日志控制台版本", Type: "string"}), def("operations.open", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateOperations, feature.ResultAuxiliary), "操作历史", "open-panel", false, false, false),
		def("git.probe", handleExecutionConfiguration, feature.AdmitForeground, undoNone, contract(availableExecution, stateExecution, feature.ResultExecution), "探测本地 Git", "settings", false, false, true, str("executable", "Git 可执行文件", false)),
		def("git.configure", handleExecutionConfiguration, feature.AdmitForeground, undoNone, contract(availableExecution, stateExecution, feature.ResultExecution), "配置本地 Git", "settings", false, false, true, str("executable", "Git 可执行文件", false)),
		def("theme.filter", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableThemeEdit, stateTheme, feature.ResultTheme), "筛选主题颜色", "theme", false, false, false, str("query", "搜索颜色", false), feature.Parameter{Name: "modifiedOnly", Title: "仅已修改", Type: "boolean"}),
		def("theme.role.select", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableThemeEdit, stateTheme, feature.ResultTheme), "选择主题颜色", "theme", false, false, false, str("role", "颜色角色", true)),
		def("theme.role.move", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableThemeEdit, stateTheme, feature.ResultTheme), "移动颜色选择", "theme", false, false, false, choice("direction", "选择方向", "next", "previous")),
		def("theme.group", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableThemeEdit, stateTheme, feature.ResultTheme), "选择颜色分组", "theme", false, false, false, choice("group", "颜色分组", "interface", "regions", "code", "syntax", "graph", "refs", "status", "search", "icons", "widgets")),
		def("theme.editor", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableThemeEdit, stateTheme, feature.ResultTheme), "编辑主题", "theme", false, false, false, str("target", "主题 ID", false)),
		def("theme.duplicate", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableThemeEdit, stateTheme, feature.ResultTheme), "复制主题", "theme", false, false, false, str("target", "主题 ID", false)),
		def("theme.edit", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableThemeEdit, stateTheme, feature.ResultTheme), "编辑主题颜色", "theme", false, false, false, str("name", "主题名称", false), str("role", "颜色角色", false), str("color", "颜色值", false)),
		def("theme.draft", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableThemeDraft, stateTheme, feature.ResultTheme), "编辑主题草稿", "theme-draft", false, false, false, feature.Parameter{Name: "fields", Title: "表单草稿", Type: "object[]", Required: true, Fields: []feature.Parameter{str("name", "字段", true), str("value", "草稿值", true)}}, str("role", "颜色角色", false), str("projectionToken", "草稿版本", false)),
		def("theme.preview", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableThemeEdit, stateTheme, feature.ResultTheme), "主题预览", "theme", false, false, false, boolean("visible", "预览")),
		def("theme.save", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableThemeEdit, stateTheme, feature.ResultTheme), "保存并应用主题", "theme", false, false, false),
		def("theme.cancel", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableThemeEdit, stateTheme, feature.ResultTheme), "取消主题编辑", "theme", false, false, false),
		def("theme.reset", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableThemeEdit, stateTheme, feature.ResultTheme), "还原主题颜色", "theme", false, false, false, str("role", "颜色角色", false)),
		def("theme.select", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableThemeEdit, stateTheme, feature.ResultTheme), "快捷切换主题", "theme", false, false, false, str("target", "主题 ID", false)),
		def("theme.apply", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableThemeEdit, stateTheme, feature.ResultTheme), "应用主题", "theme", false, false, false, str("target", "主题 ID", false)),
		def("theme.delete", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableThemeEdit, stateTheme, feature.ResultTheme), "删除自定义主题", "theme", false, false, false, str("target", "主题 ID", true)),
		def("theme.import", handleThemeImport, feature.AdmitForeground, undoNone, contract(availableThemeFile, stateTheme, feature.ResultTheme), "导入主题", "theme", false, false, true, str("path", "JSON 文件路径", false)),
		def("theme.export", handleExport, feature.AdmitResolved, undoNone, contract(availableThemeFile, stateExternalOutput, feature.ResultExternal), "导出主题", "theme", false, false, true, str("target", "主题 ID", false), str("path", "JSON 文件路径", false)),
		def("settings.apply", handleExecutionConfiguration, feature.AdmitForeground, undoNone, contract(availableExecution, stateExecution, feature.ResultExecution), "保存设置", "settings", false, false, true),
		def("settings.open", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableSettingsOpen, stateSettingsDraft, feature.ResultAuxiliary), "设置", "open-panel", false, false, false, feature.Parameter{Name: "target", Title: "管理分类", Type: "string", Enum: []string{"settings", "drafts"}}), def("app.updates", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateUpdate, feature.ResultUpdate), "版本与更新", "open-panel", false, false, false),
		def("updates.check", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableUpdates, stateUpdate, feature.ResultUpdate), "检查更新", "check-update", false, false, true, str("projectionToken", "更新状态版本", false)),
		def("app.about", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, about.StateID, feature.ResultAuxiliary), "关于 xggit", "open-panel", false, false, false),
		featureDefinition("about.link"),
		def("updates.install", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableUpdates, stateUpdate, feature.ResultUpdate), "下载并安装", "install-update", false, false, true, str("projectionToken", "更新状态版本", false)),
		def("updates.cancel", handleCancel, feature.AdmitResolved, undoNone, contract(availableUpdates, stateUpdate, feature.ResultCancel), "取消更新任务", "cancel-update", false, false, false, str("taskToken", "更新任务版本", false), str("projectionToken", "更新状态版本", false)),
		def("updates.recovery.reveal", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableUpdates, stateUpdate, feature.ResultUpdate), "打开恢复工具位置", "reveal-recovery", false, false, true, str("projectionToken", "更新状态版本", false)),
		def("app.restart", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableRestart, stateUpdate, feature.ResultUpdate), "重启应用", "restart", false, false, true, str("projectionToken", "重启状态版本", false)), def("history.undo", handleUndo, feature.AdmitForeground, undoNone, contract(availableUndo, stateUndo, feature.ResultUndo), "撤销", "undo", true, false, true, str("projectionToken", "逆向栈版本", false)), def("history.redo", handleUndo, feature.AdmitForeground, undoNone, contract(availableRedo, stateUndo, feature.ResultUndo), "重做", "redo", true, false, true, str("projectionToken", "逆向栈版本", false)),
	}
	for i := range out {
		if themeEditCommand(out[i].ID) || themeFileCommand(out[i].ID) {
			out[i].Parameters = append(out[i].Parameters, str("projectionToken", "主题草稿版本", false))
		}
		out[i].Undoable = commandDefinitionInfo(out[i]).Undo.Mode == "state"
	}
	out = append(out, collaborationDefinitions()...)
	out = append(out, catalogCommandDefinitions()...)
	out = append(out, diagnosticCommandDefinitions()...)
	out = append(out, contentCommandDefinitions()...)
	out = append(out, versionFileCommandDefinitions()...)
	out = append(out, pageCreationDefinitions()...)
	out = append(out, operationCommandDefinitions()...)
	out = append(out, definitionCommandDefinitions()...)
	for i := range out {
		d := &out[i]
		if d.ID == "clipboard.copy" || !commandNeedsPage(*d, cmdexec.Args{}) {
			continue
		}
		d.page = true
		d.repository = true
		repoField := false
		for _, param := range d.Parameters {
			repoField = repoField || param.Name == "repository"
		}
		if !repoField {
			d.Parameters = append(d.Parameters, str("repository", "仓库身份", false))
		}
		found := false
		for j := range d.Parameters {
			if d.Parameters[j].Name == "page" {
				d.Parameters[j].Required = true
				found = true
			}
		}
		if !found {
			d.Parameters = append(d.Parameters, str("page", "页面 ID", true))
		}
	}
	return out
}
func (a *App) commandDisabled(d commandDefinition) string {
	return a.commandDisabledWith(d, cmdexec.Args{})
}

// commandDisabledWith asks about the foreground, with the arguments entered.
func (a *App) commandDisabledWith(d commandDefinition, args cmdexec.Args) string {
	if a.restartPending() && !d.handler.query() {
		return a.tr("重启请求正在处理")
	}
	if strings.HasPrefix(d.ID, "user.") {
		return a.sequenceDisabled(d.ID)
	}
	return a.registeredCommandAvailability(d, args)
}

// d owns an isolated copy of its parameters, obtained by index or ID.
func (a *App) builtinCommandSpec(d commandDefinition) UICommandSpec {
	spec := d.UICommandSpec
	spec.Definition = commandDefinitionInfo(d)
	spec.Definition.Undo.Condition = a.tr(spec.Definition.Undo.Condition)
	spec.Undoable = spec.Definition.Undo.Mode == "state"
	spec.Title = a.tr(spec.Title)
	spec.Disabled = a.commandDisabled(d)
	a.localizeCommandParameters(spec.Parameters)
	return spec
}

func (a *App) UICommands() []UICommandSpec {
	n := commandObservationCount()
	out := make([]UICommandSpec, 0, n+len(a.commands.definitions.entries))
	for i := range n {
		out = append(out, a.builtinCommandSpec(commandDefinitionAt(i)))
	}
	return append(out, a.userCommandSpecs()...)
}
func parseCommandArguments(d commandDefinition, raw json.RawMessage) (cmdexec.Args, error) {
	var args cmdexec.Args
	if len(raw) == 0 {
		raw = json.RawMessage(`{}`)
	}
	limit := 16 << 10
	if d.handler == handleCollaboration {
		limit = 256 << 10
	}
	if d.ID == "commands.definition.draft" {
		// A source string may require six JSON bytes per byte (control escapes).
		// Keep the expanded envelope bounded; the decoded draft has its own cap.
		limit = definitionSourceBytes*6 + 2048
	}
	if len(raw) > limit {
		return args, fmt.Errorf("命令参数超过上限")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return args, fmt.Errorf("命令参数必须是对象")
	}
	allowed := map[string]feature.Parameter{}
	for _, p := range d.Parameters {
		allowed[p.Name] = p
		if p.Required && fields[p.Name] == nil {
			return args, fmt.Errorf("缺少参数：%s", p.Name)
		}
	}
	for key, v := range fields {
		p, ok := allowed[key]
		if !ok {
			return args, fmt.Errorf("未知参数：%s", key)
		}
		if bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
			return args, fmt.Errorf("参数不能为 null：%s", key)
		}
		if p.Type == "object" {
			var row map[string]json.RawMessage
			if json.Unmarshal(v, &row) != nil || row == nil {
				return args, fmt.Errorf("参数需要对象：%s", key)
			}
			if err := literalArguments(p.Fields, row); err != nil {
				return args, err
			}
		}
		if p.Type == "string[]" || p.Type == "object[]" {
			var entries []json.RawMessage
			if json.Unmarshal(v, &entries) != nil || entries == nil {
				return args, fmt.Errorf("参数需要 JSON 数组：%s", key)
			}
			for _, entry := range entries {
				if bytes.Equal(bytes.TrimSpace(entry), []byte("null")) {
					return args, fmt.Errorf("数组项不能为 null：%s", key)
				}
				if p.Type == "string[]" {
					var value string
					if json.Unmarshal(entry, &value) != nil {
						return args, fmt.Errorf("数组项需要文字：%s", key)
					}
				}
				if p.Type == "object[]" {
					var value map[string]json.RawMessage
					if json.Unmarshal(entry, &value) != nil || value == nil {
						return args, fmt.Errorf("数组项需要对象：%s", key)
					}
				}
			}
		}
		if p.Type == "string" {
			var value string
			if json.Unmarshal(v, &value) != nil {
				return args, fmt.Errorf("参数需要文字：%s", key)
			}
			if p.Required && strings.TrimSpace(value) == "" {
				return args, fmt.Errorf("参数不能为空：%s", key)
			}
			if len(p.Enum) > 0 {
				valid := false
				for _, choice := range p.Enum {
					if value == choice {
						valid = true
					}
				}
				if !valid {
					return args, fmt.Errorf("参数值无效：%s", key)
				}
			}
		}
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	var target any = &args
	if d.usesDomainArguments() {
		args.DomainRaw = raw
		for _, p := range d.Parameters {
			var value bool
			if v := fields[p.Name]; p.Type == "boolean" && v != nil && json.Unmarshal(v, &value) != nil {
				return args, fmt.Errorf("命令参数类型无效")
			}
		}
		// Only repository/page are common admission fields. Domain fields never
		// decode through the unrelated legacy argument union.
		target = &struct {
			Repository *string `json:"repository"`
			Page       *string `json:"page"`
		}{&args.Repository, &args.Page}
	} else {
		dec.DisallowUnknownFields()
	}
	if err := dec.Decode(target); err != nil {
		return args, fmt.Errorf("命令参数类型无效")
	}
	if dec.Decode(&struct{}{}) != io.EOF {
		return args, fmt.Errorf("命令参数包含多余内容")
	}
	args.Present = map[string]bool{}
	for key := range fields {
		args.Present[key] = true
	}
	return args, nil
}
func commandAction(id string) string { d, _ := findCommand(id); return d.action }

// A state-version fence does not turn a previously argument-free theme intent
// into a parameter-form intent. Other command launch behavior stays explicit.
func commandNeedsForm(d commandDefinition) bool {
	if d.ID == "navigation.files.open" {
		return false
	}
	for _, param := range d.Parameters {
		if d.ID == "updates.cancel" && (param.Name == "taskToken" || param.Name == "projectionToken") {
			continue
		}
		if (undoReplayCommand(d.ID) || d.ID == "app.restart" || d.ID == "updates.recovery.reveal" || d.ID == "updates.install" || updateReadCommand(d.ID) || diagnosticReadCommand(d.ID) || diagnosticConsoleCommand(d.ID) || themeEditCommand(d.ID) || versionFilesStateCommand(d.ID) || d.ID == "navigation.files.load" || d.ID == "navigation.files.activate") && param.Name == "projectionToken" {
			continue
		}
		return true
	}
	return false
}

func commandFileSource(id string, p *page, args cmdexec.Args) (rev, file string) {
	if args.Revision != "" {
		file = args.Path
		if file == "" {
			file = p.currentPath
		}
		return args.Revision, file
	}
	source := fileSource
	if id == "file.history" {
		source = historyFileSource
	}
	rev, file = source(p.repo, p.Comparison, p.file, p.Scope, fileNavigationSide(p))
	if rev == "" {
		rev = p.sourceRev
	}
	if file == "" {
		file = p.currentPath
	}
	if args.Path != "" {
		file = args.Path
	}
	return
}

func commandSearchKind(id string) string {
	return map[string]string{"commit": "提交", "message": "提交信息", "author": "作者", "committer": "提交者", "pickaxe": "代码变更", "ref": "提交 ID / 引用", "code": "版本代码", "hash": "提交 ID", "branch": "分支或标签", "path": "文件路径", "date": "日期范围"}[id]
}
func commandSearchKindID(kind string) string {
	for _, id := range []string{"commit", "message", "author", "committer", "pickaxe", "ref", "code", "hash", "branch", "path", "date"} {
		if commandSearchKind(id) == kind {
			return id
		}
	}
	return "commit"
}
