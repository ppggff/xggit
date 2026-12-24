package app

import "xggit/internal/feature"

func catalogCommandDefinitions() []commandDefinition {
	str := func(name, title string, required bool) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string", Required: required}
	}
	boolean := func(name, title string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "boolean"}
	}
	choice := func(name, title string, required bool, values ...string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string", Required: required, Enum: values}
	}
	def := func(id string, handler commandHandler, admission feature.Admission, undo commandUndo, contract commandContract, title string, async bool, params ...feature.Parameter) commandDefinition {
		d := commandDefinition{handler: handler, contract: contract, admission: admission, undo: undo, UICommandSpec: UICommandSpec{ID: id, Title: title, Parameters: params}, async: async, action: "catalog"}
		if catalogWriteCommand(id) || catalogPanelCommand(id) || catalogClosureCommand(id) || id == "catalog.activate" {
			d.Parameters = append(d.Parameters, str("projectionToken", "管理面板版本", false))
		}
		return d
	}
	fields := []feature.Parameter{str("name", "显示名称", false), str("group", "分组", false), boolean("favorite", "收藏"), str("git", "Git 程序", false), str("python", "远端 Python", false), str("connection", "连接配置 ID", false), str("execution", "执行配置 ID", false), choice("adapter", "SSH 策略", false, "local", "ssh-native", "ssh-helper")}
	add := []feature.Parameter{choice("kind", "来源类型", true, "local-git", "ssh-git"), str("path", "仓库路径", true), str("host", "SSH 主机", false), str("user", "SSH 用户", false), str("port", "SSH 端口", false), boolean("open", "保存后打开")}
	add = append(add, fields...)
	draft := append([]feature.Parameter{str("repository", "仓库条目 ID 或 new", false), choice("kind", "来源类型", false, "local-git", "ssh-git"), str("path", "仓库路径", false), str("host", "SSH 主机", false), str("user", "SSH 用户", false), str("port", "SSH 端口", false)}, fields...)
	draft = append(draft, str("projectionToken", "草稿版本", false))
	edit := append([]feature.Parameter{str("repository", "仓库条目 ID", true)}, fields[:5]...)
	edit = append(edit, str("target", "CLI 别名", false), choice("direction", "组内移动", false, "up", "down"))
	return append([]commandDefinition{
		def("catalog.open", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableCatalogPanel, stateCatalog, feature.ResultCatalog), "仓库管理", false, boolean("visible", "显示管理窗口")),
		def("catalog.filter", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableCatalogPanel, stateCatalog, feature.ResultCatalog), "筛选仓库目录", false, str("query", "搜索仓库", false), choice("mode", "条目范围", false, "normal", "archived", "all", "favorites"), choice("sort", "排序", false, "recent", "name", "custom")),
		def("catalog.select", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableCatalogPanel, stateCatalog, feature.ResultCatalog), "选择仓库条目", false, str("repository", "仓库条目 ID 或 new", true), choice("mode", "管理区域", false, "repositories")),
		def("catalog.draft", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableCatalog, stateCatalog, feature.ResultCatalog), "编辑仓库草稿", false, draft...),
		def("catalog.add", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availableCatalog, stateCatalog, feature.ResultCatalog), "登记已有仓库", true, add...),
		def("catalog.edit", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availableCatalogEdit, stateCatalog, feature.ResultCatalog), "编辑仓库属性与 Git", true, edit...),
		def("catalog.activate", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availableCatalog, stateCatalog, feature.ResultCatalog), "打开仓库条目", true, str("repository", "仓库条目 ID", true)),
		def("catalog.close", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableCatalogClosure, stateCatalog, feature.ResultCatalog), "关闭仓库条目", false, str("repository", "仓库条目 ID", true)),
		def("catalog.remove", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableCatalogClosure, stateCatalog, feature.ResultCatalog), "归档仓库条目", false, str("repository", "仓库条目 ID", true)),
		def("catalog.restore", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableCatalogClosure, stateCatalog, feature.ResultCatalog), "恢复仓库条目", false, str("repository", "仓库条目 ID", true)),
	}, sharedConfigurationCommands()...)
}

// sharedConfigurationCommands edit the drafts of shared profiles and change what a
// repository uses. The connections verify and save the profiles.
func sharedConfigurationCommands() []commandDefinition {
	str := func(n, t string, required bool) feature.Parameter {
		return feature.Parameter{Name: n, Title: t, Type: "string", Required: required}
	}
	def := func(id string, handler commandHandler, admission feature.Admission, undo commandUndo, contract commandContract, title string, async bool, params ...feature.Parameter) commandDefinition {
		d := commandDefinition{handler: handler, contract: contract, admission: admission, undo: undo, UICommandSpec: UICommandSpec{ID: id, Title: title, Parameters: params}, async: async, action: "catalog"}
		if catalogPanelCommand(id) || catalogSourceCommand(id) {
			d.Parameters = append(d.Parameters, str("projectionToken", "管理面板版本", false))
		}
		return d
	}
	target := str("target", "配置 ID", false)
	source := []feature.Parameter{str("repository", "仓库条目或来源 ID", true), str("kind", "来源类型", false), str("path", "仓库路径", false), str("connection", "连接配置 ID", false), str("execution", "执行配置 ID", false), str("host", "SSH 主机", false), str("user", "SSH 用户", false), str("port", "SSH 端口", false), str("git", "Git 程序", false), str("python", "远端 Python", false), str("adapter", "SSH 策略", false), str("name", "显示名称", false), str("group", "分组", false), {Name: "favorite", Title: "收藏", Type: "boolean"}}
	return []commandDefinition{
		def("catalog.section", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableCatalogPanel, stateCatalog, feature.ResultCatalog), "管理内容", false, str("mode", "管理区域", true)),
		def("catalog.profile.select", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableCatalogPanel, stateCatalog, feature.ResultCatalog), "选择共享配置", false, str("kind", "配置类型", true), str("target", "配置 ID 或 new", true)),
		def("catalog.profile.draft", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableCatalog, stateCatalog, feature.ResultCatalog), "编辑共享配置草稿", false, str("kind", "配置类型", true), target, str("name", "显示名称", false), str("host", "SSH 主机", false), str("user", "SSH 用户", false), str("port", "SSH 端口", false), str("mode", "执行后端", false), str("git", "Git 程序", false), str("python", "远端 Python", false), str("adapter", "SSH 策略", false), str("connection", "验证连接", false), str("projectionToken", "草稿版本", false)),
		def("repo.source.configure", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(feature.AvailableCatalog, stateCatalog, feature.ResultCatalog), "保存仓库来源", true, source...),
		def("repo.source.select", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(feature.AvailableCatalog, stateCatalog, feature.ResultCatalog), "切换仓库来源", true, str("repository", "仓库条目 ID", true), str("target", "来源 ID", true)),
		featureDefinition("connection.probe"),
		featureDefinition("connection.configure"),
		featureDefinition("connection.remove"),
		featureDefinition("execution.configure"),
		featureDefinition("execution.remove"),
	}
}
