package settings

import "xggit/internal/feature"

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
		Name:   "settings",
		States: []feature.StateContract{contract},
		Parts:  []feature.Part{feature.NewPart("AppSavedPanels", Restore)},
		Commands: []feature.Command[Host]{
			feature.NewCommand(feature.Definition{
				ID: "settings.edit", Title: "编辑设置草稿", Action: "settings-draft",
				Parameters: []feature.Parameter{
					{Name: "fields", Title: "设置草稿", Type: "object[]", Fields: []feature.Parameter{choice("name", "设置字段", editable...), {Name: "value", Title: "草稿值", Type: "string", Required: true}}},
					text("projectionToken", "设置草稿版本"),
					{Name: "category", Title: "设置分类", Type: "string", Enum: []string{"general", "reading", "typefaces", "list-hover", "repository", "connection", "diagnostics"}},
					text("query", "搜索设置项"),
					{Name: "reveal", Title: "定位设置项", Type: "string", Enum: editable},
				},
				Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateSettingsDraft, Result: feature.ResultAuxiliary,
			}, prepareEdit),
			feature.NewCommand(feature.Definition{
				ID: "interface.zoom", Title: "界面缩放", Action: "settings",
				Parameters: []feature.Parameter{choice("direction", "缩放方式", "in", "out", "reset")},
				Admission:  feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateSettings, Result: feature.ResultAuxiliary,
			}, prepareZoom),
			feature.NewCommand(feature.Definition{
				ID: "activity.configure", Title: "设置活动动画", Action: "settings",
				Parameters: []feature.Parameter{{Name: "enabled", Title: "启用动画", Type: "boolean", Required: true}, bar},
				Admission:  feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateSettings, Result: feature.ResultAuxiliary,
			}, prepareMotion),
			feature.NewCommand(feature.Definition{
				ID: "toolbar.configure", Title: "设置标题栏快捷入口数", Action: "settings",
				Parameters: []feature.Parameter{choice("count", "快捷入口数", "0", "1", "2", "3", "4", "5"), bar},
				Admission:  feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateSettings, Result: feature.ResultAuxiliary,
			}, prepareSlots),
		},
	}
}
