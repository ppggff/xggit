package versions

import "xggit/internal/feature"

const (
	openCommand      = "navigation.files.open"
	configureCommand = "navigation.files.configure"
	loadCommand      = "navigation.files.load"
	filterCommand    = "navigation.files.filter"
	selectCommand    = "navigation.files.select"
	cancelCommand    = "navigation.files.cancel"
	closeCommand     = "navigation.files.close"
	// ActivateCommand opens the file that is selected.
	ActivateCommand = "navigation.files.activate"
)

const (
	// Available is when the commands of the window can run.
	Available feature.AvailabilityID = "version-files"
	StateID   feature.StateID        = "version-files"
)

// Feature is everything the window adds to the application.
func Feature() feature.Feature[Host] {
	text := func(name, title string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string"}
	}
	path := feature.From(text("path", "版本内完整文件路径"), feature.FromPath)
	path.Required = true
	token := text("projectionToken", "版本文件选择版本")
	return feature.Feature[Host]{
		Name: "versions",
		States: []feature.StateContract{{
			ID: string(StateID), Owners: []string{"page", "current-run"},
			Fields:      []string{"versionFiles", "repositories.pages"},
			Default:     "原文件候选默认类型/空筛选，原版本目标与草稿分离",
			Save:        "原workspace候选面板目标、筛选/布局及阅读；cache/任务不保存",
			SaveFailure: "保原应用候选/旧快照及未提交输入，原执行失败",
			Restore:     "直接装面板/目标，必要独立只读重建，不激活文件或续旧任务",
		}},
		Rules: []feature.Rule[Host]{{ID: Available, First: true, Unavailable: func(h Host, q feature.Question) string { return h.Versions().Unavailable(h, q.Command) }}},
		Parts: []feature.Part{feature.NewPart("AppSavedVersionFiles", Restore)},
		Commands: []feature.Command[Host]{
			feature.NewCommand(feature.Definition{
				ID: "navigation.files.open", Title: "选择版本文件…", Action: "version-files",
				Parameters: []feature.Parameter{text("revision", "版本草稿"), text("repository", "仓库"), text("worktree", "工作区"), token},
				Needs:      feature.NeedsRepository, FrontOnly: true, Admission: feature.AdmitResolved, Availability: Available, State: StateID, Result: feature.ResultReading,
			}, open),
			feature.NewCommand(feature.Definition{
				ID: "navigation.files.configure", Title: "编辑版本文件选项", Action: "version-files",
				Parameters: []feature.Parameter{text("revision", "版本草稿"), {Name: "kind", Title: "文件跳转方式", Type: "string", Enum: kinds}, token},
				Needs:      feature.NeedsRepository, FrontOnly: true, Admission: feature.AdmitResolved, Availability: Available, State: StateID, Result: feature.ResultReading,
			}, configure),
			feature.NewCommand(feature.Definition{
				ID: "navigation.files.load", Exports: feature.PageExports(), Title: "加载版本文件候选", Action: "version-files", Parameters: []feature.Parameter{token},
				Needs: feature.NeedsRepository, ApplicationControl: true, Admission: feature.AdmitExplicitOwner, Availability: Available, State: StateID, Result: feature.ResultReading, Async: true,
			}, load),
			feature.NewCommand(feature.Definition{
				ID: "navigation.files.filter", Title: "筛选版本文件路径", Action: "version-files", Parameters: []feature.Parameter{text("query", "路径 fuzzy 查询"), token},
				Needs: feature.NeedsRepository, FrontOnly: true, Admission: feature.AdmitResolved, Availability: Available, State: StateID, Result: feature.ResultReading,
			}, filter),
			feature.NewCommand(feature.Definition{
				ID: "navigation.files.select", Title: "选择版本文件路径", Action: "version-files", Parameters: []feature.Parameter{path, token},
				Needs: feature.NeedsRepository, FrontOnly: true, Admission: feature.AdmitResolved, Availability: Available, State: StateID, Result: feature.ResultReading,
			}, selectFile),
			feature.NewCommand(feature.Definition{
				ID: "navigation.files.activate", Exports: feature.FileExports(), Title: "打开选中的版本文件", Action: "version-files",
				Parameters: []feature.Parameter{feature.From(text("path", "版本内完整文件路径"), feature.FromPath), {Name: "kind", Title: "文件跳转方式", Type: "string", Enum: kinds}, token},
				Needs:      feature.NeedsRepository, Async: true, Candidate: true, Admission: feature.AdmitExplicitOwner, Availability: Available, State: StateID, Result: feature.ResultReading,
			}, activate),
			feature.NewCommand(feature.Definition{
				ID: "navigation.files.cancel", Title: "取消版本文件查询", Action: "version-files", Parameters: []feature.Parameter{token},
				Admission: feature.AdmitResolved, Availability: Available, State: StateID, Result: feature.ResultReading,
			}, cancel),
			feature.NewCommand(feature.Definition{
				ID: "navigation.files.close", Title: "关闭版本文件选择", Action: "version-files", Parameters: []feature.Parameter{token},
				Admission: feature.AdmitResolved, Availability: Available, State: StateID, Result: feature.ResultReading,
			}, closeWindow),
		},
	}
}
