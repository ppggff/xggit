package app

import "xggit/internal/feature"

import "strings"

func managementCommand(id string) bool {
	return strings.HasPrefix(id, "catalog.") || strings.HasPrefix(id, "connection.") || strings.HasPrefix(id, "execution.") || strings.HasPrefix(id, "repo.source.")
}
func profileCommandDefinitions() []commandDefinition {
	str := func(n, t string, required bool) feature.Parameter {
		return feature.Parameter{Name: n, Title: t, Type: "string", Required: required}
	}
	def := func(id string, handler commandHandler, admission feature.Admission, undo commandUndo, contract commandContract, title string, async bool, params ...feature.Parameter) commandDefinition {
		d := commandDefinition{handler: handler, contract: contract, admission: admission, undo: undo, UICommandSpec: UICommandSpec{ID: id, Title: title, Parameters: params}, async: async, action: "catalog"}
		if catalogPanelCommand(id) || sharedProfileCommand(id) || catalogSourceCommand(id) {
			d.Parameters = append(d.Parameters, str("projectionToken", "管理面板版本", false))
		}
		return d
	}
	target := str("target", "配置 ID", false)
	fields := []feature.Parameter{target, str("name", "显示名称", false), str("host", "SSH 主机", false), str("user", "SSH 用户", false), str("port", "SSH 端口", false)}
	source := []feature.Parameter{str("repository", "仓库条目或来源 ID", true), str("kind", "来源类型", false), str("path", "仓库路径", false), str("connection", "连接配置 ID", false), str("execution", "执行配置 ID", false), str("host", "SSH 主机", false), str("user", "SSH 用户", false), str("port", "SSH 端口", false), str("git", "Git 程序", false), str("python", "远端 Python", false), str("adapter", "SSH 策略", false), str("name", "显示名称", false), str("group", "分组", false), {Name: "favorite", Title: "收藏", Type: "boolean"}}
	return []commandDefinition{
		def("catalog.section", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableCatalogPanel, stateCatalog, feature.ResultCatalog), "管理内容", false, str("mode", "管理区域", true)),
		def("catalog.profile.select", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableCatalogPanel, stateCatalog, feature.ResultCatalog), "选择共享配置", false, str("kind", "配置类型", true), str("target", "配置 ID 或 new", true)),
		def("catalog.profile.draft", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableCatalog, stateCatalog, feature.ResultCatalog), "编辑共享配置草稿", false, str("kind", "配置类型", true), target, str("name", "显示名称", false), str("host", "SSH 主机", false), str("user", "SSH 用户", false), str("port", "SSH 端口", false), str("mode", "执行后端", false), str("git", "Git 程序", false), str("python", "远端 Python", false), str("adapter", "SSH 策略", false), str("connection", "验证连接", false), str("projectionToken", "草稿版本", false)),
		def("repo.source.configure", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availableSharedProfile, stateCatalog, feature.ResultCatalog), "保存仓库来源", true, source...),
		def("repo.source.select", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availableSharedProfile, stateCatalog, feature.ResultCatalog), "切换仓库来源", true, str("repository", "仓库条目 ID", true), str("target", "来源 ID", true)),
		def("connection.probe", handleProfile, feature.AdmitForeground, undoNone, contract(availableSharedProfile, stateCatalog, feature.ResultCatalog), "测试连接配置", true, fields...),
		def("connection.configure", handleProfile, feature.AdmitForeground, undoNone, contract(availableSharedProfile, stateCatalog, feature.ResultCatalog), "保存连接配置", true, fields...),
		def("connection.remove", handleProfile, feature.AdmitForeground, undoNone, contract(availableSharedProfile, stateCatalog, feature.ResultCatalog), "删除连接配置", false, str("target", "配置 ID", true)),
		def("execution.configure", handleProfile, feature.AdmitForeground, undoNone, contract(availableSharedProfile, stateCatalog, feature.ResultCatalog), "保存执行配置", true, target, str("name", "显示名称", false), str("kind", "执行后端", false), str("git", "Git 程序", false), str("python", "远端 Python", false), str("adapter", "SSH 策略", false), str("connection", "验证连接", false)),
		def("execution.remove", handleProfile, feature.AdmitForeground, undoNone, contract(availableSharedProfile, stateCatalog, feature.ResultCatalog), "删除执行配置", false, str("target", "配置 ID", true)),
	}
}
