package app

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/diagnostic"
	"xggit/internal/feature"
	"xggit/internal/feature/logs"
	"xggit/internal/gitread"
)

// logsHost serves the diagnostics console of this application.
type logsHost struct{ featureHost }

func (a *App) logsHost() logs.Host { return logsHost{featureHost{a}} }

func (h logsHost) Logs() *logs.Engine       { return &h.a.logs }
func (h logsHost) Store() *diagnostic.Store { return diagnostic.Default }
func (h logsHost) Exports() *cmdexec.Slot   { return h.a.exports.Slot() }

func (h logsHost) Environment() logs.Environment {
	a := h.a
	return logs.Environment{
		Window: a.win != nil || a.uiPost != nil, Clock: a.win != nil, Clipboard: a.clipboard.ready,
		Saving: a.exports.Slot().Busy || a.chooseJob.Busy, Busy: a.commands.active != nil, Repository: a.repositoryReport,
	}
}

func (h logsHost) Raise(e *cmdexec.Execution, linked bool) {
	h.a.coordinatePanelClose(e, "commands")
	h.a.coordinatePanelClose(e, "activity")
	if linked {
		h.a.coordinatePanelClose(e, "operations")
	}
}

// repositoryReport describes the open repository without its path.
func (a *App) repositoryReport() string {
	s := a.current()
	if s == nil || s.repo == nil {
		return a.tr("尚无仓库能力信息")
	}
	r := s.repo
	partial := fmt.Sprint(r.Capabilities.PartialClone)
	if !r.Capabilities.PartialCloneKnown {
		partial = "unknown"
	}
	token := gitread.DiagnosticRepository(r.Path)
	if token == "" {
		token = "unrecorded"
	}
	return fmt.Sprintf("%s · %s · %s · bare=%t · shallow=%t · partial=%s", token, r.Capabilities.GitVersion, r.Capabilities.ObjectFormat, r.Bare, r.Shallow, partial)
}

// logCommandDefinitions lists the commands about the console. Searching its
// text and leaving it for another panel are the application's own.
func logCommandDefinitions() []commandDefinition {
	def := func(id string, handler commandHandler, admission feature.Admission, undo commandUndo, contract commandContract, title string, parameters ...feature.Parameter) commandDefinition {
		return commandDefinition{handler: handler, contract: contract, admission: admission, undo: undo, UICommandSpec: UICommandSpec{ID: id, Title: title, Parameters: parameters}, action: "diagnostics"}
	}
	option := func(name, title string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "boolean"}
	}
	return []commandDefinition{
		featureDefinition("diagnostics.close"),
		featureDefinition("diagnostics.refresh"),
		featureDefinition("diagnostics.cancel"),
		featureDefinition("diagnostics.filter"),
		featureDefinition("diagnostics.filters.clear"),
		featureDefinition("diagnostics.follow"),
		featureDefinition("diagnostics.select"),
		featureDefinition("diagnostics.task"),
		featureDefinition("diagnostics.detail.close"),
		featureDefinition("diagnostics.section"),
		featureDefinition("diagnostics.wrap"),
		def("diagnostics.find", handleReader, feature.AdmitForeground, undoNone, contract(logs.Available, feature.StateLog, feature.ResultReader), "查找日志输出", feature.Parameter{Name: "query", Title: "查找文本", Type: "string"}, option("caseSensitive", "区分大小写"), option("wholeWord", "全词匹配"), option("regexp", "正则表达式"), option("inSelection", "仅选中范围")),
		def("diagnostics.find.move", handleReader, feature.AdmitForeground, undoNone, contract(logs.Available, feature.StateLog, feature.ResultReader), "上一个或下一个日志匹配", feature.Parameter{Name: "direction", Title: "方向", Type: "string", Required: true, Enum: []string{"next", "previous"}}),
		def("diagnostics.find.close", handleReader, feature.AdmitForeground, undoNone, contract(logs.Available, feature.StateLog, feature.ResultReader), "关闭日志输出查找"),
		featureDefinition("diagnostics.copy"),
		featureDefinition("diagnostics.export"),
		featureDefinition("diagnostics.clean"),
		def("diagnostics.settings", handleAuxiliary, feature.AdmitResolved, undoNone, contract(logs.Available, feature.StateLog, feature.ResultLog), "打开日志设置"),
		def("diagnostics.operations", handleAuxiliary, feature.AdmitResolved, undoNone, contract(logs.Available, feature.StateLog, feature.ResultLog), "返回关联操作历史"),
	}
}
