package settings

import (
	"strconv"
	"xggit/internal/avatar"
	"xggit/internal/preferences"
	"xggit/internal/settingsview"
)

var (
	logLevels  = []string{"off", "error", "warn", "info", "debug"}
	logSizes   = []int{1, 2, 4, 8}                // MiB per file
	logDays    = []int{1, 3, 7, 14, 30, 90, 0}    // 0 keeps them
	logOutputs = []int{8, 32, 64, 128, 256, 1024} // KiB per stream
	batches    = []int{100, 200, 500, 1000, 0}    // 0 reads all commits
	languages  = choices{{"zh-Hans", "简体中文"}, {"en", "English"}}
	modifiers  = choices{{"always", "直接显示"}, {"shift", "按住 Shift"}, {"alt", "按住 Option / Alt"}}
	columns    = choices{{"2", "双栏"}, {"1", "单栏"}}
	markers    = choices{{preferences.MarkersFixed, "固定栏"}, {preferences.MarkersNative, "原生行首"}}
	shapes     = choices{{avatar.Rounded, "圆角方形"}, {avatar.Circle, "圆形"}}
)

type choices []struct{ value, label string }

func (items choices) values() []string {
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = item.value
	}
	return out
}

func (items choices) options(text func(string) string) []settingsview.Choice {
	out := make([]settingsview.Choice, len(items))
	for i, item := range items {
		label := item.label
		if text != nil {
			label = text(label)
		}
		out[i] = option(item.value, label)
	}
	return out
}

func (items choices) label(value string) string {
	for _, item := range items {
		if item.value == value {
			return item.label
		}
	}
	return ""
}

func categoryValues() []string {
	categories := settingsview.Categories()
	out := make([]string, len(categories))
	for i, c := range categories {
		out[i] = c.Value
	}
	return out
}

func slotValues() []string {
	out := make([]string, len(slotCounts))
	for i, n := range slotCounts {
		out[i] = strconv.Itoa(n)
	}
	return out
}
