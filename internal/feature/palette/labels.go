package palette

import (
	"strings"
	"xggit/internal/commandview"
	"xggit/internal/feature"
	"xggit/internal/searchterm"
)

func EnumLabel(value, locale string, translate func(string, string) string) string {
	labels := map[string]string{"sidebar": "侧栏", "details": "详情", "files": "文件栏", "replace": "替换选集", "toggle": "切换选中", "range": "区间选择", "ranges": "区间组合", "add": "加入选集", "remove": "移出选集"}
	if kind := searchterm.Kind(value); kind != "" {
		return translate(locale, kind)
	}
	if label := labels[value]; label != "" {
		return translate(locale, label)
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
