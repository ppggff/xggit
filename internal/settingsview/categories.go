package settingsview

import "strings"

// Categories organize one shared draft; they never own preference values.
func Categories() []Choice {
	return []Choice{
		{Value: "general", Label: "通用与外观"},
		{Value: "reading", Label: "阅读与 Diff"},
		{Value: "typefaces", Label: "分区字体"},
		{Value: "list-hover", Label: "列表悬停", Tooltip: "鼠标经过时高亮当前行"},
		{Value: "repository", Label: "仓库与加载"},
		{Value: "connection", Label: "命令行与自动化"},
		{Value: "diagnostics", Label: "诊断"},
	}
}
func NormalizeCategory(value string) string {
	for _, category := range Categories() {
		if value == category.Value {
			return value
		}
	}
	return "general"
}
func FieldCategory(name string) string {
	if strings.HasPrefix(name, "typeface.") {
		return "typefaces"
	}
	switch name {
	case "historyRowHover", "filesRowHover", "sidebarRowHover", "searchRowHover", "blameRowHover", "todoRowHover", "navigatorRowHover", "versionFilesRowHover", "repositoriesRowHover", "operationsRowHover", "diagnosticsRowHover", "searchRecordsRowHover", "recentRowHover", "commandLibraryRowHover", "draftsRowHover", "settingsResultsRowHover":
		return "list-hover"
	case "font", "fontSize", "tabWidth", "hashLength", "graphLaneSpacing", "diffContext", "diffMarkerPosition", "columns", "wrap", "diffWrap", "sourceWrap", "blameWrap", "searchContextWrap", "markdownCodeWrap", "commandOutputWrap", "showWhitespace", "hoverModifier", "avatarSource", "avatarDirectory", "avatarShape":
		return "reading"
	case "historyBatch", "autoHistoryLimit", "gitExecutable":
		return "repository"
	case "automationEnabled", "cliUsageRecording", "cliFeedback":
		return "connection"
	case "recordOperations", "logLevel", "logSave", "logCaptureGit", "logFileMiB", "logFiles", "logDays", "logOutputKiB":
		return "diagnostics"
	default:
		return "general"
	}
}
