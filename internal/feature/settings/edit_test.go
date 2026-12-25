package settings

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"xggit/internal/feature"
	"xggit/internal/featuretest"
	"xggit/internal/preferences"
	"xggit/internal/settingsview"
)

func TestEditingFields(t *testing.T) {
	yes, no := true, false
	two := 2
	for _, c := range []struct {
		name, value string
		want        func(*preferences.Form)
		wrong       []string
	}{
		{"automationEnabled", "true", func(f *preferences.Form) { f.AutomationEnabled = &yes }, []string{"", "yes"}},
		{"cliUsageRecording", "true", func(f *preferences.Form) { f.CLIUsageRecording = &yes }, []string{"1"}},
		{"cliFeedback", "true", func(f *preferences.Form) { f.CLIFeedback = &yes }, []string{"1"}},
		{"activityMotion", "false", func(f *preferences.Form) { f.ActivityMotion = &no }, []string{"1"}},
		{"autoUpdateChecks", "false", func(f *preferences.Form) { f.AutoUpdateChecks = &no }, []string{"1"}},
		{"autoUpdateCheckIntervalHours", "48", func(f *preferences.Form) { f.AutoUpdateCheckIntervalHours = 48 }, []string{"47", "x"}},
		{"font", " Menlo ", func(f *preferences.Form) { f.Font = " Menlo " }, nil},
		{"historyBatch", "0", func(f *preferences.Form) { f.HistoryBatch = 0 }, []string{"300", "x"}},
		{"diffContext", "full", func(f *preferences.Form) { f.DiffContext = "full" }, []string{"4"}},
		{"diffMarkerPosition", "native", func(f *preferences.Form) { f.DiffMarkerPosition = "native" }, []string{"left"}},
		{"columns", "1", func(f *preferences.Form) { f.Layout = 1 }, []string{"0", "3"}},
		{"sourceWrap", "true", func(f *preferences.Form) { f.SourceWrap = &yes }, []string{"1"}},
		{"blameWrap", "true", func(f *preferences.Form) { f.BlameWrap = true }, []string{"1"}},
		{"searchContextWrap", "true", func(f *preferences.Form) { f.SearchContextWrap = true }, []string{"1"}},
		{"markdownCodeWrap", "true", func(f *preferences.Form) { f.MarkdownCodeWrap = true }, []string{"1"}},
		{"commandOutputWrap", "true", func(f *preferences.Form) { f.CommandOutputWrap = true }, []string{"1"}},
		{"showWhitespace", "true", func(f *preferences.Form) { f.ShowWhitespace = true }, []string{"1"}},
		{"theme", "ocean", func(f *preferences.Form) { f.Theme = "ocean" }, []string{"missing"}},
		{"language", "en", func(f *preferences.Form) { f.Language = "en" }, []string{"fr"}},
		{"hoverModifier", "always", func(f *preferences.Form) { f.HoverModifier = "always" }, []string{"ctrl"}},
		{"avatarSource", "local", func(f *preferences.Form) { f.AvatarSource = "local" }, []string{"x"}},
		{"avatarDirectory", "~/faces", func(f *preferences.Form) { f.AvatarDirectory = "~/faces" }, nil},
		{"avatarShape", "circle", func(f *preferences.Form) { f.AvatarShape = "circle" }, []string{"star"}},
		{"toolbarSlots", "2", func(f *preferences.Form) { f.ToolbarSlots = &two }, []string{"6", "-1", "x"}},
		{"gitExecutable", "/bin/git", func(f *preferences.Form) { f.GitExecutable = "/bin/git" }, nil},
		{"recordOperations", "false", func(f *preferences.Form) { f.RecordOperations = false }, []string{"1"}},
		{"logLevel", "debug", func(f *preferences.Form) { f.Diagnostics.Level = "debug" }, []string{"trace"}},
		{"logSave", "false", func(f *preferences.Form) { f.Diagnostics.Save = false }, []string{"1"}},
		{"logCaptureGit", "true", func(f *preferences.Form) { f.Diagnostics.CaptureGit = true }, []string{"1"}},
		{"logFileMiB", "8", func(f *preferences.Form) { f.Diagnostics.FileMiB = 8 }, []string{"3"}},
		{"logDays", "0", func(f *preferences.Form) { f.Diagnostics.Days = 0 }, []string{"2"}},
		{"logOutputKiB", "32", func(f *preferences.Form) { f.Diagnostics.OutputKiB = 32 }, []string{"9", "256"}},
		{"filesRowHover", "false", func(f *preferences.Form) { f.ListHoverDisabled = []string{"files"} }, []string{"1"}},
		{"typeface.diff.size", "20", func(f *preferences.Form) { f.Typefaces["diff"] = fontOf("", 20) }, []string{"8", "x"}},
		{"typeface.sidebar.family", "Georgia", func(f *preferences.Form) { f.Typefaces["sidebar"] = fontOf("Georgia", 0) }, []string{"a\nb"}},
	} {
		h := opened()
		used := encoded(t, h.store.values)
		want := h.engine.State.Form()
		c.want(&want)
		e := h.set(t, c.name, c.value)
		featuretest.ExpectKinds(t, e, "settings.draft.applied")
		if got := h.engine.State.Form(); encoded(t, got) != encoded(t, want) {
			t.Errorf("%s\ngot  %s\nwant %s", c.name, encoded(t, got), encoded(t, want))
		}
		if featuretest.ExpectKinds(t, h.set(t, c.name, c.value)); encoded(t, h.store.values) != used || h.store.writes != 0 {
			t.Error(c.name, "reached the settings in use")
		}
		forgotten := 0
		if c.name == "gitExecutable" {
			forgotten = 1
		}
		if h.git.forgotten != forgotten {
			t.Error(c.name, "forgot Git", h.git.forgotten)
		}
		for _, value := range c.wrong {
			reason := "设置草稿选项无效：" + c.name
			if c.name == "logOutputKiB" && value == "256" {
				reason = "日志输出超过轮转文件限制"
			}
			h.refuses(t, "settings.edit", Edit{Fields: []Field{{Name: c.name, Value: value}}}, reason)
		}
	}
}

