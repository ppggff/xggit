package catalog

import "xggit/internal/feature"

// AvailableChange admits the commands that change the catalog.
const AvailableChange feature.AvailabilityID = "catalog-write"

// Saving a new entry may immediately run the same activation as opening
// an existing one. In particular, discovery can refine the source again.
var (
	openEntry    = feature.Publishes(observedSource, "repository.discovered", "repository.activated", "repository.installed", "repository.worktree.applied").And(feature.RestorePage(), activationClose()).ChangesRepository()
	addEntry     = feature.Publishes(registeredEntry, "catalog.panel.changed", "repository.validated").And(openEntry)
	editEntry    = feature.Publishes(configuredEntry, orderedEntry, "catalog.panel.changed", "repository.validated", "repository.reloaded").And(feature.RestorePage()).ChangesRepository()
	bindEntry    = feature.Publishes("catalog.panel.changed", "catalog.source.bound", "repository.closed", "repository.reconfigured", "repository.reloaded", "repository.validated", "repository.worktree.applied").And(feature.RestorePage()).ChangesRepository()
	closeEntry   = feature.Publishes("repository.closed", "repository.activated").ChangesRepository()
	removeEntry  = feature.Publishes(archivedEntry).And(closeEntry)
	restoreEntry = feature.Publishes(restoredEntry)
)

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
			{ID: availableCatalogEdit, Windowless: true, Unavailable: func(h Host, _ feature.Question) string { return busy(h) }},
			{ID: availableCatalogClosure, Unavailable: func(h Host, _ feature.Question) string { return busy(h) }},
			{ID: AvailableWindow, Unavailable: func(h Host, q feature.Question) string { return windowUnavailable(h, q.Command) }},
			{ID: AvailableChange, First: true, Unavailable: func(h Host, _ feature.Question) string { return busy(h) }},
		},
		Commands: []feature.Command[Host]{
			feature.NewCommand(feature.Definition{
				ID: "catalog.add", Outcomes: addEntry, Exports: feature.PageExports(),
				Title:            "登记已有仓库",
				Action:           "catalog",
				Parameters:       []feature.Parameter{{Name: "kind", Title: "来源类型", Type: "string", Required: true, Enum: []string{"local-git", "ssh-git"}}, {Name: "path", Title: "仓库路径", Type: "string", Required: true}, {Name: "host", Title: "SSH 主机", Type: "string"}, {Name: "user", Title: "SSH 用户", Type: "string"}, {Name: "port", Title: "SSH 端口", Type: "string"}, {Name: "open", Title: "保存后打开", Type: "boolean"}, {Name: "name", Title: "显示名称", Type: "string"}, {Name: "group", Title: "分组", Type: "string"}, {Name: "favorite", Title: "收藏", Type: "boolean"}, {Name: "git", Title: "Git 程序", Type: "string"}, {Name: "python", Title: "远端 Python", Type: "string"}, {Name: "connection", Title: "连接配置 ID", Type: "string"}, {Name: "execution", Title: "执行配置 ID", Type: "string"}, {Name: "adapter", Title: "SSH 策略", Type: "string", Enum: []string{"local", "ssh-native", "ssh-helper"}}, {Name: "projectionToken", Title: "管理面板版本", Type: "string"}},
				Candidate:        true,
				Async:            true,
				CheckTypes:       true,
				CheckTargetFirst: true,
				Admission:        feature.AdmitExplicitOwner,
				Availability:     AvailableChange,
				State:            feature.StateCatalog,
				Result:           feature.ResultCatalog,
			}, addRepository),
			feature.NewCommand(feature.Definition{
				ID: "catalog.edit", Outcomes: editEntry, Exports: feature.PageExports(),
				Title:            "编辑仓库属性与 Git",
				Action:           "catalog",
				Parameters:       []feature.Parameter{{Name: "repository", Title: "仓库条目 ID", Type: "string", Required: true}, {Name: "name", Title: "显示名称", Type: "string"}, {Name: "group", Title: "分组", Type: "string"}, {Name: "favorite", Title: "收藏", Type: "boolean"}, {Name: "git", Title: "Git 程序", Type: "string"}, {Name: "python", Title: "远端 Python", Type: "string"}, {Name: "target", Title: "CLI 别名", Type: "string"}, {Name: "direction", Title: "组内移动", Type: "string", Enum: []string{"up", "down"}}, {Name: "projectionToken", Title: "管理面板版本", Type: "string"}},
				Candidate:        true,
				Async:            true,
				CheckTypes:       true,
				CheckTargetFirst: true,
				Admission:        feature.AdmitExplicitOwner,
				Availability:     availableCatalogEdit,
				State:            feature.StateCatalog,
				Result:           feature.ResultCatalog,
			}, editRepository),
			feature.NewCommand(feature.Definition{
				ID: "catalog.activate", Outcomes: openEntry, Sequence: feature.Standalone, Exports: feature.PageExports(),
				Title:            "打开仓库条目",
				Action:           "catalog",
				Parameters:       []feature.Parameter{{Name: "repository", Title: "仓库条目 ID", Type: "string", Required: true}, {Name: "projectionToken", Title: "管理面板版本", Type: "string"}},
				Candidate:        true,
				Async:            true,
				CheckTypes:       true,
				CheckTargetFirst: true,
				Admission:        feature.AdmitExplicitOwner,
				Availability:     AvailableChange,
				State:            feature.StateCatalog,
				Result:           feature.ResultCatalog,
			}, activateRepository),
			feature.NewCommand(feature.Definition{
				ID: "repo.source.configure", Outcomes: bindEntry, Exports: feature.PageExports(),
				Title:            "保存仓库来源",
				Action:           "catalog",
				Parameters:       []feature.Parameter{{Name: "repository", Title: "仓库条目或来源 ID", Type: "string", Required: true}, {Name: "kind", Title: "来源类型", Type: "string"}, {Name: "path", Title: "仓库路径", Type: "string"}, {Name: "connection", Title: "连接配置 ID", Type: "string"}, {Name: "execution", Title: "执行配置 ID", Type: "string"}, {Name: "host", Title: "SSH 主机", Type: "string"}, {Name: "user", Title: "SSH 用户", Type: "string"}, {Name: "port", Title: "SSH 端口", Type: "string"}, {Name: "git", Title: "Git 程序", Type: "string"}, {Name: "python", Title: "远端 Python", Type: "string"}, {Name: "adapter", Title: "SSH 策略", Type: "string"}, {Name: "name", Title: "显示名称", Type: "string"}, {Name: "group", Title: "分组", Type: "string"}, {Name: "favorite", Title: "收藏", Type: "boolean"}, {Name: "projectionToken", Title: "管理面板版本", Type: "string"}},
				Candidate:        true,
				Async:            true,
				CheckTypes:       true,
				CheckTargetFirst: true,
				Admission:        feature.AdmitExplicitOwner,
				Availability:     feature.AvailableCatalog,
				State:            feature.StateCatalog,
				Result:           feature.ResultCatalog,
			}, changeSourceSettings),
			feature.NewCommand(feature.Definition{
				ID: "repo.source.select", Outcomes: bindEntry, Exports: feature.PageExports(),
				Title:            "切换仓库来源",
				Action:           "catalog",
				Parameters:       []feature.Parameter{{Name: "repository", Title: "仓库条目 ID", Type: "string", Required: true}, {Name: "target", Title: "来源 ID", Type: "string", Required: true}, {Name: "projectionToken", Title: "管理面板版本", Type: "string"}},
				Candidate:        true,
				Async:            true,
				CheckTypes:       true,
				CheckTargetFirst: true,
				Admission:        feature.AdmitExplicitOwner,
				Availability:     feature.AvailableCatalog,
				State:            feature.StateCatalog,
				Result:           feature.ResultCatalog,
			}, selectSource),
			feature.NewCommand(feature.Definition{
				ID: "catalog.open", Outcomes: feature.Publishes("panel.opened", "panel.closed", "catalog.panel.changed", "task.cancel.requested").Closes("commands", "ssh", "navigator"), Title: "仓库管理", Action: "catalog", Parameters: []feature.Parameter{boolean("visible", "显示管理窗口"), token},
				Admission: feature.AdmitResolved, Availability: AvailableWindow, State: feature.StateCatalog, Result: feature.ResultCatalog,
			}, prepareOpen),
			feature.NewCommand(feature.Definition{
				ID: "catalog.filter", Outcomes: filterChanges, Title: "筛选仓库目录", Action: "catalog",
				Parameters: []feature.Parameter{text("query", "搜索仓库"), choice("mode", "条目范围", "normal", "archived", "all", "favorites"), choice("sort", "排序", "recent", "name", "custom"), token},
				Admission:  feature.AdmitResolved, Availability: AvailableWindow, State: feature.StateCatalog, Result: feature.ResultCatalog,
			}, prepareFilter),
			feature.NewCommand(feature.Definition{
				ID: "catalog.select", Outcomes: feature.Publishes("catalog.panel.changed"), Title: "选择仓库条目", Action: "catalog",
				Parameters: []feature.Parameter{required(text("repository", "仓库条目 ID 或 new")), choice("mode", "管理区域", Repositories), token},
				Admission:  feature.AdmitResolved, Availability: AvailableWindow, State: feature.StateCatalog, Result: feature.ResultCatalog,
			}, prepareSelect),
			feature.NewCommand(feature.Definition{
				ID: "catalog.section", Outcomes: feature.Publishes("catalog.panel.changed"), Title: "管理内容", Action: "catalog", Parameters: []feature.Parameter{required(text("mode", "管理区域")), token},
				Admission: feature.AdmitResolved, Availability: AvailableWindow, State: feature.StateCatalog, Result: feature.ResultCatalog,
			}, prepareSection),
			feature.NewCommand(feature.Definition{
				ID: "catalog.profile.select", Outcomes: feature.Publishes("catalog.panel.changed"), Title: "选择共享配置", Action: "catalog",
				Parameters: []feature.Parameter{required(text("kind", "配置类型")), required(text("target", "配置 ID 或 new")), token},
				Admission:  feature.AdmitResolved, Availability: AvailableWindow, State: feature.StateCatalog, Result: feature.ResultCatalog,
			}, prepareSelectProfile),
			feature.NewCommand(feature.Definition{
				ID: "catalog.draft", Outcomes: feature.Publishes("catalog.draft.applied"), Title: "编辑仓库草稿", Action: "catalog",
				Parameters: []feature.Parameter{
					text("repository", "仓库条目 ID 或 new"), choice("kind", "来源类型", localGit, sshGit), text("path", "仓库路径"), text("host", "SSH 主机"), text("user", "SSH 用户"), text("port", "SSH 端口"),
					text("name", "显示名称"), text("group", "分组"), boolean("favorite", "收藏"), text("git", "Git 程序"), text("python", "远端 Python"), text("connection", "连接配置 ID"), text("execution", "执行配置 ID"),
					choice("adapter", "SSH 策略", "local", "ssh-native", "ssh-helper"), draftToken,
				},
				Admission: feature.AdmitResolved, Availability: AvailableChange, State: feature.StateCatalog, Result: feature.ResultCatalog,
			}, prepareDraft),
			feature.NewCommand(feature.Definition{
				ID: "catalog.profile.draft", Outcomes: feature.Publishes("profile.draft.applied"), Title: "编辑共享配置草稿", Action: "catalog",
				Parameters: []feature.Parameter{
					required(text("kind", "配置类型")), text("target", "配置 ID"), text("name", "显示名称"), text("host", "SSH 主机"), text("user", "SSH 用户"), text("port", "SSH 端口"), text("mode", "执行后端"),
					text("git", "Git 程序"), text("python", "远端 Python"), text("adapter", "SSH 策略"), text("connection", "验证连接"), draftToken,
				},
				Admission: feature.AdmitResolved, Availability: AvailableChange, State: feature.StateCatalog, Result: feature.ResultCatalog,
			}, prepareProfileDraft),
			feature.NewCommand(feature.Definition{
				ID: "catalog.close", Outcomes: closeEntry, Exports: feature.PageExports(),
				Title:        "关闭仓库条目",
				Action:       "catalog",
				Parameters:   []feature.Parameter{{Name: "repository", Title: "仓库条目 ID", Type: "string", Required: true}, {Name: "projectionToken", Title: "管理面板版本", Type: "string"}},
				CheckTypes:   true,
				Admission:    feature.AdmitResolved,
				Availability: availableCatalogClosure,
				State:        feature.StateCatalog,
				Result:       feature.ResultCatalog,
			}, closeRepository),
			feature.NewCommand(feature.Definition{
				ID: "catalog.remove", Outcomes: removeEntry, Exports: feature.PageExports(),
				Title:        "归档仓库条目",
				Action:       "catalog",
				Parameters:   []feature.Parameter{{Name: "repository", Title: "仓库条目 ID", Type: "string", Required: true}, {Name: "projectionToken", Title: "管理面板版本", Type: "string"}},
				CheckTypes:   true,
				Admission:    feature.AdmitResolved,
				Availability: availableCatalogClosure,
				State:        feature.StateCatalog,
				Result:       feature.ResultCatalog,
			}, removeRepository),
			feature.NewCommand(feature.Definition{
				ID: "catalog.restore", Outcomes: restoreEntry, Exports: feature.RepositoryExports(),
				Title:        "恢复仓库条目",
				Action:       "catalog",
				Parameters:   []feature.Parameter{{Name: "repository", Title: "仓库条目 ID", Type: "string", Required: true}, {Name: "projectionToken", Title: "管理面板版本", Type: "string"}},
				CheckTypes:   true,
				Admission:    feature.AdmitResolved,
				Availability: availableCatalogClosure,
				State:        feature.StateCatalog,
				Result:       feature.ResultCatalog,
			}, restoreRepository),
		},
	}
}
