package app

func catalogCommandDefinitions() []commandDefinition {
	str := func(name, title string, required bool) UIParameter {
		return UIParameter{Name: name, Title: title, Type: "string", Required: required}
	}
	boolean := func(name, title string) UIParameter { return UIParameter{Name: name, Title: title, Type: "boolean"} }
	choice := func(name, title string, required bool, values ...string) UIParameter {
		return UIParameter{Name: name, Title: title, Type: "string", Required: required, Enum: values}
	}
	def := func(id string, handler commandHandler, admission commandAdmission, undo commandUndo, contract commandContract, title string, async bool, params ...UIParameter) commandDefinition {
		d := commandDefinition{handler: handler, contract: contract, admission: admission, undo: undo, UICommandSpec: UICommandSpec{ID: id, Title: title, Parameters: params}, async: async, action: "catalog"}
		if catalogWriteCommand(id) || catalogPanelCommand(id) || catalogClosureCommand(id) || id == "catalog.activate" {
			d.Parameters = append(d.Parameters, str("projectionToken", "管理面板版本", false))
		}
		return d
	}
	fields := []UIParameter{str("name", "显示名称", false), str("group", "分组", false), boolean("favorite", "收藏"), str("git", "Git 程序", false), str("python", "远端 Python", false), str("connection", "连接配置 ID", false), str("execution", "执行配置 ID", false), choice("adapter", "SSH 策略", false, "local", "ssh-native", "ssh-helper")}
	add := []UIParameter{choice("kind", "来源类型", true, "local-git", "ssh-git"), str("path", "仓库路径", true), str("host", "SSH 主机", false), str("user", "SSH 用户", false), str("port", "SSH 端口", false), boolean("open", "保存后打开")}
	add = append(add, fields...)
	draft := append([]UIParameter{str("repository", "仓库条目 ID 或 new", false), choice("kind", "来源类型", false, "local-git", "ssh-git"), str("path", "仓库路径", false), str("host", "SSH 主机", false), str("user", "SSH 用户", false), str("port", "SSH 端口", false)}, fields...)
	draft = append(draft, str("projectionToken", "草稿版本", false))
	edit := append([]UIParameter{str("repository", "仓库条目 ID", true)}, fields[:5]...)
	edit = append(edit, str("target", "CLI 别名", false), choice("direction", "组内移动", false, "up", "down"))
	return append([]commandDefinition{
		def("catalog.open", handleAuxiliary, admitResolved, undoNone, contract(availableCatalogPanel, stateCatalog, resultCatalog), "仓库管理", false, boolean("visible", "显示管理窗口")),
		def("catalog.filter", handleAuxiliary, admitResolved, undoNone, contract(availableCatalogPanel, stateCatalog, resultCatalog), "筛选仓库目录", false, str("query", "搜索仓库", false), choice("mode", "条目范围", false, "normal", "archived", "all", "favorites"), choice("sort", "排序", false, "recent", "name", "custom")),
		def("catalog.select", handleAuxiliary, admitResolved, undoNone, contract(availableCatalogPanel, stateCatalog, resultCatalog), "选择仓库条目", false, str("repository", "仓库条目 ID 或 new", true), choice("mode", "管理区域", false, "repositories")),
		def("catalog.draft", handleAuxiliary, admitResolved, undoNone, contract(availableCatalog, stateCatalog, resultCatalog), "编辑仓库草稿", false, draft...),
		def("catalog.add", handleReadLifecycle, admitExplicitOwner, undoNone, contract(availableCatalog, stateCatalog, resultCatalog), "登记已有仓库", true, add...),
		def("catalog.edit", handleReadLifecycle, admitExplicitOwner, undoNone, contract(availableCatalogEdit, stateCatalog, resultCatalog), "编辑仓库属性与 Git", true, edit...),
		def("catalog.activate", handleReadLifecycle, admitExplicitOwner, undoNone, contract(availableCatalog, stateCatalog, resultCatalog), "打开仓库条目", true, str("repository", "仓库条目 ID", true)),
		def("catalog.close", handleAuxiliary, admitResolved, undoNone, contract(availableCatalogClosure, stateCatalog, resultCatalog), "关闭仓库条目", false, str("repository", "仓库条目 ID", true)),
		def("catalog.remove", handleAuxiliary, admitResolved, undoNone, contract(availableCatalogClosure, stateCatalog, resultCatalog), "归档仓库条目", false, str("repository", "仓库条目 ID", true)),
		def("catalog.restore", handleAuxiliary, admitResolved, undoNone, contract(availableCatalogClosure, stateCatalog, resultCatalog), "恢复仓库条目", false, str("repository", "仓库条目 ID", true)),
	}, profileCommandDefinitions()...)
}