func TestEveryFieldCanBeEditedAndShown(t *testing.T) {
	h := opened()
	var shown []string
	for _, f := range h.window(WindowInput{}).Fields() {
		shown = append(shown, f.Name)
	}
	want := slices.Clone(Fields)
	slices.Sort(want)
	slices.Sort(shown)
	if !slices.Equal(shown, want) {
		t.Error("shown", shown, want)
	}
	for _, name := range Fields {
		if _, err := h.engine.State.typedInto([]Field{{Name: name, Value: "not a value"}}, h.Text, nil); err != nil && !strings.Contains(err.Error(), "设置草稿选项无效") {
			t.Error(name, err)
		}
	}
}

func TestNumbersKeepWhatIsTyped(t *testing.T) {
	for name, c := range map[string]struct {
		key, good, low, high string
		value                func(preferences.Form) float64
		want                 float64
	}{
		"fontSize":         {"font-size", " 18 ", "8", "31", func(f preferences.Form) float64 { return float64(f.FontSize) }, 18},
		"tabWidth":         {"<Tab 宽度>", "2", "0", "17", func(f preferences.Form) float64 { return float64(f.TabSize) }, 2},
		"hashLength":       {"<短 hash 长度>", "11.6", "6", "65", func(f preferences.Form) float64 { return float64(f.HashLength) }, 12},
		"graphLaneSpacing": {"graph-lane-spacing", "30", "1", "1000", func(f preferences.Form) float64 { return float64(f.GraphLaneSpacing) }, 30},
		"logFiles":         {"<保留文件数>", "5", "0", "9", func(f preferences.Form) float64 { return float64(f.Diagnostics.Files) }, 5},
	} {
		h := opened()
		h.set(t, name, c.good)
		if n := h.engine.State.Save().Numbers[c.key]; n == nil || n.Draft != c.good || !n.Valid || !n.Initialized || c.value(h.engine.State.Form()) != c.want {
			t.Error(name, n, c.value(h.engine.State.Form()))
		}
		for _, wrong := range []string{"", "x", "NaN", "Inf", c.low, c.high} {
			featuretest.ExpectKinds(t, h.set(t, name, wrong), "settings.draft.applied")
			if got := h.engine.State.Numbers(h.Text)[name]; got != (Number{wrong, false}) || c.value(h.engine.State.Form()) != c.want {
				t.Error(name, got)
			}
			if _, err := h.engine.Ready(h); err == nil || err.Error() != "请完成数字输入，并保持在允许范围内" {
				t.Error(name, wrong, err)
			}
		}
		h.set(t, name, c.good)
		if f, err := h.engine.Ready(h); err != nil || c.value(f) != c.want {
			t.Error(name, err)
		}
	}
}

