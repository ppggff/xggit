package settings

import (
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"xggit/internal/colors"
	"xggit/internal/gitread"
	"xggit/internal/settingsui"
	"xggit/internal/settingsview"
	"xggit/internal/themeedit"
	"xggit/internal/updatecheck"
	"xggit/internal/viewstate"
)

func (h *fakeHost) window(in WindowInput) settingsview.Snapshot {
	in.Text = func(key string) string { return "{" + key + "}" }
	in.Paint = colors.New("gitweb", nil)
	if in.Themes == nil {
		in.Themes = []Theme{{"gitweb", "GitWeb"}, {"ocean", "Ocean"}}
	}
	return h.engine.Window(h, in)
}

func field(t *testing.T, s settingsview.Snapshot, name string) settingsview.Field {
	t.Helper()
	for _, f := range s.Fields() {
		if f.Name == name {
			return f
		}
	}
	t.Fatal("no field", name)
	return settingsview.Field{}
}

func TestTheWindowShowsTheForm(t *testing.T) {
	h := opened()
	first := h.window(WindowInput{})
	for name, want := range map[string][2]string{
		"language": {"zh-Hans", "{}"}, "theme": {"gitweb", "GitWeb"}, "automationEnabled": {"false", "{启用 xggitctl}"}, "activityMotion": {"true", "{启用动画}"},
		"toolbarSlots": {"3", "{3}"}, "autoUpdateChecks": {"true", "{自动检查更新}"}, "autoUpdateCheckIntervalHours": {"24", "{{24 小时}}"},
		"filesRowHover": {"true", ""}, "hoverModifier": {"shift", "{按住 Shift}"}, "historyBatch": {"200", "{200}"}, "autoHistoryLimit": {"100000", "{自动加载提交上限}"},
		"typeface.diff.size": {"0", "{{默认字号}}"}, "diffContext": {"3", "{{3 行}}"}, "columns": {"2", "{}"}, "diffMarkerPosition": {"fixed", "{}"}, "sourceWrap": {"false", "{新页源码自动换行}"},
		"recordOperations": {"true", "{记录操作历史}"}, "logLevel": {"info", "{INFO}"}, "logFileMiB": {"1", "{1 MiB}"}, "logDays": {"7", "{7}"}, "logOutputKiB": {"64", "{64 KiB}"},
	} {
		if f := field(t, first, name); f.Value != want[0] || want[1] != "" && f.Caption != want[1] {
			t.Errorf("%s: %q %q", name, f.Value, f.Caption)
		}
	}
	if !field(t, first, "logCaptureGit").Disabled {
		t.Error("Git output is recorded without the debug level")
	}
	h.do(t, "settings.edit", Edit{Fields: []Field{
		{Name: "language", Value: "en"}, {Name: "theme", Value: "ocean"}, {Name: "automationEnabled", Value: "true"}, {Name: "activityMotion", Value: "false"}, {Name: "toolbarSlots", Value: "0"}, {Name: "autoUpdateChecks", Value: "false"}, {Name: "autoUpdateCheckIntervalHours", Value: "168"},
		{Name: "filesRowHover", Value: "false"}, {Name: "hoverModifier", Value: "alt"}, {Name: "historyBatch", Value: "0"}, {Name: "autoHistoryLimit", Value: "off"}, {Name: "typeface.diff.size", Value: "20"}, {Name: "typeface.diff.family", Value: "Georgia"}, {Name: "diffContext", Value: "full"}, {Name: "columns", Value: "1"},
		{Name: "diffMarkerPosition", Value: "native"}, {Name: "sourceWrap", Value: "true"}, {Name: "recordOperations", Value: "false"}, {Name: "logLevel", Value: "debug"}, {Name: "logFileMiB", Value: "2"}, {Name: "logDays", Value: "0"}, {Name: "logOutputKiB", Value: "256"}, {Name: "font", Value: "Menlo"}, {Name: "fontSize", Value: "17"}, {Name: "avatarSource", Value: "local"},
	}})
	next := h.window(WindowInput{})
	for name, want := range map[string][2]string{
		"language": {"en", ""}, "theme": {"ocean", "Ocean"}, "automationEnabled": {"true", ""}, "activityMotion": {"false", ""}, "toolbarSlots": {"0", "{0}"}, "autoUpdateChecks": {"false", ""}, "autoUpdateCheckIntervalHours": {"168", "{{7 天}}"},
		"filesRowHover": {"false", ""}, "hoverModifier": {"alt", "{按住 Option / Alt}"}, "historyBatch": {"0", "{{全部}}"}, "autoHistoryLimit": {"off", ""}, "typeface.diff.size": {"20", "{{20 点}}"}, "typeface.diff.family": {"Georgia", ""}, "diffContext": {"full", "{{全文}}"}, "columns": {"1", ""},
		"diffMarkerPosition": {"native", ""}, "sourceWrap": {"true", ""}, "recordOperations": {"false", ""}, "logLevel": {"debug", "{DEBUG}"}, "logFileMiB": {"2", "{2 MiB}"}, "logDays": {"0", "{{不限天数}}"}, "logOutputKiB": {"256", "{256 KiB}"}, "avatarSource": {"local", ""},
	} {
		if f := field(t, next, name); f.Value != want[0] || want[1] != "" && f.Caption != want[1] {
			t.Errorf("%s: %q %q", name, f.Value, f.Caption)
		}
	}
	if v := next.Values(); v.SampleFont != "Menlo" || v.SampleSize != 17 || v.FormToken != h.engine.Token(h) || v.Scene != "run:settings:1" || !v.Open || v.Session != 1 || v.CLIHint != "<允许本机程序读取已登记仓库（含 SSH）、控制窗口并发表讨论。>" {
		t.Errorf("%+v", v)
	}
	if field(t, next, "logCaptureGit").Disabled || field(t, next, "autoHistoryLimit").Selected != "{关闭}" {
		t.Error("the fields do not follow one another")
	}
	for _, o := range field(t, next, "logOutputKiB").Options {
		if o.Disabled != (o.Value == "1024") {
			t.Error("output", o)
		}
	}
	for name, n := range map[string]settingsview.Field{"fontSize": {NumberKey: "font-size", NumberValue: 17, Low: 9, High: 30}, "tabWidth": {NumberKey: "<Tab 宽度>", NumberValue: 4, Low: 1, High: 16}} {
		if f := field(t, next, name); f.NumberKey != n.NumberKey || f.NumberValue != n.NumberValue || f.Low != n.Low || f.High != n.High || f.InputKey != "settings/"+name || f.Lifetime != "run:1" {
			t.Errorf("%+v", f)
		}
	}
	if f := field(t, next, "avatarDirectory"); f.Lifetime != "run:1" || f.Hidden {
		t.Errorf("%+v", f)
	}
	next.Fields()[0].Options[0].Value = "x"
	if field(t, next, "language").Options[0].Value != "zh-Hans" {
		t.Error("the window can be written to")
	}
}

