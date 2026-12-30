package settings

import (
	"slices"
	"strconv"

	"xggit/internal/avatar"
	"xggit/internal/historyview"
	"xggit/internal/preferences"
	"xggit/internal/settingsview"
	"xggit/internal/typeface"
	"xggit/internal/updatecheck"
)

// Definitions are in published command order. The window arranges its own
// sections. A definition may change a private draft only, never installed
// settings. Number fields and the limit also keep the user's unfinished text.
type definition struct {
	name, category string
	write          writer
	number         *numberSpec
	toggle         *toggleSpec
}

type input struct {
	Field
	given  map[string]bool
	themes []string
}

type writer func(*preferences.Form, input) bool

type fieldSet struct {
	byName            map[string]definition
	visible, editable []string
	numbers           []string
	wraps             []string
}

var catalog = buildFields(definitions())

// Fields is the published field order. The old combined wrap setting is
// accepted as an alias but is not a second visible row.
func Fields() []string { return slices.Clone(catalog.visible) }

func buildFields(defs []definition) fieldSet {
	set := fieldSet{byName: make(map[string]definition, len(defs)+1)}
	for _, d := range defs {
		if d.name == "" || d.name == "wrap" || set.byName[d.name].name != "" ||
			settingsview.NormalizeCategory(d.category) != d.category || d.number == nil && d.write == nil && d.name != "autoHistoryLimit" {
			panic("invalid settings field: " + d.name)
		}
		set.byName[d.name] = d
		set.visible = append(set.visible, d.name)
		if d.number != nil {
			set.numbers = append(set.numbers, d.name)
		}
		if d.toggle != nil && d.toggle.wrap {
			set.wraps = append(set.wraps, d.name)
		}
	}
	set.byName["wrap"] = setting("wrap", "reading", writeLegacyWrap)
	set.editable = append(slices.Clone(set.visible), "wrap")
	return set
}

func setting(name, category string, write writer) definition {
	return definition{name: name, category: category, write: write}
}