func TestTheHistoryLimitKeepsWhatIsTyped(t *testing.T) {
	h := opened()
	if got := h.engine.State.LimitText(); got != "100000" {
		t.Fatal(got)
	}
	for typed, want := range map[string]int{"<无限>": -1, "unlimited": -1, "-1": -1, "<关闭>": 0, "off": 0, "0": 0, " 12 ": 12, "1000000000": 1000000000} {
		h.set(t, "autoHistoryLimit", typed)
		if f, err := h.engine.Ready(h); err != nil || f.AutoHistoryLimit != want || h.engine.State.LimitText() != typed {
			t.Error(typed, f.AutoHistoryLimit, err)
		}
	}
	h.set(t, "autoHistoryLimit", "7")
	for _, wrong := range []string{"", "-2", "x", "1000000001"} {
		h.set(t, "autoHistoryLimit", wrong)
		if _, err := h.engine.Ready(h); err == nil || err.Error() != "提交上限格式无效" || h.engine.State.Form().AutoHistoryLimit != 7 || h.engine.State.LimitText() != wrong {
			t.Error(wrong, err)
		}
	}
	for n, want := range map[int]string{-1: "<无限>", 0: "<关闭>", 5: "5"} {
		v := h.store.values
		v.AutoHistoryLimit = n
		if got := h.engine.State.Filled(v, h.Text); got.LimitText() != want {
			t.Error(n, got.LimitText())
		}
	}
}

func TestSubmittingNeedsAWholeFolderName(t *testing.T) {
	h := opened()
	h.do(t, "settings.edit", Edit{Fields: []Field{{Name: "avatarSource", Value: "local"}, {Name: "avatarDirectory", Value: "faces"}}})
	if _, err := h.engine.Ready(h); err == nil || err.Error() != "请填写头像文件夹的绝对路径" {
		t.Error(err)
	}
	h.set(t, "avatarSource", "none")
	if f, err := h.engine.Ready(h); err != nil || f.AvatarDirectory != "faces" {
		t.Error(err)
	}
}

func TestWrappingDiffsAndSourceApart(t *testing.T) {
	h := opened()
	wraps := func() [2]bool {
		f := h.engine.State.Form()
		return [2]bool{f.Wrap, preferences.SourceWraps(f.Wrap, f.SourceWrap)}
	}
	for _, step := range []struct {
		name, value string
		want        [2]bool
	}{{"diffWrap", "true", [2]bool{true, false}}, {"sourceWrap", "true", [2]bool{true, true}}, {"diffWrap", "false", [2]bool{false, true}}, {"wrap", "true", [2]bool{true, true}}, {"wrap", "false", [2]bool{false, false}}} {
		if h.set(t, step.name, step.value); wraps() != step.want {
			t.Error(step, wraps())
		}
	}
	for _, other := range []string{"diffWrap", "sourceWrap"} {
		h.refuses(t, "settings.edit", Edit{Fields: []Field{{Name: other, Value: "true"}, {Name: "wrap", Value: "true"}}}, "设置草稿选项无效：wrap")
		h.refuses(t, "settings.edit", Edit{Fields: []Field{{Name: "wrap", Value: "true"}, {Name: other, Value: "true"}}}, "设置草稿选项无效："+other)
	}
}

func TestReturningToTwoColumns(t *testing.T) {
	h := opened()
	h.set(t, "columns", "1")
	if h.set(t, "columns", "2"); h.engine.State.Form().Layout != 0 {
		t.Error("still one column")
	}
}