func TestTheWindowSaysWhyItCannotSave(t *testing.T) {
	h := opened()
	if v := h.window(WindowInput{}).Values(); v.SaveDisabled || v.InvalidField != "" || v.ValidationMessage != "" || !v.NumbersValid || !v.AutoLimitValid {
		t.Errorf("%+v", v)
	}
	for _, c := range []struct{ name, value, message string }{
		{"fontSize", "x", "{请检查}  {字体与排版} › {字号}"},
		{"autoHistoryLimit", "x", "{请检查}  {阅读列表} › {自动加载全部的上限}"},
		{"gitExecutable", "bin/git", "{请检查}  {仓库与 Git} › {可执行文件}"},
	} {
		h := opened()
		h.set(t, c.name, c.value)
		s := h.window(WindowInput{})
		v := s.Values()
		if !v.SaveDisabled || v.InvalidField != c.name || !strings.HasPrefix(v.ValidationMessage, "{请检查}  {") || !strings.HasSuffix(v.ValidationMessage, " › "+field(t, s, c.name).Label) || !field(t, s, c.name).Invalid {
			t.Errorf("%s %q %q", c.name, v.InvalidField, v.ValidationMessage)
		}
	}
	h.do(t, "settings.edit", Edit{Fields: []Field{{Name: "avatarSource", Value: "local"}, {Name: "avatarDirectory", Value: "x"}, {Name: "fontSize", Value: "x"}}})
	if v := h.window(WindowInput{}).Values(); !v.SaveDisabled || v.InvalidField != "avatarDirectory" || !strings.HasSuffix(v.ValidationMessage, "{（共 2 项）}") || v.NumbersValid {
		t.Errorf("%q %q", v.InvalidField, v.ValidationMessage)
	}
	h = opened()
	if !h.window(WindowInput{Program: Program{Loading: true}}).Values().SaveDisabled {
		t.Error("saved while Git is tried")
	}
}

