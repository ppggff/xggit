package app

import "slices"

type listHoverOption struct {
	list, field, label string
}

var listHoverOptions = [...]listHoverOption{
	{"history", "historyRowHover", "提交历史"},
	{"files", "filesRowHover", "文件列表"},
	{"sidebar", "sidebarRowHover", "仓库侧栏"},
	{"search", "searchRowHover", "搜索结果"},
	{"blame", "blameRowHover", "Blame 列表"},
	{"todo", "todoRowHover", "Todo 列表"},
	{"navigator", "navigatorRowHover", "快速跳转"},
	{"version-files", "versionFilesRowHover", "版本文件"},
	{"repositories", "repositoriesRowHover", "仓库管理"},
	{"operations", "operationsRowHover", "操作历史"},
	{"diagnostics", "diagnosticsRowHover", "诊断日志"},
	{"search-records", "searchRecordsRowHover", "搜索记录与收藏"},
	{"recent", "recentRowHover", "最近浏览"},
	{"command-library", "commandLibraryRowHover", "命令库"},
	{"drafts", "draftsRowHover", "草稿列表"},
	{"settings-results", "settingsResultsRowHover", "设置搜索结果"},
}

func listHoverFields() []string {
	fields := make([]string, 0, len(listHoverOptions))
	for _, option := range listHoverOptions {
		fields = append(fields, option.field)
	}
	return fields
}

func listHoverList(field string) string {
	for _, option := range listHoverOptions {
		if option.field == field {
			return option.list
		}
	}
	return ""
}

func (p prefs) noListHover(list string) bool {
	return slices.Contains(p.ListHoverDisabled, list)
}

func setListHover(disabled []string, list string, enabled bool) []string {
	out := slices.Clone(disabled)
	out = slices.DeleteFunc(out, func(entry string) bool { return entry == list })
	if !enabled {
		out = append(out, list)
	}
	slices.Sort(out)
	return out
}