func TestLogOutputFitsTheFile(t *testing.T) {
	h := opened()
	h.do(t, "settings.edit", Edit{Fields: []Field{{Name: "logOutputKiB", Value: "1024"}, {Name: "logFileMiB", Value: "8"}}})
	h.set(t, "logFileMiB", "2")
	if logs := h.engine.State.Form().Diagnostics; logs.FileMiB != 2 || logs.OutputKiB != 256 {
		t.Error(logs)
	}
	h.refuses(t, "settings.edit", Edit{Fields: []Field{{Name: "logFileMiB", Value: "1"}, {Name: "logOutputKiB", Value: "256"}}}, "日志输出超过轮转文件限制")
}

func TestEditsThatAreRefused(t *testing.T) {
	h := opened()
	h.refuses(t, "settings.edit", Edit{}, "请提供有效的设置草稿")
	h.refuses(t, "settings.edit", Edit{Fields: make([]Field, len(Fields)+1)}, "请提供有效的设置草稿")
	var all []Field
	for _, name := range Fields {
		if f := field(t, h.window(WindowInput{}), name); f.Kind == settingsview.Number {
			all = append(all, Field{Name: name, Value: f.NumberState.Draft})
		} else {
			all = append(all, Field{Name: name, Value: f.Value})
		}
	}
	h.do(t, "settings.edit", Edit{Fields: all})
	h.refuses(t, "settings.edit", Edit{Fields: []Field{{Name: "missing", Value: ""}}}, "未知或重复的设置草稿：missing")
	h.refuses(t, "settings.edit", Edit{Fields: []Field{{Name: "font", Value: "a"}, {Name: "font", Value: "b"}}}, "未知或重复的设置草稿：font")
	h.refuses(t, "settings.edit", Edit{Fields: []Field{{Name: "font", Value: "a"}, {Name: "theme", Value: "missing"}}}, "设置草稿选项无效：theme")
	edit := Edit{Fields: []Field{{Name: "font", Value: "a"}}, Token: "another"}
	h.refuses(t, "settings.edit", edit, "设置草稿已变化，请重新查询")
	h.git.verifying = true
	h.refuses(t, "settings.edit", edit, "请等待设置探测完成")
	h.engine.State = h.engine.State.WithWindow(false, 2)
	h.refuses(t, "settings.edit", edit, "请先打开设置")
	h.Closes = true
	h.refuses(t, "settings.edit", edit, "应用正在关闭")

	h = opened()
	h.do(t, "settings.edit", Edit{Fields: []Field{{Name: "font", Value: "a"}}, Token: h.engine.Token(h)})
	for _, incomplete := range []string{`{"fields":[{"name":"font"}]}`, `{"fields":[{"value":"x"}]}`, `{"fields":[{"name":"font","value":"x","more":1}]}`} {
		h.commands().Refuses(t, "settings.edit", incomplete, "参数草稿需要 name 和 value")
	}
}

func TestAFinishedEditKeepsNoForm(t *testing.T) {
	h := opened()
	v, err := h.commands().Prepare("settings.edit", encoded(t, Edit{Fields: []Field{{Name: "font", Value: "secret"}}}))
	if err != nil {
		t.Fatal(err)
	}
	e := h.commands().Start(t, "settings.edit", v)
	if err := v.Apply(h, e); err != nil {
		t.Fatal(err)
	}
	e.Kernel.FinishBody(nil)
	if h.engine.State.Form().Font != "secret" || v.(*change).next.form.Font != "" || strings.Contains(encoded(t, e.Result), "secret") {
		t.Error("the form is kept in the execution")
	}
}

func TestOnlyASearchStaysOutOfTheHistory(t *testing.T) {
	query := "x"
	for name, c := range map[string]struct {
		edit Edit
		want bool
	}{"search": {Edit{Query: &query}, true}, "reveal": {Edit{Reveal: "font"}, false}, "category": {Edit{Category: "reading"}, false}, "field": {Edit{Fields: []Field{{Name: "font", Value: "x"}}}, false}} {
		v, err := prepareEdit(opened(), c.edit)
		if err != nil || v.(feature.Transient).Transient() != c.want {
			t.Error(name, err)
		}
	}
}

