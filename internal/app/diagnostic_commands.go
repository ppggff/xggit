package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"xggit/internal/cmdexec"
	"xggit/internal/diagnostic"
	"xggit/internal/feature"
)

func diagnosticCommandDefinitions() []commandDefinition {
	str := func(name, title string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string"}
	}
	boolean := func(name, title string, required bool) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "boolean", Required: required}
	}
	choice := func(name, title string, required bool, values ...string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string", Required: required, Enum: values}
	}
	target := str("target", "记录 ID（完整运行身份/数字 ID）")
	target.Required = true
	def := func(id string, handler commandHandler, admission feature.Admission, undo commandUndo, contract commandContract, title string, async bool, args ...feature.Parameter) commandDefinition {
		d := commandDefinition{handler: handler, contract: contract, admission: admission, undo: undo, UICommandSpec: UICommandSpec{ID: "diagnostics." + id, Title: title, Parameters: args}, async: async, action: "diagnostics"}
		if d.ID == "diagnostics.clean" || d.ID == "diagnostics.cancel" || d.ID == "diagnostics.copy" || d.ID == "diagnostics.export" || diagnosticReadCommand(d.ID) || diagnosticConsoleCommand(d.ID) {
			d.Parameters = append(d.Parameters, str("projectionToken", "日志控制台版本"))
		}
		return d
	}
	return []commandDefinition{
		def("close", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableDiagnostic, stateLog, feature.ResultLog), "关闭日志控制台", false),
		def("refresh", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableDiagnosticRead, stateLog, feature.ResultLog), "刷新日志", true),
		def("cancel", handleCancel, feature.AdmitResolved, undoNone, contract(availableDiagnostic, stateLog, feature.ResultCancel), "取消日志任务", false, choice("target", "任务", true, "read", "export"), str("taskToken", "日志任务版本")),
		def("filter", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableDiagnostic, stateLog, feature.ResultLog), "筛选日志", false, str("query", "搜索文本"), choice("source", "运行范围", false, "current", "previous", "all"), choice("kind", "类型", false, "all", "app", "git"), choice("result", "结果", false, "all", "abnormal", "running"), choice("level", "级别", false, "all", "INFO", "WARN", "ERROR"), str("repository", "日志仓库键，空值清除"), str("operation", "任务名称，空值清除"), str("task", "任务记录 ID，空值清除"), str("action", "关联操作 ID，空值清除")),
		def("filters.clear", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableDiagnostic, stateLog, feature.ResultLog), "清除全部日志条件", false),
		def("follow", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableDiagnostic, stateLog, feature.ResultLog), "跟随最新日志", false, boolean("enabled", "跟随最新", true)),
		def("select", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableDiagnostic, stateLog, feature.ResultLog), "打开日志记录", false, target),
		def("task", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableDiagnostic, stateLog, feature.ResultLog), "查看任务及关联 Git 日志", false, target),
		def("detail.close", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableDiagnostic, stateLog, feature.ResultLog), "关闭日志详情", false),
		def("section", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableDiagnostic, stateLog, feature.ResultLog), "选择日志输出分区", false, choice("section", "分区", true, "command", "stdin", "stdout", "stderr")),
		def("wrap", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableDiagnostic, stateLog, feature.ResultLog), "日志输出自动换行", false, boolean("enabled", "自动换行", true)),
		def("find", handleReader, feature.AdmitForeground, undoNone, contract(availableDiagnostic, stateLog, feature.ResultReader), "查找日志输出", false, str("query", "查找文本"), boolean("caseSensitive", "区分大小写", false), boolean("wholeWord", "全词匹配", false), boolean("regexp", "正则表达式", false), boolean("inSelection", "仅选中范围", false)),
		def("find.move", handleReader, feature.AdmitForeground, undoNone, contract(availableDiagnostic, stateLog, feature.ResultReader), "上一个或下一个日志匹配", false, choice("direction", "方向", true, "next", "previous")),
		def("find.close", handleReader, feature.AdmitForeground, undoNone, contract(availableDiagnostic, stateLog, feature.ResultReader), "关闭日志输出查找", false),
		def("copy", handleClipboard, feature.AdmitResolved, undoNone, contract(availableDiagnostic, stateExternalOutput, feature.ResultExternal), "复制日志", false, choice("scope", "内容", true, "filtered", "record", "section")),
		def("export", handleExport, feature.AdmitResolved, undoNone, contract(availableDiagnostic, stateExternalOutput, feature.ResultExternal), "导出日志…", true, choice("scope", "内容", true, "filtered", "bundle", "record", "section")),
		def("clean", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableDiagnostic, stateLog, feature.ResultLog), "清理日志", true, choice("mode", "清理范围", true, "expired", "all")),
		def("settings", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableDiagnostic, stateLog, feature.ResultLog), "打开日志设置", false),
		def("operations", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableDiagnostic, stateLog, feature.ResultLog), "返回关联操作历史", false),
	}
}

