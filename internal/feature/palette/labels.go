package palette

import (
	"strings"
	"xggit/internal/commandview"
	"xggit/internal/feature"
	"xggit/internal/searchterm"
)

func EnumLabel(value, locale string, translate func(string, string) string) string {

	if kind := searchterm.Kind(value); kind != "" {
		return translate(locale, kind)
	}
	switch value {
	case "sidebar":
		return translate(locale, "侧栏")
	case "details":
		return translate(locale, "详情")
	case "files":
		return translate(locale, "文件栏")
	case "replace":
		return translate(locale, "替换选集")
	case "toggle":
		return translate(locale, "切换选中")
	case "range":
		return translate(locale, "区间选择")
	case "ranges":
		return translate(locale, "区间组合")
	case "add":
		return translate(locale, "加入选集")
	case "remove":
		return translate(locale, "移出选集")
	}
	if value == "" {
		return translate(locale, "保持当前值")
	}
	return translate(locale, value)
}

func ParameterInformation(parameters []feature.Parameter, depth int) []commandview.Line {
	lines := []commandview.Line{}
	for _, parameter := range parameters {
		name := parameter.Name + " · " + parameter.Type
		if parameter.Required {
			name += " *"
		}
		indent := depth * (depth + 1) / 2
		lines = append(lines, commandview.Line{Text: parameter.Title, Bold: parameter.Required, Depth: indent, Parameter: name, Options: strings.Join(parameter.Enum, " · ")})
		lines = append(lines, ParameterInformation(parameter.Fields, depth+1)...)
	}
	return lines
}