func TestReceiptsOfAnEdit(t *testing.T) {
	h := opened()
	key := h.engine.State.Key(h.Text)
	effect := featuretest.Effects(h.set(t, "font", "Menlo"))[0]
	before, after := feature.PanelFact.In(effect.Before), feature.PanelFact.In(effect.After)
	if want := (feature.PanelSummary{Panel: "settings", Visible: true, Key: key, SettingsSession: 1, Fields: len(Fields)}); !reflect.DeepEqual(*before, want) {
		t.Error(before, want)
	}
	if want := (feature.PanelSummary{Panel: "settings", Visible: true, Key: h.engine.State.Key(h.Text), SettingsSession: 1, Fields: len(Fields)}); !reflect.DeepEqual(*after, want) || after.Key == key {
		t.Error(after, want)
	}
}

func TestFindingAPlaceInTheWindow(t *testing.T) {
	h := opened()
	h.engine.State.reading = Reading{X: 1, Y: 9, Version: 4}
	form := encoded(t, h.engine.State.Form())
	step := func(edit Edit, kinds ...string) (before, after feature.PanelSummary) {
		t.Helper()
		token := h.engine.Token(h)
		edit.Token = token
		e := h.do(t, "settings.edit", edit)
		featuretest.ExpectKinds(t, e, kinds...)
		if len(kinds) == 0 {
			if h.engine.Token(h) != token {
				t.Error("nothing changed, but the token did")
			}
			return
		}
		if h.engine.Token(h) == token {
			t.Error("the token does not name the place", edit)
		}
		effect := featuretest.Effects(e)[0]
		return *feature.PanelFact.In(effect.Before), *feature.PanelFact.In(effect.After)
	}
	query := "font"
	step(Edit{Query: &query}, "settings.search.applied")
	if r := h.engine.Report(h); r.SearchQuery != "font" || r.RevealedField != "" || r.Category != "general" || h.engine.State.reading != (Reading{X: 1, Y: 9, Version: 4}) {
		t.Error(r, h.engine.State.reading)
	}
	step(Edit{Query: &query})
	before, after := step(Edit{Reveal: "logDays"}, "settings.reveal.applied")
	if before.Selected != "" || after.Selected != "logDays" || before.Key != "general" || after.Key != "diagnostics" {
		t.Error(before, after)
	}
	if r := h.engine.Report(h); r.SearchQuery != "" || r.RevealedField != "logDays" || r.Category != "diagnostics" || h.engine.State.reading != (Reading{Version: 5}) || h.engine.State.place.reveals != 1 {
		t.Error(r, h.engine.State.reading)
	}
	// Asking again brings it back into view.
	step(Edit{Reveal: "logDays"}, "settings.reveal.applied")
	if h.engine.State.place.reveals != 2 || h.engine.State.reading.Version != 5 {
		t.Error(h.engine.State.place, h.engine.State.reading)
	}
	step(Edit{Category: "diagnostics"}, "settings.category.applied")
	step(Edit{Category: "diagnostics"})
	step(Edit{Category: "reading"}, "settings.category.applied")
	if r := h.engine.Report(h); r.Category != "reading" || r.RevealedField != "" || h.engine.State.reading.Version != 6 {
		t.Error(r, h.engine.State.reading)
	}
	step(Edit{Reveal: "wrap"}, "settings.reveal.applied")
	if h.engine.Report(h).RevealedField != "diffWrap" {
		t.Error("the older name leads nowhere")
	}
	if encoded(t, h.engine.State.Form()) != form || h.git.forgotten != 0 {
		t.Error("looking for a setting changed one")
	}

	long := strings.Repeat("x", 1025)
	h.refuses(t, "settings.edit", Edit{Query: &long}, "设置搜索内容过长")
	h.refuses(t, "settings.edit", Edit{Reveal: "missing"}, "未知设置项")
	h.refuses(t, "settings.edit", Edit{Category: "missing"}, "无效设置分类")
	for _, edit := range []Edit{{Category: "reading", Reveal: "font"}, {Category: "reading", Query: &query}, {Reveal: "font", Query: &query}, {Category: "reading", Fields: []Field{{Name: "font", Value: "a"}}}} {
		h.refuses(t, "settings.edit", edit, "请提供一项设置导航操作")
	}
	limit := strings.Repeat("x", 1024)
	step(Edit{Query: &limit}, "settings.search.applied")
	h.engine.State = h.engine.State.WithWindow(true, 2)
	if r := h.engine.Report(h); r.SearchQuery != "" || r.RevealedField != "" {
		t.Error("another opening keeps the search", r)
	}
}