func TestTheWindowShowsTheGitProgram(t *testing.T) {
	h := opened()
	h.set(t, "gitExecutable", "/new/git")
	active := gitread.Executor{Path: "/usr/bin/git", Version: "2.1"}
	probe := &gitread.Executor{Executable: "/new/git", Path: "/new/git", Version: "2.9"}
	for name, c := range map[string]struct {
		program Program
		want    settingsview.Git
	}{
		"verified": {Program{Active: active, Verified: true}, settingsview.Git{Current: "{当前：2.1}", CurrentPath: "/usr/bin/git"}},
		"unknown":  {Program{Active: active}, settingsview.Git{}},
		"trying":   {Program{Active: active, Verified: true, Candidate: "/new/git", Probe: probe, Loading: true, Task: "k"}, settingsview.Git{Current: "{当前：2.1}", CurrentPath: "/usr/bin/git", Busy: true, ProbeDisabled: true, CancelKey: "k"}},
		"tried":    {Program{Active: active, Verified: true, Candidate: "/new/git", Probe: probe}, settingsview.Git{Current: "{当前：2.1}", CurrentPath: "/usr/bin/git", Probe: "/new/git · 2.9"}},
		"in use":   {Program{Active: *probe, Verified: true, Candidate: "/new/git", Probe: probe}, settingsview.Git{Probe: "/new/git · 2.9"}},
		"another":  {Program{Active: active, Verified: true, Candidate: "/x", Probe: probe, Error: "e", Problem: "p"}, settingsview.Git{Current: "{当前：2.1}", CurrentPath: "/usr/bin/git", JobError: "p", JobErrorDetail: "e"}},
		"failed":   {Program{Candidate: "/new/git", Error: "e", Problem: "p"}, settingsview.Git{JobError: "p", JobErrorDetail: "e", Failure: "{Git 探测失败，当前配置未更改}", FailureDetail: "e"}},
		"unsaved":  {Program{Candidate: "/new/git", Probe: probe, Error: "e"}, settingsview.Git{JobErrorDetail: "e", Probe: "/new/git · 2.9", Failure: "{设置保存失败，当前配置未更改}", FailureDetail: "e"}},
	} {
		if got := h.window(WindowInput{Program: c.program}).Values().Git; got != c.want {
			t.Errorf("%s\ngot  %+v\nwant %+v", name, got, c.want)
		}
	}
	h.git.verifying = true
	if got := h.window(WindowInput{}).Values().Git; !got.SettingsBusy {
		t.Error("settings wait for Git")
	}
	h.git.verifying = false
	h.set(t, "gitExecutable", "git/bin")
	if got := h.window(WindowInput{Program: Program{Candidate: "", Probe: probe, Error: "e"}}).Values().Git; !got.ProbeDisabled || !strings.HasPrefix(got.Error, "<Git 路径必须是绝对路径") || got.Probe != "" || got.Failure != "" {
		t.Errorf("%+v", got)
	}
}

