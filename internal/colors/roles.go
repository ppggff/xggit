package colors

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"xggit/internal/themeedit"
)

// Hex writes a color the way a theme stores it.
func Hex(c ui.Color) string {
	if c.A == 255 {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
}

// Parse reads a color that a theme stores.
func Parse(s string) (ui.Color, error) {
	if err := themeedit.ValidateColor(s); err != nil {
		return ui.Color{}, err
	}
	return ui.Hex(s), nil
}

var fileStatuses = []struct{ id, status string }{
	{"file", ""}, {"added", "A"}, {"modified", "M"}, {"deleted", "D"}, {"renamed", "R100"}, {"copied", "C100"}, {"conflict", "U"}, {"untracked", "?"}, {"submodule", "submodule"},
}
var iconNames = []string{"default", "file", "folder", "code", "image", "branch", "remote", "tag", "commit", "worktree", "working", "stash", "recent", "star", "search", "settings"}
var widgetRoles = []string{"select.border", "action.border", "input.border", "icon", "primary.background", "primary.hover", "primary.pressed", "primary.text"}

// Groups are how the roles are divided, by the name that commands use.
var Groups = []Named{
	{"interface", "界面"}, {"regions", "区域"}, {"code", "代码与 Diff"}, {"syntax", "语法"}, {"graph", "分支图"}, {"refs", "引用"}, {"status", "文件状态"}, {"search", "搜索命中"}, {"icons", "图标"}, {"widgets", "控件点缀"},
}

func fileRole(status string) string {
	if status == "submodule" {
		return "submodule"
	}
	if status == "?" {
		return "untracked"
	}
	for _, r := range fileStatuses {
		if r.status != "" && status != "" && status[0] == r.status[0] {
			return r.id
		}
	}
	if status != "" {
		return "modified"
	}
	return "file"
}

var syntaxRoles = []struct {
	name string
	kind editor.TokenKind
}{
	{"Keyword", editor.TokenKeyword}, {"Operator", editor.TokenOperator}, {"Type", editor.TokenType}, {"Function", editor.TokenFunction}, {"String", editor.TokenString}, {"Number", editor.TokenNumber}, {"Comment", editor.TokenComment}, {"Constant", editor.TokenConstant}, {"Property", editor.TokenProperty}, {"Meta", editor.TokenMeta},
}

// Code is how a theme colors code when it says nothing else.
func Code(t *ui.Theme) *editor.Theme {
	ct := editor.DefaultTheme(t)
	ct.Cursor = t.Text
	if !t.Dark {
		ct.Background = t.Background
		ct.Text = t.Text
		ct.LineNumber = ui.Hex("#666666")
		ct.Added = ui.Hex("#008000")
		ct.Deleted = ui.Hex("#cc0000")
		ct.Modified = ui.Hex("#996000")
	}
	return ct
}

// Defaults gives the color of every role in a built-in theme, and the roles in
// the order in which they are edited.
func Defaults(base string) (map[string]string, []themeedit.Role) {
	colors := map[string]string{}
	var roles []themeedit.Role
	add := func(id, label, group string, c ui.Color) {
		colors[id] = Hex(c)
		roles = append(roles, themeedit.Role{ID: id, Label: RoleLabel(id, func(word string) string { return word }), Group: group})
	}
	fields := func(prefix, group string, obj any) {
		v := reflect.ValueOf(obj).Elem()
		typ := v.Type()
		for i := 0; i < v.NumField(); i++ {
			if v.Field(i).Type() == reflect.TypeOf(ui.Color{}) {
				name := typ.Field(i).Name
				add(prefix+name, name, group, v.Field(i).Interface().(ui.Color))
			}
		}
	}
	t := Theme(base)
	fields("ui.", "界面", t)
	ct := Code(t)
	fields("editor.", "代码与 Diff", ct)
	for _, tok := range syntaxRoles {
		add("syntax."+tok.name, tok.name, "语法", ct.Tokens[tok.kind].Color)
	}
	for _, region := range []string{"toolbar", "sidebar", "detail"} {
		add("region."+region, region, "区域", builtinRegion(t, region))
	}
	for i, c := range builtinGraph(t.Dark) {
		add(fmt.Sprint("graph.", i+1), fmt.Sprint(i+1), "分支图", c)
	}
	for _, kind := range []string{"branch", "remote", "tag", "tracking", "worktree"} {
		bg, fg := builtinBadge(kind, t.Dark)
		add("ref."+kind+".background", kind+" background", "引用", bg)
		add("ref."+kind+".text", kind+" text", "引用", fg)
	}
	extendedDefaults(t, add)
	return colors, roles
}

func applyFields(obj any, prefix string, colors map[string]string) {
	v := reflect.ValueOf(obj).Elem()
	typ := v.Type()
	for i := 0; i < v.NumField(); i++ {
		if v.Field(i).Type() == reflect.TypeOf(ui.Color{}) {
			if c, err := Parse(colors[prefix+typ.Field(i).Name]); err == nil {
				v.Field(i).Set(reflect.ValueOf(c))
			}
		}
	}
}

func iconRole(name string) string {
	for _, n := range iconNames {
		if n == name {
			return n
		}
	}
	return "default"
}

func builtinWidget(base *ui.Theme, role string) ui.Color {
	if accented(base) {
		switch role {
		case "select.border":
			return accent(base, "select")
		case "action.border", "icon":
			return accent(base, "action")
		case "input.border":
			return accent(base, "input")
		case "primary.background":
			return ui.Hex("#0865da")
		case "primary.hover", "primary.pressed":
			return ui.Hex("#0756ba")
		case "primary.text":
			return ui.Hex("#ffffff")
		}
	}
	switch role {
	case "icon":
		return base.TextMuted
	case "primary.background":
		return base.Accent
	case "primary.hover":
		return base.AccentHover
	case "primary.pressed":
		return base.AccentPressed
	case "primary.text":
		return base.AccentText
	}
	return base.Border
}

func extendedDefaults(t *ui.Theme, add func(string, string, string, ui.Color)) {
	for _, r := range fileStatuses {
		add("status."+r.id, r.id, "文件状态", statusColor(r.status, t.Dark, false))
		add("status."+r.id+".selected", r.id+" selected", "文件状态", statusColor(r.status, t.Dark, true))
	}
	bg, fg := builtinMatch(t.Dark)
	add("search.match.background", "match background", "搜索命中", bg)
	add("search.match.text", "match text", "搜索命中", fg)
	add("search.navigation.text", "navigation text", "搜索命中", t.Text)
	add("search.navigation.text.selected", "navigation selected text", "搜索命中", t.AccentText)
	for _, name := range iconNames {
		add("icon."+name, name, "图标", builtinIcon(t, name))
	}
	add("icon.selected", "selected", "图标", t.AccentText)
	for _, r := range widgetRoles {
		add("widget."+r, r, "控件点缀", builtinWidget(t, r))
	}
}

// Complete gives a theme the roles that it says nothing about, because they did
// not exist when it was saved. They look the way that they were drawn so far.
func Complete(t themeedit.Definition) themeedit.Definition {
	t = themeedit.Clone(t)
	if t.Version != 1 || !Known(t.Base) {
		return t
	}
	defaults, _ := Defaults(t.Base)
	base := Theme(t.Base)
	effective := *base
	applyFields(&effective, "ui.", t.Colors)
	if !prism(base) {
		for _, name := range iconNames {
			defaults["icon."+name] = Hex(effective.TextMuted)
		}
	}
	defaults["icon.selected"] = Hex(effective.AccentText)
	defaults["search.navigation.text"] = Hex(effective.Text)
	defaults["search.navigation.text.selected"] = Hex(effective.AccentText)
	for k, v := range defaults {
		if _, ok := t.Colors[k]; !ok {
			t.Colors[k] = v
		}
	}
	return t
}

// RoleLabel is the name of a role, in the language of text.
func RoleLabel(id string, text func(string) string) string {
	parts := strings.Split(id, ".")
	for i, part := range parts {
		if word, ok := roleWords[part]; ok {
			parts[i] = text(word)
		}
	}
	return strings.Join(parts, " · ")
}

var roleWords = map[string]string{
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
