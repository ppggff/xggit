package presentation

import (
	"strconv"
	"xggit/internal/preferences"
)

func EditorField(field string, v map[string]string) bool {
	return field != "tabWidth" || v["scope"] == "defaults"
}
func PanelNeedsPage(panel, _, _ string) bool { return panel != "" && panel != "sidebar" }

func EditorDefaults(v map[string]string, layout int, wrap bool, context string) {
	v["scope"], v["columns"] = "defaults", "2"
	if layout == 1 {
		v["columns"] = "1"
	}
	v["wrapEditor"], v["wrap"], v["context"] = "diff", strconv.FormatBool(wrap), preferences.DiffContext(context)
}
