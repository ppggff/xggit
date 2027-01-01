package logs

import "xggit/internal/feature"

const (
	openCommand    = "diagnostics.open"
	closeCommand   = "diagnostics.close"
	refreshCommand = "diagnostics.refresh"
	cancelCommand  = "diagnostics.cancel"
	copyCommand    = "diagnostics.copy"
	exportCommand  = "diagnostics.export"
	cleanCommand   = "diagnostics.clean"

	// Available admits the commands that need the console.
	Available feature.AvailabilityID = "diagnostic"
	readable  feature.AvailabilityID = "diagnostic-read"
	openable  feature.AvailabilityID = "diagnostic-open"
)

func text(name, title string) feature.Parameter {
	return feature.Parameter{Name: name, Title: title, Type: "string"}
}

func required(p feature.Parameter) feature.Parameter {
	p.Required = true
	return p
}

func choice(name, title string, values ...string) feature.Parameter {
	return feature.Parameter{Name: name, Title: title, Type: "string", Enum: values}
}

func unavailable(h Host, q feature.Question) string { return h.Logs().Unavailable(h, q.Command) }

// Feature is everything the logs add to the application.
func Feature() feature.Feature[Host] {
	token := text("projectionToken", "日志控制台版本")
	record := required(text("target", "记录 ID（完整运行身份/数字 ID）"))
	enabled := func(title string) feature.Parameter {
		return feature.Parameter{Name: "enabled", Title: title, Type: "boolean", Required: true}
	}
	return feature.Feature[Host]{
		Name: "logs",
		States: []feature.StateContract{{
			ID: string(feature.StateLog), Owners: []string{"application-settings", "current-run"},
			Fields:      []string{"diagnostics", "readers", "panels"},
			Default:     "原logconsole defaults和空已加载结果；阅读/过滤独立",
			Save:        "原settings/workspace日志偏好、过滤和Reading；正文任务/PID不保存",
			SaveFailure: "原有效配置保持；清理/导出等外部实际前缀独立报告",
			Restore:     "直接装偏好/阅读，必要独立读取；不重放清理、复制或旧跟随任务",
		}},
		Rules: []feature.Rule[Host]{{ID: Available, Unavailable: unavailable}, {ID: readable, Unavailable: unavailable}, {ID: openable, Unavailable: unavailable}},
		Parts: []feature.Part{saved},
		Commands: []feature.Command[Host]{
			feature.NewCommand(feature.Definition{
				ID: "diagnostics.open", Outcomes: feature.Publishes("log.console.opened", "log.console.refreshed", "log.snapshot.loaded", "log.snapshot.partial").Reads().Closes("commands", "activity", "operations", "settings"), Title: "诊断控制台", Action: "open-panel", Parameters: []feature.Parameter{token},
				Admission: feature.AdmitResolved, Availability: openable, State: feature.StateLog, Result: feature.ResultLog, Async: true, ApplicationControl: true,
			}, prepareOpen),
			feature.NewCommand(feature.Definition{
				ID: "diagnostics.close", Outcomes: feature.Publishes("log.console.closed", "task.cancel.requested"), Title: "关闭日志控制台", Action: "diagnostics", Parameters: []feature.Parameter{token},
				Admission: feature.AdmitResolved, Availability: Available, State: feature.StateLog, Result: feature.ResultLog, ApplicationControl: true,
			}, prepareClose),
			feature.NewCommand(feature.Definition{
				ID: "diagnostics.refresh", Outcomes: feature.Publishes("log.snapshot.loaded", "log.snapshot.partial").Reads(), Title: "刷新日志", Action: "diagnostics", Parameters: []feature.Parameter{token},
				Admission: feature.AdmitResolved, Availability: readable, State: feature.StateLog, Result: feature.ResultLog, Async: true, ApplicationControl: true,
			}, prepareRefresh),
			feature.NewCommand(feature.Definition{
				ID: "diagnostics.cancel", Outcomes: feature.Publishes("task.cancel.requested"), Title: "取消日志任务", Action: "diagnostics",
				Parameters: []feature.Parameter{required(choice("target", "任务", "read", "export")), text("taskToken", "日志任务版本"), token},
				Admission:  feature.AdmitResolved, Availability: Available, State: feature.StateLog, Result: feature.ResultCancel, ApplicationControl: true,
			}, prepareCancel),
			feature.NewCommand(feature.Definition{
				ID: "diagnostics.filter", Outcomes: feature.Publishes("log.filters.applied"), Title: "筛选日志", Action: "diagnostics",
				Parameters: []feature.Parameter{
					text("query", "搜索文本"), choice("source", "运行范围", "current", "previous", "all"), choice("kind", "类型", "all", "app", "git"),
					choice("result", "结果", "all", "abnormal", "running"), choice("level", "级别", "all", "INFO", "WARN", "ERROR"),
					text("repository", "日志仓库键，空值清除"), text("operation", "任务名称，空值清除"), text("task", "任务记录 ID，空值清除"), text("action", "关联操作 ID，空值清除"), token,
				},
				Admission: feature.AdmitResolved, Availability: Available, State: feature.StateLog, Result: feature.ResultLog, ApplicationControl: true,
			}, prepareFilter),
			feature.NewCommand(feature.Definition{
				ID: "diagnostics.filters.clear", Outcomes: feature.Publishes("log.filters.applied"), Title: "清除全部日志条件", Action: "diagnostics", Parameters: []feature.Parameter{token},
				Admission: feature.AdmitResolved, Availability: Available, State: feature.StateLog, Result: feature.ResultLog, ApplicationControl: true,
			}, prepareClear),
			feature.NewCommand(feature.Definition{
				ID: "diagnostics.follow", Outcomes: feature.Publishes("log.follow.applied"), Title: "跟随最新日志", Action: "diagnostics", Parameters: []feature.Parameter{enabled("跟随最新"), token},
				Admission: feature.AdmitResolved, Availability: Available, State: feature.StateLog, Result: feature.ResultLog, ApplicationControl: true,
			}, prepareFollow),
			feature.NewCommand(feature.Definition{
				ID: "diagnostics.select", Outcomes: feature.Publishes("log.record.selected"), Title: "打开日志记录", Action: "diagnostics", Parameters: []feature.Parameter{record, token},
				Admission: feature.AdmitResolved, Availability: Available, State: feature.StateLog, Result: feature.ResultLog, ApplicationControl: true,
			}, prepareSelect),
			feature.NewCommand(feature.Definition{
				ID: "diagnostics.task", Outcomes: feature.Publishes("log.task.applied"), Title: "查看任务及关联 Git 日志", Action: "diagnostics", Parameters: []feature.Parameter{record, token},
				Admission: feature.AdmitResolved, Availability: Available, State: feature.StateLog, Result: feature.ResultLog, ApplicationControl: true,
			}, prepareTask),
			feature.NewCommand(feature.Definition{
				ID: "diagnostics.detail.close", Outcomes: feature.Publishes("log.detail.closed"), Title: "关闭日志详情", Action: "diagnostics", Parameters: []feature.Parameter{token},
				Admission: feature.AdmitResolved, Availability: Available, State: feature.StateLog, Result: feature.ResultLog, ApplicationControl: true,
			}, prepareCloseRecord),
			feature.NewCommand(feature.Definition{
				ID: "diagnostics.section", Outcomes: feature.Publishes("log.section.applied"), Title: "选择日志输出分区", Action: "diagnostics",
				Parameters: []feature.Parameter{required(choice("section", "分区", "command", "stdin", "stdout", "stderr")), token},
				Admission:  feature.AdmitResolved, Availability: Available, State: feature.StateLog, Result: feature.ResultLog, ApplicationControl: true,
			}, prepareSection),
			feature.NewCommand(feature.Definition{
				ID: "diagnostics.wrap", Outcomes: feature.Publishes("log.wrap.applied"), Title: "日志输出自动换行", Action: "diagnostics", Parameters: []feature.Parameter{enabled("自动换行"), token},
				Admission: feature.AdmitResolved, Availability: Available, State: feature.StateLog, Result: feature.ResultLog, ApplicationControl: true,
			}, prepareWrap),
			feature.NewCopy(feature.Definition{
				ID: "diagnostics.copy", Outcomes: feature.Publishes("clipboard.written"), Title: "复制日志", Action: "diagnostics",
				Parameters: []feature.Parameter{required(choice("scope", "内容", "filtered", "record", "section")), token},
				Admission:  feature.AdmitResolved, Availability: Available, State: feature.StateExternalOutput, Result: feature.ResultExternal,
			}, prepareCopy),
			feature.NewExport(feature.Definition{
				ID: "diagnostics.export", Outcomes: feature.ExportFile(), Title: "导出日志…", Action: "diagnostics",
				Parameters: []feature.Parameter{required(choice("scope", "内容", "filtered", "bundle", "record", "section")), token},
				Admission:  feature.AdmitResolved, Availability: Available, State: feature.StateExternalOutput, Result: feature.ResultExternal, Async: true,
			}, prepareExport),
			feature.NewCommand(feature.Definition{
				ID: "diagnostics.clean", Outcomes: cleanStages, Title: "清理日志", Action: "diagnostics",
				Parameters: []feature.Parameter{required(choice("mode", "清理范围", "expired", "all")), token},
				Admission:  feature.AdmitResolved, Availability: Available, State: feature.StateLog, Result: feature.ResultLog, Async: true,
			}, prepareClean),
		},
	}
}
