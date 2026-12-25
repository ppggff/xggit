package catalog

import "xggit/internal/feature"

// AvailableChange admits the commands that change the catalog.
const AvailableChange feature.AvailabilityID = "catalog-write"

// Feature is everything the catalog adds to the application.
func Feature() feature.Feature[Host] {
	text := func(name, title string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string"}
	}
	required := func(p feature.Parameter) feature.Parameter {
		p.Required = true
		return p
	}
	choice := func(name, title string, values ...string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string", Enum: values}
	}
	boolean := func(name, title string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "boolean"}
	}
	token, draftToken := text("projectionToken", "管理面板版本"), text("projectionToken", "草稿版本")
	return feature.Feature[Host]{
		Name:  "catalog",
		Parts: []feature.Part{saved},
		Rules: []feature.Rule[Host]{
			{ID: AvailableWindow, Unavailable: func(h Host, q feature.Question) string { return windowUnavailable(h, q.Command) }},
			{ID: AvailableChange, First: true, Unavailable: func(h Host, _ feature.Question) string { return busy(h) }},
		},
		Commands: []feature.Command[Host]{
			feature.NewCommand(feature.Definition{
				ID: "catalog.open", Title: "仓库管理", Action: "catalog", Parameters: []feature.Parameter{boolean("visible", "显示管理窗口"), token},
				Admission: feature.AdmitResolved, Availability: AvailableWindow, State: feature.StateCatalog, Result: feature.ResultCatalog,
			}, prepareOpen),
			feature.NewCommand(feature.Definition{
				ID: "catalog.filter", Title: "筛选仓库目录", Action: "catalog",
				Parameters: []feature.Parameter{text("query", "搜索仓库"), choice("mode", "条目范围", "normal", "archived", "all", "favorites"), choice("sort", "排序", "recent", "name", "custom"), token},
				Admission:  feature.AdmitResolved, Availability: AvailableWindow, State: feature.StateCatalog, Result: feature.ResultCatalog,
			}, prepareFilter),
			feature.NewCommand(feature.Definition{
				ID: "catalog.select", Title: "选择仓库条目", Action: "catalog",
				Parameters: []feature.Parameter{required(text("repository", "仓库条目 ID 或 new")), choice("mode", "管理区域", Repositories), token},
				Admission:  feature.AdmitResolved, Availability: AvailableWindow, State: feature.StateCatalog, Result: feature.ResultCatalog,
			}, prepareSelect),
			feature.NewCommand(feature.Definition{
				ID: "catalog.section", Title: "管理内容", Action: "catalog", Parameters: []feature.Parameter{required(text("mode", "管理区域")), token},
				Admission: feature.AdmitResolved, Availability: AvailableWindow, State: feature.StateCatalog, Result: feature.ResultCatalog,
			}, prepareSection),
			feature.NewCommand(feature.Definition{
				ID: "catalog.profile.select", Title: "选择共享配置", Action: "catalog",
				Parameters: []feature.Parameter{required(text("kind", "配置类型")), required(text("target", "配置 ID 或 new")), token},
				Admission:  feature.AdmitResolved, Availability: AvailableWindow, State: feature.StateCatalog, Result: feature.ResultCatalog,
			}, prepareSelectProfile),
			feature.NewCommand(feature.Definition{
				ID: "catalog.draft", Title: "编辑仓库草稿", Action: "catalog",
				Parameters: []feature.Parameter{
					text("repository", "仓库条目 ID 或 new"), choice("kind", "来源类型", localGit, sshGit), text("path", "仓库路径"), text("host", "SSH 主机"), text("user", "SSH 用户"), text("port", "SSH 端口"),
					text("name", "显示名称"), text("group", "分组"), boolean("favorite", "收藏"), text("git", "Git 程序"), text("python", "远端 Python"), text("connection", "连接配置 ID"), text("execution", "执行配置 ID"),
					choice("adapter", "SSH 策略", "local", "ssh-native", "ssh-helper"), draftToken,
				},
				Admission: feature.AdmitResolved, Availability: AvailableChange, State: feature.StateCatalog, Result: feature.ResultCatalog,
			}, prepareDraft),
			feature.NewCommand(feature.Definition{
				ID: "catalog.profile.draft", Title: "编辑共享配置草稿", Action: "catalog",
				Parameters: []feature.Parameter{
					required(text("kind", "配置类型")), text("target", "配置 ID"), text("name", "显示名称"), text("host", "SSH 主机"), text("user", "SSH 用户"), text("port", "SSH 端口"), text("mode", "执行后端"),
					text("git", "Git 程序"), text("python", "远端 Python"), text("adapter", "SSH 策略"), text("connection", "验证连接"), draftToken,
				},
				Admission: feature.AdmitResolved, Availability: AvailableChange, State: feature.StateCatalog, Result: feature.ResultCatalog,
			}, prepareProfileDraft),
		},
	}
}
