package settings

import (
	"slices"
	"xggit/internal/feature"
)

const stateMotion feature.StateID = "activity-animation"

var contract = feature.StateContract{
	ID: string(feature.StateSettingsDraft), Owners: []string{"application-settings", "current-run"},
	Fields:      []string{"settingsForm", "settingsNumbers", "inputDrafts", "panels", "sshProbe"},
	Default:     "从已应用设置派生，没有时用程序默认值；打开时从已应用值准备独立草稿；category缺省general，切分类保留整份草稿",
	Save:        "原workspace inputs/面板姿态及SettingsCategory；分类仅保存会话，不写settings；仅明确apply/configure保存应用settings",
	SaveFailure: "草稿保留，旧已应用设置和有效文件保持",
	Restore:     "直接装草稿/原生阅读，不提交/探测/焦点或连接",
}

// Feature is everything the settings add to the application, apart from opening
// the window and saving the form: those also concern other windows and the
// program that runs Git.
func Feature() feature.Feature[Host] {
	text := func(name, title string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string"}
	}
	choice := func(name, title string, values ...string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string", Required: true, Enum: values}
	}
	bar := text("projectionToken", "标题栏设置版本")
	return feature.Feature[Host]{
		Name: "settings",
		States: []feature.StateContract{contract, {ID: string(stateMotion), Owners: []string{"application-settings"}, Fields: []string{"activity.animationEnabled"},
			Default: "活动动画默认启用，绘制仍遵守系统减弱动态效果偏好", Save: "明确提交后保存到应用设置。设置表单中的待提交值独立保存", SaveFailure: "保留原动画偏好、有效文件和未提交输入", Restore: "安装偏好，不打开面板，不重启任何任务"}},
		Parts: []feature.Part{feature.NewPart("AppSavedPanels", Restore)},
		Commands: []feature.Command[Host]{
			feature.NewCommand(feature.Definition{
				ID: "settings.edit", Outcomes: feature.Publishes("settings.category.applied", "settings.draft.applied", "settings.reveal.applied", "settings.search.applied"), Title: "编辑设置草稿", Action: "settings-draft",
				Parameters: []feature.Parameter{
					{Name: "fields", Title: "设置草稿", Type: "object[]", Fields: []feature.Parameter{choice("name", "设置字段", slices.Clone(catalog.editable)...), feature.DraftValue()}},
					text("projectionToken", "设置草稿版本"),
					{Name: "category", Title: "设置分类", Type: "string", Enum: categoryValues()},
					text("query", "搜索设置项"),
					{Name: "reveal", Title: "定位设置项", Type: "string", Enum: slices.Clone(catalog.editable)},
				},
				Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateSettingsDraft, Result: feature.ResultAuxiliary,
			}, prepareEdit),
			feature.NewCommand(feature.Definition{
				ID: "interface.zoom", Outcomes: feature.Publishes("settings.interface.zoom.saved"), Title: "界面缩放", Action: "settings",
				Parameters: []feature.Parameter{choice("direction", "缩放方式", "in", "out", "reset")},
				Admission:  feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateSettings, Result: feature.ResultAuxiliary,
			}, prepareZoom),
			feature.NewCommand(feature.Definition{
				ID: "activity.configure", Outcomes: feature.Publishes(barSaved), Title: "设置活动动画", Action: "settings",
				Parameters: []feature.Parameter{{Name: "enabled", Title: "启用动画", Type: "boolean", Required: true}, bar},
				Admission:  feature.AdmitResolved, Availability: feature.AvailableBase, State: stateMotion, Result: feature.ResultAuxiliary,
			}, prepareMotion),
			feature.NewCommand(feature.Definition{
				ID: "toolbar.configure", Outcomes: feature.Publishes(barSaved), Title: "设置标题栏快捷入口数", Action: "settings",
				Parameters: []feature.Parameter{choice("count", "快捷入口数", slotValues()...), bar},
				Admission:  feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateSettings, Result: feature.ResultAuxiliary,
			}, prepareSlots),
		},
	}
}