func TestTheWindowShowsTheRestOfTheApplication(t *testing.T) {
	h := opened()
	at := time.Date(2030, 1, 2, 3, 4, 0, 0, time.Local)
	for outcome, want := range map[string]string{
		updatecheck.UpToDate: "{最近检查} · 2030-01-02 03:04 · {当前已是最新版本}", updatecheck.Available: "{最近检查} · 2030-01-02 03:04 · {发现新版本 v9}",
		updatecheck.Failed: "{最近检查} · 2030-01-02 03:04 · {检查失败}", "later": "{尚未检查更新}",
	} {
		if v := h.window(WindowInput{Updates: Updates{Last: updatecheck.Summary{At: at, Outcome: outcome, Version: "v9"}}}).Values(); v.UpdateResult != want || v.UpdateCheckLabel != "{立即检查}" {
			t.Error(outcome, v.UpdateResult)
		}
	}
	v := h.window(WindowInput{Updates: Updates{Checking: true, Unusable: "busy"}, CLI: CLI{Instance: "i", Path: "p", Status: "s", Usage: "u", Report: "r", ReportVersion: settingsview.ReportVersion{Listener: 8, Revision: 12}}}).Values()
	if v.UpdateResult != "{尚未检查更新}" || v.UpdateCheckLabel != "{正在检查更新…}" || v.UpdateCheckReason != "busy" || v.CLIInstance != "i" || v.CLIPath != "p" || v.CLIStatus != "s" || v.CLIUsageStatus != "u" || v.CLIReport != "r" || v.CLIReportVersion != (settingsview.ReportVersion{Listener: 8, Revision: 12}) || v.NoResultHover {
		t.Errorf("%+v", v)
	}
	h.store.values.ListHoverDisabled = []string{"settings-results"}
	h.drawn = &Reading{Y: 8}
	if v := h.window(WindowInput{}).Values(); !v.NoResultHover || v.Reading.Y != 8 {
		t.Errorf("%+v", v)
	}
	s := h.window(WindowInput{})
	for _, category := range settingsview.Categories() {
		if s.Text(category.Label) != "{"+category.Label+"}" || category.Tooltip != "" && s.Text(category.Tooltip) != "{"+category.Tooltip+"}" {
			t.Error(category)
		}
	}
	for _, phrase := range phrases {
		if s.Text(phrase) != "{"+phrase+"}" {
			t.Error(phrase)
		}
	}
	own := themeedit.Definition{Base: "gitweb", Colors: map[string]string{
		"widget.action.border": "#010101", "widget.input.border": "#020202", "widget.primary.background": "#030303",
		"widget.primary.hover": "#040404", "widget.primary.pressed": "#050505", "widget.primary.text": "#060606",
	}}
	paint := colors.New("own", &own)
	if plain := style(colors.New("gitweb", nil)); plain.MenuDecorated || plain.InputDecorated || plain.PrimaryDecorated {
		t.Errorf("%+v", plain)
	}
	got := style(paint)
	if !got.MenuDecorated || !got.InputDecorated || !got.PrimaryDecorated || got.InputBorder != paint.Widget("input.border") || got.MenuBorder != paint.Widget("action.border") || got.Primary != paint.Widget("primary.background") || got.PrimaryHover != paint.Widget("primary.hover") || got.PrimaryPressed != paint.Widget("primary.pressed") || got.PrimaryText != paint.Widget("primary.text") || got.InputDecorated != paint.Decorated("input.border") || got.PrimaryDecorated != paint.Decorated("primary") {
		t.Errorf("%+v", got)
	}
}