func (a *App) bindDiagnosticServices(c *ui.Context) {
	a.diagnostic.services = c.Services()
	a.diagnostic.servicesReady = true
}
func diagnosticSourceID(v string) string {
	switch v {
	case "全部运行":
		return "all"
	case "上次运行":
		return "previous"
	}
	return "current"
}
func diagnosticKindID(v string) string {
	switch v {
	case "应用任务":
		return "app"
	case "Git 调用":
		return "git"
	}
	return "all"
}
func diagnosticResultID(v string) string {
	switch v {
	case "仅异常":
		return "abnormal"
	case "正在运行":
		return "running"
	}
	return "all"
}
func diagnosticLevelID(v string) string {
	if v == "" || v == "全部级别" {
		return "all"
	}
	return v
}
func diagnosticSectionID(v string) string {
	if v == "" || v == "命令" {
		return "command"
	}
	return v
}
func (a *App) diagnosticRecord(key string) (diagnostic.Entry, error) {
	for _, e := range a.diagnostic.entries {
		if diagnosticKey(e) == key {
			return e, nil
		}
	}
	return diagnostic.Entry{}, fmt.Errorf("日志记录不存在或已不再保留：%s", key)
}
func (a *App) diagnosticCommandDisabled(id string) string {
	if (id == "diagnostics.clean" || diagnosticReadCommand(id)) && a.win == nil && a.uiPost == nil {
		return "此命令需要应用窗口"
	}
	d := &a.diagnostic
	if !d.open && !d.detailOpen && !(id == "diagnostics.cancel" && a.diagnosticExportOwned()) {
		return "请先打开诊断控制台"
	}
	switch id {
	case "diagnostics.cancel":
		if !d.job.Busy && !d.liveJob.Busy && !a.diagnosticExportOwned() {
			return "当前没有日志任务"
		}
	case "diagnostics.refresh", "diagnostics.clean":
		if d.job.Busy {
			return "请等待日志读取结束，或先取消"
		}
	case "diagnostics.export":
		if a.exportJob.Busy || a.chooseJob.Busy {
			return "请等待文件对话框结束"
		}
	case "diagnostics.copy":
		if !d.servicesReady {
			return "此命令需要应用窗口"
		}
	case "diagnostics.operations":
		if !d.fromOperations {
			return "当前日志未从操作历史打开"
		}
	}
	switch id {
	case "diagnostics.detail.close":
		if !d.detailOpen {
			return "请先打开日志详情"
		}
	case "diagnostics.section", "diagnostics.wrap", "diagnostics.find", "diagnostics.find.move", "diagnostics.find.close":
		if !d.detailOpen || !d.detailLoaded {
			return "请先打开已加载的日志详情"
		}
	}
	return ""
}
func (a *App) validateDiagnosticCommand(id string, args cmdexec.Args) error {
	if id == "diagnostics.clean" {
		_, err := a.resolveDiagnosticMaintenance(args)
		return err
	}
	if id == "diagnostics.cancel" {
		_, err := a.resolveDiagnosticCancel(args)
		return err
	}
	if id == "diagnostics.copy" || id == "diagnostics.export" {
		return a.validateDiagnosticTransfer(id, args)
	}
	if diagnosticConsoleCommand(id) {
		_, err := a.resolveDiagnosticConsole(id, args)
		return err
	}
	d := &a.diagnostic
	switch id {
	case "diagnostics.find", "diagnostics.find.move", "diagnostics.find.close":
		if d.detail.Detail == nil {
			return fmt.Errorf("此记录没有命令输出")
		}
		if id != "diagnostics.find" {
			ed := d.detailTexts[diagnosticSectionKey(d.detailSection)]
			if ed == nil || !d.detailReading[diagnosticSectionKey(d.detailSection)].FindOpen {
				return fmt.Errorf("请先打开输出查找")
			}
		}
	}
	return nil
}
