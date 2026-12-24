package app

import "xggit/internal/feature"

func versionFileCommandDefinitions() []commandDefinition {
	def := func(id string, handler commandHandler, admission feature.Admission, undo commandUndo, contract commandContract, title string, repo, async bool, args ...feature.Parameter) commandDefinition {
		args = append(args, feature.Parameter{Name: "projectionToken", Title: "版本文件选择版本", Type: "string"})
		return commandDefinition{handler: handler, contract: contract, admission: admission, undo: undo, UICommandSpec: UICommandSpec{ID: "navigation.files." + id, Title: title, Parameters: args}, repository: repo, async: async, action: "version-files"}
	}
	str := func(name, title string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string"}
	}
	kind := feature.Parameter{Name: "kind", Title: "文件跳转方式", Type: "string", Enum: []string{"history", "blame"}}
	target := str("path", "版本内完整文件路径")
	target.Required = true
	return []commandDefinition{
		def("open", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableVersionFiles, stateVersionFiles, feature.ResultReading), "选择版本文件…", true, false, str("revision", "版本草稿"), str("repository", "仓库"), str("worktree", "工作区")),
		def("configure", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableVersionFiles, stateVersionFiles, feature.ResultReading), "编辑版本文件选项", true, false, str("revision", "版本草稿"), kind),
		def("load", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availableVersionFiles, stateVersionFiles, feature.ResultReading), "加载版本文件候选", true, true),
		def("filter", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableVersionFiles, stateVersionFiles, feature.ResultReading), "筛选版本文件路径", true, false, str("query", "路径 fuzzy 查询")),
		def("select", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableVersionFiles, stateVersionFiles, feature.ResultReading), "选择版本文件路径", true, false, target),
		def("activate", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availableVersionFiles, stateVersionFiles, feature.ResultReading), "打开选中的版本文件", true, true, str("path", "版本内完整文件路径"), kind),
		def("cancel", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableVersionFiles, stateVersionFiles, feature.ResultReading), "取消版本文件查询", false, false),
		def("close", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableVersionFiles, stateVersionFiles, feature.ResultReading), "关闭版本文件选择", false, false),
	}
}
func (a *App) versionFileCommandDisabled(id string) string {
	if a.closing {
		return "应用正在关闭"
	}
	v := &a.versionFiles
	if id == "navigation.files.close" {
		return ""
	}
	if id == "navigation.files.cancel" {
		if v.owner == nil || !v.owner.versionFilesJob.Busy {
			return "当前没有版本文件查询"
		}
		return ""
	}
	if id == "navigation.files.open" {
		if a.current() == nil || a.current().current() == nil {
			return "请先打开仓库"
		}
		if a.current().unavailable != nil {
			return "仓库暂不可用，请重试"
		}
		return ""
	}
	if !v.Open {
		return "请先打开版本文件选择"
	}
	if !a.versionFileContext(v.owner) {
		return "仓库来源或工作区已变化，请重新打开版本文件选择"
	}
	if id == "navigation.files.activate" || id == "navigation.files.select" {
		if !v.Loaded {
			return "请先加载版本文件候选"
		}
	}
	return ""
}

type UIVersionFileCandidate struct {
	ID   string `json:"id"`
	Path string `json:"path"`
}
type UIVersionFiles struct {
	Token         string                   `json:"token"`
	Open          bool                     `json:"open"`
	Repository    string                   `json:"repository"`
	Worktree      string                   `json:"worktree"`
	Source        string                   `json:"sourceId"`
	RevisionDraft string                   `json:"revisionDraft"`
	Revision      string                   `json:"resolvedRevision"`
	Query         string                   `json:"query"`
	Kind          string                   `json:"kind"`
	Selected      string                   `json:"selectedPath"`
	Loaded        bool                     `json:"loaded"`
	Loading       bool                     `json:"loading"`
	Error         string                   `json:"error,omitempty"`
	Snapshot      string                   `json:"snapshotId"`
	Count         int                      `json:"pathCount"`
	Matched       int                      `json:"matchedCount"`
	Limit         int                      `json:"pathLimit"`
	MaxBytes      int                      `json:"pathBytesLimit"`
	Candidates    []UIVersionFileCandidate `json:"candidates"`
}

func (a *App) versionFilesUIState() UIVersionFiles {
	v := &a.versionFiles
	out := UIVersionFiles{Token: a.versionFilesToken(), Open: v.Open, Repository: v.Common, Worktree: v.Worktree, Source: v.Source, RevisionDraft: v.RevisionDraft, Revision: v.Revision, Query: v.Query, Kind: v.Kind, Selected: v.Selected, Loaded: v.Loaded, Snapshot: v.Snapshot, Count: v.CandidateCount(), Matched: v.Total, Limit: versionFileLimit, MaxBytes: versionFilePathBytes, Candidates: []UIVersionFileCandidate{}}
	if v.owner != nil {
		out.Loading = v.owner.versionFilesJob.Busy
		out.Error = v.owner.versionFilesJob.Err
	}
	for _, m := range v.Matches {
		out.Candidates = append(out.Candidates, UIVersionFileCandidate{ID: m.Item.ID, Path: m.Item.Path})
	}
	return out
}