func definitions() []definition {
	defs := []definition{
		optional("automationEnabled", "connection", "本机 CLI 连接", "启用 xggitctl",
			func(f *preferences.Form) **bool { return &f.AutomationEnabled }, func(v *preferences.Values) bool { return v.AutomationEnabled }),
	}
	// The connection itself has separate permission and apply rules. Only
	// independent, default-off switches use the shared opt-in binding.
	for i, option := range preferences.ConnectionSwitches(&preferences.OptIns[*bool]{}) {
		defs = append(defs, setting(option.Field, "connection", func(f *preferences.Form, in input) bool {
			on, ok := in.boolean()
			if ok {
				*preferences.ConnectionSwitches(&f.AppOptIns)[i].Value = &on
			}
			return ok
		}))
	}
	defs = append(defs,
		optional("autoUpdateChecks", "general", "检查方式", "自动检查更新",
			func(f *preferences.Form) **bool { return &f.AutoUpdateChecks }, func(v *preferences.Values) bool { return !v.AutoUpdateChecksDisabled }),
		setting("autoUpdateCheckIntervalHours", "general", count(updatecheck.Intervals(), func(f *preferences.Form, n int) { f.AutoUpdateCheckIntervalHours = n })),
		setting("font", "reading", freeText(func(f *preferences.Form) *string { return &f.Font })),
		numeric("fontSize", "reading", "字号", "font-size", 9, 30,
			func(f preferences.Form) float64 { return float64(f.FontSize) }, func(f *preferences.Form, n int) { f.FontSize = float32(n) }),
		numeric("tabWidth", "reading", "Tab 宽度", "", 1, 16,
			func(f preferences.Form) float64 { return float64(f.TabSize) }, func(f *preferences.Form, n int) { f.TabSize = n }),
		numeric("hashLength", "reading", "短 hash 长度", "", 7, 64,
			func(f preferences.Form) float64 { return float64(f.HashLength) }, func(f *preferences.Form, n int) { f.HashLength = n }),
		numeric("graphLaneSpacing", "reading", "分支图横向间距", "graph-lane-spacing", historyview.MinGraphLaneSpacing, historyview.MaxGraphLaneSpacing,
			func(f preferences.Form) float64 {
				return float64(historyview.NormalizeGraphLaneSpacing(f.GraphLaneSpacing))
			}, func(f *preferences.Form, n int) { f.GraphLaneSpacing = n }),
		setting("historyBatch", "repository", count(batches, func(f *preferences.Form, n int) { f.HistoryBatch = n })),
		definition{name: "autoHistoryLimit", category: "repository"},
		setting("diffContext", "reading", choice(preferences.DiffContexts, func(f *preferences.Form) *string { return &f.DiffContext })),
		setting("diffMarkerPosition", "reading", choice(markers.values(), func(f *preferences.Form) *string { return &f.DiffMarkerPosition })),
		setting("columns", "reading", writeColumns),
		wrap("diffWrap", "新页 Diff 自动换行", func(f *preferences.Form) bool { return f.Wrap }, writeDiffWrap),
		wrap("sourceWrap", "新页源码自动换行", func(f *preferences.Form) bool { return preferences.SourceWraps(f.Wrap, f.SourceWrap) }, writeSourceWrap),
		wrapSwitch("blameWrap", "Blame 自动换行", func(f *preferences.Form) *bool { return &f.BlameWrap }),
		wrapSwitch("searchContextWrap", "搜索上下文自动换行", func(f *preferences.Form) *bool { return &f.SearchContextWrap }),
		wrapSwitch("markdownCodeWrap", "Markdown 代码块自动换行", func(f *preferences.Form) *bool { return &f.MarkdownCodeWrap }),
		wrapSwitch("commandOutputWrap", "命令结果自动换行", func(f *preferences.Form) *bool { return &f.CommandOutputWrap }),
		checkbox("showWhitespace", "reading", "不可见字符", "新页显示", func(f *preferences.Form) *bool { return &f.ShowWhitespace }),
		setting("theme", "general", writeTheme),
		setting("language", "general", choice(languages.values(), func(f *preferences.Form) *string { return &f.Language })),
		setting("hoverModifier", "reading", choice(modifiers.values(), func(f *preferences.Form) *string { return &f.HoverModifier })),
		setting("avatarSource", "reading", choice(avatar.Sources(), func(f *preferences.Form) *string { return &f.AvatarSource })),
		setting("avatarDirectory", "reading", freeText(func(f *preferences.Form) *string { return &f.AvatarDirectory })),
		setting("avatarShape", "reading", choice(shapes.values(), func(f *preferences.Form) *string { return &f.AvatarShape })),
		optional("activityMotion", "general", "活动光点动画", "启用动画",
			func(f *preferences.Form) **bool { return &f.ActivityMotion }, func(v *preferences.Values) bool { return !v.ActivityMotionDisabled }),
		setting("toolbarSlots", "general", count(slotCounts, func(f *preferences.Form, n int) { f.ToolbarSlots = &n })),
		setting("gitExecutable", "repository", freeText(func(f *preferences.Form) *string { return &f.GitExecutable })),
		checkbox("recordOperations", "diagnostics", "", "记录操作历史", func(f *preferences.Form) *bool { return &f.RecordOperations }),
		setting("logLevel", "diagnostics", choice(logLevels, func(f *preferences.Form) *string { return &f.Diagnostics.Level })),
		checkbox("logSave", "diagnostics", "", "保存日志到磁盘", func(f *preferences.Form) *bool { return &f.Diagnostics.Save }),
		checkbox("logCaptureGit", "diagnostics", "", "记录 Git 命令和输出", func(f *preferences.Form) *bool { return &f.Diagnostics.CaptureGit }),
		setting("logFileMiB", "diagnostics", count(logSizes, func(f *preferences.Form, n int) { f.Diagnostics.FileMiB = n })),
		numeric("logFiles", "diagnostics", "保留文件数", "", 1, 8,
			func(f preferences.Form) float64 { return float64(f.Diagnostics.Files) }, func(f *preferences.Form, n int) { f.Diagnostics.Files = n }),
		setting("logDays", "diagnostics", count(logDays, func(f *preferences.Form, n int) { f.Diagnostics.Days = n })),
		setting("logOutputKiB", "diagnostics", count(logOutputs, func(f *preferences.Form, n int) { f.Diagnostics.OutputKiB = n })),
	)
	for _, row := range preferences.ListHovers {
		defs = append(defs, setting(row.Field, "list-hover", func(f *preferences.Form, in input) bool {
			on, ok := in.boolean()
			if ok {
				f.ListHoverDisabled = preferences.WithListHover(f.ListHoverDisabled, row.List, on)
			}
			return ok
		}))
	}
	for _, name := range typeface.Fields() {
		defs = append(defs, setting(name, "typefaces", writeTypeface))
	}
	return defs
}

func freeText(target func(*preferences.Form) *string) writer {
	return func(f *preferences.Form, in input) bool { *target(f) = in.Value; return true }
}

func choice(options []string, target func(*preferences.Form) *string) writer {
	return func(f *preferences.Form, in input) bool {
		if !slices.Contains(options, in.Value) {
			return false
		}
		*target(f) = in.Value
		return true
	}
}

func count(options []int, set func(*preferences.Form, int)) writer {
	return func(f *preferences.Form, in input) bool {
		n, err := strconv.Atoi(in.Value)
		if err != nil || !slices.Contains(options, n) {
			return false
		}
		set(f, n)
		return true
	}
}

func writeTheme(f *preferences.Form, in input) bool {
	if !slices.Contains(in.themes, in.Value) {
		return false
	}
	f.Theme = in.Value
	return true
}

func writeTypeface(f *preferences.Form, in input) bool {
	if f.Typefaces == nil {
		f.Typefaces = typeface.Set{}
	}
	return typeface.Edit(f.Typefaces, in.Name, in.Value)
}

func writeColumns(f *preferences.Form, in input) bool {
	if columns.label(in.Value) == "" {
		return false
	}
	f.Layout = 0
	if in.Value == "1" {
		f.Layout = 1
	}
	return true
}
