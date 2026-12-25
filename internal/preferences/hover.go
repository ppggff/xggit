package preferences

import "slices"

// ListHover is a list whose rows can react to the pointer.
type ListHover struct {
	List, Field, Label string // Field names it in the form
}

var ListHovers = []ListHover{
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

// HoverList is the list that a field of the form is about, or "".
func HoverList(field string) string {
	for _, option := range ListHovers {
		if option.Field == field {
			return option.List
		}
	}
	return ""
}

// WithListHover gives the lists that do not react after changing one.
func WithListHover(disabled []string, list string, enabled bool) []string {
	out := slices.DeleteFunc(slices.Clone(disabled), func(entry string) bool { return entry == list })
	if !enabled {
		out = append(out, list)
	}
	slices.Sort(out)
	return out
}
