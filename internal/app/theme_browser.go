package app

import (
	"strings"
	"xggit/internal/themeedit"
)

var themeRoleWords = map[string]string{
	"ui":                "界面",
	"editor":            "代码",
	"syntax":            "语法",
	"region":            "区域",
	"graph":             "分支图",
	"ref":               "引用",
	"status":            "文件状态",
	"icon":              "图标",
	"widget":            "控件",
	"search":            "搜索",
	"Background":        "背景",
	"Surface":           "控件背景",
	"SurfaceHover":      "控件悬停",
	"SurfacePressed":    "控件按下",
	"Border":            "边框",
	"Text":              "正文",
	"TextMuted":         "次要文字",
	"Accent":            "强调背景",
	"AccentHover":       "强调悬停",
	"AccentPressed":     "强调按下",
	"AccentText":        "强调文字",
	"Danger":            "危险",
	"Warning":           "警告",
	"Success":           "成功",
	"Selection":         "选中文字背景",
	"InactiveAccent":    "非活动窗口强调色",
	"Caret":             "输入光标",
	"Focus":             "焦点环",
	"Inverse":           "提示背景",
	"InverseText":       "提示文字",
	"Scrollbar":         "滚动条",
	"LineNumber":        "行号",
	"ActiveLineNumber":  "活动行号",
	"ActiveLine":        "活动行",
	"InactiveSelection": "非活动选区",
	"Cursor":            "代码光标",
	"MatchingBracket":   "匹配括号",
	"Match":             "搜索匹配",
	"CurrentMatch":      "当前匹配",
	"Occurrence":        "相同词",
	"IndentGuide":       "缩进线",
	"ActiveIndentGuide": "活动缩进线",
	"WrapGuide":         "换行线",
	"Whitespace":        "不可见字符",
	"Error":             "错误",
	"Info":              "信息",
	"Hint":              "建议",
	"Added":             "新增",
	"Deleted":           "删除",
	"Modified":          "修改",
	"Keyword":           "关键字",
	"Operator":          "运算符",
	"Type":              "类型",
	"Function":          "函数",
	"String":            "字符串",
	"Number":            "数字",
	"Comment":           "注释",
	"Constant":          "常量",
	"Property":          "属性",
	"Meta":              "元信息",
	"toolbar":           "工具栏",
	"sidebar":           "侧栏",
	"detail":            "详情",
	"branch":            "本地分支",
	"remote":            "远程分支",
	"tag":               "标签",
	"tracking":          "跟踪分支",
	"worktree":          "工作区",
	"background":        "背景",
	"text":              "文字",
	"file":              "文件",
	"added":             "新增",
	"modified":          "修改",
	"deleted":           "删除",
	"renamed":           "重命名",
	"copied":            "复制",
	"conflict":          "冲突",
	"untracked":         "未跟踪",
	"submodule":         "子模块",
	"selected":          "选中态",
	"match":             "匹配",
	"navigation":        "快速跳转",
	"default":           "默认",
	"folder":            "目录",
	"code":              "代码",
	"image":             "图片",
	"commit":            "提交",
	"working":           "未提交",
	"stash":             "储藏",
	"recent":            "最近",
	"star":              "收藏",
	"trash":             "删除",
	"settings":          "设置",
	"select":            "下拉框",
	"action":            "操作按钮",
	"input":             "输入框",
	"border":            "边框",
	"primary":           "主要按钮",
	"hover":             "悬停",
	"pressed":           "按下",
}

func themeRoleLabel(id string) string {
	parts := strings.Split(id, ".")
	// The group already names the region; retain it for cross-group search results.
	for i, p := range parts {
		if word, ok := themeRoleWords[p]; ok {
			parts[i] = word
		}
	}
	return strings.Join(parts, " · ")
}
func (a *App) themeRoleModified(id string) bool {
	defaults, _ := themeDefaults(a.themeEditor.Draft.Base)
	return themeColorsDiffer(a.themeEditor.Draft.Colors[id], defaults[id])
}
func themeColorsDiffer(value, baseline string) bool { return themeedit.ColorsDiffer(value, baseline) }
func (a *App) visibleThemeRoles() []themeRole {
	return themeedit.Visible(a.themeEditor, themePaletteData(a.themeEditor.Draft.Base, ""))
}
func (a *App) localizedThemeRole(id string) string { return localizedThemeRole(a.prefs.Language, id) }
func localizedThemeRole(language, id string) string {
	parts := strings.Split(id, ".")
	for i, p := range parts {
		if word, ok := themeRoleWords[p]; ok {
			parts[i] = localize(language, word)
		}
	}
	return strings.Join(parts, " · ")
}