func TestReportsOfAnotherWindow(t *testing.T) {
	h := opened()
	frame := h.window(WindowInput{})
	good := settingsui.Report{HasReading: true, X: 0, Y: 5, Inputs: []settingsui.Input{{Key: "settings/font"}, {Key: settingsview.SearchInputKey}}, Numbers: []settingsui.NumberReading{{Key: "font-size", Reading: viewstate.InputReading{}}}}
	if err := h.engine.Check(h, frame, good); err != nil {
		t.Fatal(err)
	}
	for reason, change := range map[string]func(*settingsui.Report){
		"未知设置输入组件": func(r *settingsui.Report) { r.Inputs = []settingsui.Input{{Key: ""}} },
		"未知设置数字组件": func(r *settingsui.Report) { r.Numbers[0].Key = "" },
		"无效设置滚动位置": func(r *settingsui.Report) { r.X = -1 },
	} {
		r := good
		r.Numbers = slices.Clone(good.Numbers)
		change(&r)
		if err := h.engine.Check(h, frame, r); err == nil || err.Error() != reason {
			t.Error(reason, err)
		}
	}
	for _, y := range []float32{-1, float32(math.Inf(1)), float32(math.NaN())} {
		if err := h.engine.Check(h, frame, settingsui.Report{HasReading: true, Y: y}); err == nil {
			t.Error("scrolled to", y)
		}
	}
	for name, change := range map[string]func(*fakeHost){
		"closing":  func(h *fakeHost) { h.Closes = true },
		"closed":   func(h *fakeHost) { h.engine.State = h.engine.State.WithWindow(false, 1) },
		"reopened": func(h *fakeHost) { h.engine.State = h.engine.State.WithWindow(true, 2) },
		"moved":    func(h *fakeHost) { h.engine.State.reading.Version++ },
	} {
		h := opened()
		change(h)
		if err := h.engine.Check(h, frame, good); err == nil || err.Error() != "设置窗口已变化" {
			t.Error(name, err)
		}
	}
}

func TestControlsAskForCommands(t *testing.T) {
	h := opened()
	h.set(t, "gitExecutable", "/new/git")
	frame := h.window(WindowInput{})
	token := h.engine.Token(h)
	for _, c := range []struct {
		action  settingsui.Action
		command string
		want    string
	}{
		{settingsui.Action{Kind: settingsui.Category, Value: "reading"}, "settings.edit", `{"category":"reading","projectionToken":"T"}`},
		{settingsui.Action{Kind: settingsui.Search, Value: ""}, "settings.edit", `{"projectionToken":"T","query":""}`},
		{settingsui.Action{Kind: settingsui.Reveal, Value: "font"}, "settings.edit", `{"projectionToken":"T","reveal":"font"}`},
		{settingsui.Action{Kind: settingsui.Edit, Name: "font", Value: "x"}, "settings.edit", `{"fields":[{"name":"font","value":"x"}],"projectionToken":"T"}`},
		{settingsui.Action{Kind: settingsui.Apply}, "settings.apply", `{}`},
		{settingsui.Action{Kind: settingsui.Close}, "panel.close", `{"panel":"settings"}`},
		{settingsui.Action{Kind: settingsui.Updates}, "app.updates", `{}`},
		{settingsui.Action{Kind: settingsui.CheckUpdates}, "updates.check", `{"projectionToken":"U"}`},
		{settingsui.Action{Kind: settingsui.Diagnostics}, "diagnostics.open", `{}`},
		{settingsui.Action{Kind: settingsui.EditTheme, Value: "ocean"}, "theme.editor", `{"target":"ocean"}`},
		{settingsui.Action{Kind: settingsui.EditTheme}, "theme.editor", `{}`},
		{settingsui.Action{Kind: settingsui.UsageReport, Value: "show"}, "automation.report", `{"kind":"show"}`},
		{settingsui.Action{Kind: settingsui.UsageCopy}, "clipboard.copy", `{"kind":"cli-usage"}`},
		{settingsui.Action{Kind: settingsui.AgentCopy}, "clipboard.copy", `{"kind":"cli-ai"}`},
		{settingsui.Action{Kind: settingsui.AutomationCopy}, "clipboard.copy", `{"kind":"cli-connection"}`},
		{settingsui.Action{Kind: settingsui.ProbeGit}, "git.probe", `{"executable":"/new/git"}`},
	} {
		c.action.Source = "button"
		o, err := h.engine.Order(frame, "U", "T", c.action)
		if err != nil || o.Command != c.command || encoded(t, o.Arguments) != c.want || o.Continues != (c.action.Kind == settingsui.Edit) {
			t.Error(c.action, o, err)
		}
		for _, source := range []string{"menu", "internal", "shortcut", "other"} {
			action := c.action
			action.Source = source
			_, err := h.engine.Order(frame, "U", "T", action)
			known := source == "menu" || source == "internal" || source == "shortcut" && action.Kind == settingsui.Reveal
			if action.Kind == settingsui.CheckUpdates {
				known = false
			}
			if known != (err == nil) {
				t.Error(source, action.Kind, err)
			}
		}
	}
	if o, err := h.engine.Order(frame, "", "T", settingsui.Action{Kind: settingsui.CancelGit}); err != nil || o != (Order{}) {
		t.Error(o, err)
	}
	if _, err := h.engine.Order(frame, "U", "T", settingsui.Action{Source: "button"}); err == nil || err.Error() != "未知设置语义事件" {
		t.Error(err)
	}
	busy := h.window(WindowInput{Updates: Updates{Unusable: "busy"}})
	for _, wrong := range []struct {
		frame   settingsview.Snapshot
		updates string
	}{{frame, ""}, {busy, "U"}} {
		if _, err := h.engine.Order(wrong.frame, wrong.updates, "T", settingsui.Action{Kind: settingsui.CheckUpdates, Source: "button"}); err == nil || err.Error() != "更新状态已变化，请重新查询" {
			t.Error(err)
		}
	}

	action := settingsui.Action{Scene: frame.Values().Scene, Token: token}
	if err := h.engine.Fits(h, frame, token, action); err != nil {
		t.Error(err)
	}
	for name, wrong := range map[string]settingsui.Action{"scene": {Token: token}, "token": {Scene: action.Scene}} {
		if h.engine.Fits(h, frame, token, wrong) == nil {
			t.Error(name)
		}
	}
	h.set(t, "font", "x")
	if h.engine.Fits(h, frame, token, action) == nil {
		t.Error("the form has changed")
	}
	if err := h.engine.Fits(h, frame, h.engine.Token(h), action); err != nil {
		t.Error("changed by the control before", err)
	}
	h.engine.State = h.engine.State.WithWindow(true, 2)
	if h.engine.Fits(h, frame, h.engine.Token(h), action) == nil {
		t.Error("another window")
	}
}

