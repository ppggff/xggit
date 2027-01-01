package theme

import (
	"xggit/internal/feature"
	"xggit/internal/themeedit"
)

const (
	editorCommand    = "theme.editor"
	duplicateCommand = "theme.duplicate"
	cancelCommand    = "theme.cancel"
	importCommand    = "theme.import"
	exportCommand    = "theme.export"
)

const (
	editable     feature.AvailabilityID = "theme-edit"
	typeable     feature.AvailabilityID = "theme-draft"
	transferring feature.AvailabilityID = "theme-file"
)

const stateContract feature.StateID = "theme"

// Feature is everything the theme editor adds to the application.
func Feature() feature.Feature[Host] {
	text := func(name, title string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string"}
	}
	required := func(p feature.Parameter) feature.Parameter {
		p.Required = true
		return p
	}
	choice := func(name, title string, values ...string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string", Required: true, Enum: values}
	}
	token := text("projectionToken", "主题草稿版本")
	return feature.Feature[Host]{
		Name: "theme", Parts: []feature.Part{feature.NewPart("AppSavedPanels", RestorePanel)},
		States: []feature.StateContract{{
			ID: string(stateContract), Owners: []string{"application-settings", "current-run"},
			Fields:      []string{"themes", "themePreview", "panels", "settingsForm"},
			Default:     "defaults()原主题/主题编辑初值；草稿/预览/已应用调色板分离",
			Save:        "原settings、主题目录文件及workspace编辑草稿/阅读；导出仅显式目标",
			SaveFailure: "保旧有效主题/设置与未提交草稿；已完成外部前缀如实报告",
			Restore:     "直接安装主题/草稿，Context只拿值副本；不apply/preview/save/import/export",
		}},
		Rules: []feature.Rule[Host]{{ID: editable, Unavailable: unavailable}, {ID: typeable, Unavailable: unavailable}, {ID: transferring, Unavailable: unavailable, Windowless: true}},
		Commands: []feature.Command[Host]{
			feature.NewCommand(feature.Definition{
				ID: "theme.filter", Outcomes: feature.Publishes(themeApplied), Title: "筛选主题颜色", Action: "theme",
				Parameters: []feature.Parameter{text("query", "搜索颜色"), {Name: "modifiedOnly", Title: "仅已修改", Type: "boolean"}, token},
				Admission:  feature.AdmitResolved, Availability: editable, State: stateContract, Result: feature.ResultTheme,
			}, prepareFilter),
			feature.NewCommand(feature.Definition{
				ID: "theme.role.select", Outcomes: feature.Publishes(themeApplied), Title: "选择主题颜色", Action: "theme",
				Parameters: []feature.Parameter{required(text("role", "颜色角色")), token},
				Admission:  feature.AdmitResolved, Availability: editable, State: stateContract, Result: feature.ResultTheme,
			}, prepareSelect),
			feature.NewCommand(feature.Definition{
				ID: "theme.role.move", Outcomes: feature.Publishes(themeApplied), Title: "移动颜色选择", Action: "theme",
				Parameters: []feature.Parameter{choice("direction", "选择方向", "next", "previous"), token},
				Admission:  feature.AdmitResolved, Availability: editable, State: stateContract, Result: feature.ResultTheme,
			}, prepareMove),
			feature.NewCommand(feature.Definition{
				ID: "theme.group", Outcomes: feature.Publishes(themeApplied), Title: "选择颜色分组", Action: "theme",
				Parameters: []feature.Parameter{choice("group", "颜色分组", "interface", "regions", "code", "syntax", "graph", "refs", "status", "search", "icons", "widgets"), token},
				Admission:  feature.AdmitResolved, Availability: editable, State: stateContract, Result: feature.ResultTheme,
			}, prepareGroup),
			feature.NewCommand(feature.Definition{
				ID: "theme.editor", Outcomes: feature.Publishes(themeApplied), Title: "编辑主题", Action: "theme", Parameters: []feature.Parameter{text("target", "主题 ID"), token},
				Admission: feature.AdmitResolved, Availability: editable, State: stateContract, Result: feature.ResultTheme,
			}, prepareEditor),
			feature.NewCommand(feature.Definition{
				ID: "theme.duplicate", Outcomes: feature.Publishes(themeApplied), Title: "复制主题", Action: "theme", Parameters: []feature.Parameter{text("target", "主题 ID"), token},
				Admission: feature.AdmitResolved, Availability: editable, State: stateContract, Result: feature.ResultTheme,
			}, prepareDuplicate),
			feature.NewCommand(feature.Definition{
				ID: "theme.edit", Outcomes: feature.Publishes(themeApplied), Title: "编辑主题颜色", Action: "theme",
				Parameters: []feature.Parameter{text("name", "主题名称"), text("role", "颜色角色"), text("color", "颜色值"), token},
				Admission:  feature.AdmitResolved, Availability: editable, State: stateContract, Result: feature.ResultTheme,
			}, prepareEdit),
			feature.NewCommand(feature.Definition{
				ID: "theme.draft", Outcomes: feature.Publishes("theme.draft.applied"), Title: "编辑主题草稿", Action: "theme-draft", Parameters: []feature.Parameter{
					{Name: "fields", Title: "表单草稿", Type: "object[]", Required: true, Fields: []feature.Parameter{required(text("name", "字段")), feature.DraftValue()}},
					text("role", "颜色角色"), text("projectionToken", "草稿版本"),
				},
				Admission: feature.AdmitResolved, Availability: typeable, State: stateContract, Result: feature.ResultTheme,
			}, prepareTyping),
			feature.NewCommand(feature.Definition{
				ID: "theme.preview", Outcomes: feature.Publishes(themeApplied), Title: "主题预览", Action: "theme",
				Parameters: []feature.Parameter{{Name: "visible", Title: "预览", Type: "boolean", Required: true}, token},
				Admission:  feature.AdmitResolved, Availability: editable, State: stateContract, Result: feature.ResultTheme,
			}, preparePreview),
			feature.NewCommand(feature.Definition{
				ID: "theme.save", Outcomes: feature.Publishes(themeApplied), Title: "保存并应用主题", Action: "theme", Parameters: []feature.Parameter{token},
				Admission: feature.AdmitResolved, Availability: editable, State: stateContract, Result: feature.ResultTheme,
			}, prepareSave),
			feature.NewCommand(feature.Definition{
				ID: "theme.cancel", Outcomes: feature.Publishes(themeApplied), ApplicationControl: true, Title: "取消主题编辑", Action: "theme", Parameters: []feature.Parameter{token},
				Admission: feature.AdmitResolved, Availability: editable, State: stateContract, Result: feature.ResultTheme,
			}, prepareCancel),
			feature.NewCommand(feature.Definition{
				ID: "theme.reset", Outcomes: feature.Publishes(themeApplied), Title: "还原主题颜色", Action: "theme", Parameters: []feature.Parameter{text("role", "颜色角色"), token},
				Admission: feature.AdmitResolved, Availability: editable, State: stateContract, Result: feature.ResultTheme,
			}, prepareReset),
			feature.NewCommand(feature.Definition{
				ID: "theme.select", Outcomes: feature.Publishes(themeApplied), Title: "快捷切换主题", Action: "theme", Parameters: []feature.Parameter{text("target", "主题 ID"), token},
				Admission: feature.AdmitResolved, Availability: editable, State: stateContract, Result: feature.ResultTheme,
			}, prepareChoose),
			feature.NewCommand(feature.Definition{
				ID: "theme.apply", Outcomes: feature.Publishes(themeApplied), Title: "应用主题", Action: "theme", Parameters: []feature.Parameter{text("target", "主题 ID"), token},
				Admission: feature.AdmitResolved, Availability: editable, State: stateContract, Result: feature.ResultTheme,
			}, prepareApply),
			feature.NewCommand(feature.Definition{
				ID: "theme.delete", Outcomes: feature.Publishes(themeApplied), Title: "删除自定义主题", Action: "theme", Parameters: []feature.Parameter{required(text("target", "主题 ID")), token},
				Admission: feature.AdmitResolved, Availability: editable, State: stateContract, Result: feature.ResultTheme,
			}, prepareDelete),
			feature.NewCommand(feature.Definition{
				ID: "theme.import", Outcomes: feature.Publishes("theme.imported").Reads(), Title: "导入主题", Action: "theme", Parameters: []feature.Parameter{text("path", "JSON 文件路径"), token},
				Admission: feature.AdmitForeground, Availability: transferring, State: stateContract, Result: feature.ResultTheme, Async: true, ApplicationControl: true, KeepsPalette: true,
			}, prepareImport),
			feature.NewExport(feature.Definition{
				ID: "theme.export", Outcomes: feature.ExportFile(), Title: "导出主题", Action: "theme", Parameters: []feature.Parameter{text("target", "主题 ID"), text("path", "JSON 文件路径"), token},
				Admission: feature.AdmitResolved, Availability: transferring, State: feature.StateExternalOutput, Result: feature.ResultExternal, Async: true,
			}, prepareExport),
		},
	}
}

// unavailable is why a command has nothing to act on, or "".
func unavailable(h Host, q feature.Question) string {
	busy, verifying := h.Files().Slot().Busy, h.Settings().Verifying()
	switch q.Command {
	case importCommand, exportCommand:
		if busy || h.Files().Exporting() {
			return "请等待文件对话框结束"
		}
		if q.Command == importCommand && verifying {
			return "请等待设置探测完成"
		}
		return ""
	}
	if themeedit.RequiresEditor(q.Command) && !h.Themes().State.Open() {
		return "请先打开主题编辑器"
	}
	if busy && q.Command != cancelCommand {
		return "请等待文件选择结束，或先取消"
	}
	if verifying && (q.Command == editorCommand || q.Command == duplicateCommand) {
		return "请等待设置探测完成"
	}
	return ""
}
