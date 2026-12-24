package app

import "xggit/internal/feature"

func historySelectionFormField(mode, key string) bool {
	switch key {
	case "mode", "repository", "page", "cursor":
		return true
	case "projectionToken":
		return mode != "clear" && mode != "replace"
	case "selectionToken":
		return mode == "toggle" || mode == "range" || mode == "ranges"
	case "commits":
		return mode == "replace"
	case "target":
		return mode == "toggle"
	case "first", "last", "operation":
		return mode == "range"
	case "ranges":
		return mode == "ranges"
	}
	return false
}

func historySelectionDefinition() commandDefinition {
	text := func(name, title string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string"}
	}
	mode := text("mode", "选择方式")
	mode.Required = true
	mode.Enum = []string{"replace", "all", "clear", "toggle", "range", "ranges"}
	op := text("operation", "区间操作")
	op.Enum = []string{"replace", "add", "remove"}
	ranges := feature.Parameter{Name: "ranges", Title: "区间操作数组", Type: "object[]", Fields: []feature.Parameter{text("first", "起点提交"), text("last", "终点提交"), op}}
	return commandDefinition{contract: contract(availableBase, stateHistory, feature.ResultSelection), handler: handleHistorySelection, admission: feature.AdmitForeground, undo: undoNone, UICommandSpec: UICommandSpec{ID: "history.select", Title: "选择历史提交", Parameters: []feature.Parameter{
		mode, text("repository", "仓库 ID"), text("page", "页面 ID"), text("projectionToken", "历史行版本"), text("selectionToken", "选集版本"),
		{Name: "commits", Title: "提交数组", Type: "string[]"}, text("target", "提交 ID"), text("first", "起点提交"), text("last", "终点提交"), op, ranges, text("cursor", "焦点提交"),
	}}, action: "select-commit"}
}