func TestAFormOfAnOlderVersionShowsTheSettingsInUse(t *testing.T) {
	h := newHost()
	v := &h.store.values
	v.AutomationEnabled, v.CLIUsageRecording, v.CLIFeedback, v.ActivityMotionDisabled, v.AutoUpdateChecksDisabled = true, true, true, true, true
	v.ToolbarSlots, v.AutoUpdateCheckIntervalHours = 1, 48
	h.engine.State.open = true
	s := h.window(WindowInput{})
	for name, want := range map[string]string{
		"automationEnabled": "true", "cliUsageRecording": "true", "cliFeedback": "true", "activityMotion": "false",
		"autoUpdateChecks": "false", "toolbarSlots": "1", "autoUpdateCheckIntervalHours": "48",
	} {
		if f := field(t, s, name); f.Value != want {
			t.Error(name, f.Value)
		}
	}
	h.set(t, "typeface.diff.size", "12")
	if h.engine.State.Form().Typefaces["diff"].Size != 12 {
		t.Error("no region had a font before")
	}
}

func TestCLIStatusReadsOnlyVisibleRecordedReports(t *testing.T) {
	tr := func(s string) string { return "tr:" + s }
	o := CLIObservation{Instance: "i", Path: "path"}
	if got := o.Describe(tr, tr, nil, nil); got.Path != "path" || got.Instance != "i" || got.Status != "tr:已停用" || got.Usage != "" || got.Report != "" {
		t.Fatal(got)
	}
	o.Running, o.Recording, o.Calls = true, true, 4
	if got := o.Describe(tr, tr, func() bool { return false }, nil); got.Status != "tr:已启动" || got.Usage != "tr:调用 4 条 · 反馈 0 条" || got.Report != "" {
		t.Fatal(got)
	}
	o.Recording, o.Listening, o.Notes, o.Problem = false, true, 2, "failed"
	if got := o.Describe(tr, tr, func() bool { return true }, func() string { return "report" }); got.Status != "failed" || got.Usage != "tr:调用 4 条 · 反馈 2 条" || got.Report != "report" {
		t.Fatal(got)
	}
}
