package settings

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"xggit/internal/colors"
	"xggit/internal/gitread"
	"xggit/internal/preferences"
	"xggit/internal/settingsui"
	"xggit/internal/settingsview"
	"xggit/internal/typeface"
	"xggit/internal/updatecheck"
)

// WindowInput is what the application knows about the window.
type WindowInput struct {
	Text    func(string) string // in the language that is drawn
	Themes  []Theme
	Paint   colors.Palette
	CLI     CLI
	Updates Updates
	Program Program
}

type Theme struct{ ID, Name string }

// CLI is the connection for the command line tool.
type CLI struct {
	Instance, Path, Status, Usage, Report string
}

// Updates is the check for updates that the window can start.
type Updates struct {
	Last     updatecheck.Summary
	Checking bool
	Token    string // of the state that a click refers to
	Unusable string // why it cannot be started
}

// Program is the Git program: the one in use, and the one that was tried for
// the form.
type Program struct {
	Active    gitread.Executor
	Verified  bool
	Candidate string // the setting that was tried, if one was
	Probe     *gitread.Executor
	Loading   bool
	Error     string
	Problem   string // Error in short, in the language that is drawn
	Task      string // identifies the work that can be canceled
}

var phrases = []string{"全部分类", "阅读列表", "导航与查找", "管理面板", "关闭", "代码预览", "切换分类不会保存或丢弃修改", "设置分类", "设置", "版本与更新", "复制给 AI", "复制使用报告", "查看报告", "收起报告", "清空记录", "本机内存保留最近 200 次调用摘要，主动反馈不限条数。分享前请检查反馈文字。关闭对应开关即清除，停用连接或退出全部清空。", "可在本机或通过 SSH 连接当前实例。", "复制状态命令", "实例 ID", "编辑主题", "加载上限预设", "探测版本", "读取中…", "取消", "诊断控制台", "保存", "阅读设置选项", "搜索设置项", "清除设置搜索", "没有匹配的设置项", "设置搜索结果", "请完成数字输入，并保持在允许范围内", "上限可填写 1–1000000000，或选择关闭/无限", "关闭保存不会立即删除旧日志；可在控制台清空。详细内容默认关闭，导出前请检查。", "func 示例() { return 42 }"}

// Scene identifies one opening of the window.
func (c *Engine) Scene(h Host) string {
	return fmt.Sprintf("%s:settings:%d", h.Run(), c.State.session)
}

// Window is what the settings show.
func (c *Engine) Window(h Host, in WindowInput) settingsview.Snapshot {
	s, t, form := c.State, in.Text, c.State.form
	at := s.placed()
	v := settingsview.Values{
		NoResultHover: h.Store().Values().NoListHover("settings-results"), Category: s.Category(), Scene: c.Scene(h), FormToken: c.Token(h),
		Session: s.session, Open: s.open, SampleFont: form.Font, SampleSize: form.FontSize, Reading: h.Reading(s.reading), NumbersValid: true,
		SearchQuery: at.query, RevealedField: at.field, RevealVersion: at.reveals,
		CLIInstance: in.CLI.Instance, CLIPath: in.CLI.Path, CLIStatus: in.CLI.Status, CLIUsageStatus: in.CLI.Usage, CLIReport: in.CLI.Report,
		CLIHint:      h.Text("允许本机程序读取已登记仓库（含 SSH）、控制窗口并发表讨论。"),
		UpdateResult: lastCheck(in.Updates.Last, t), UpdateCheckLabel: t("立即检查"), UpdateCheckReason: in.Updates.Unusable,
		Style: style(in.Paint),
	}
	if in.Updates.Checking {
		v.UpdateCheckLabel = t("正在检查更新…")
	}
	_, v.AutoLimitValid = parseLimit(s.limit, t)
	l := &list{h: h, s: s, text: t}
	l.general(h.Store().Values(), in.Themes)
	l.hovers()
	l.commits(v.AutoLimitValid)
	l.fonts()
	l.diffs()
	l.repository()
	l.logs()
	v.NumbersValid = !l.badNumber
	normalized, wrong := gitread.NormalizeExecutable(form.GitExecutable)
	v.Git = c.git(h, in.Program, normalized, wrong, t)
	v.SaveDisabled = !v.AutoLimitValid || !form.Avatars().DirectoryValid() || !v.NumbersValid || in.Program.Loading || wrong != nil
	if wrong != nil {
		l.fields[slices.IndexFunc(l.fields, func(f settingsview.Field) bool { return f.Name == "gitExecutable" })].Invalid = true
	}
	v.InvalidField, v.ValidationMessage = invalid(l.fields, t)
	labels := map[string]string{}
	for _, category := range settingsview.Categories() {
		labels[category.Label] = t(category.Label)
		if category.Tooltip != "" {
			labels[category.Tooltip] = t(category.Tooltip)
		}
	}
	for _, key := range phrases {
		labels[key] = t(key)
	}
	return settingsview.New(v, l.fields, labels)
}

func style(paint colors.Palette) settingsview.Style {
	return settingsview.Style{
		MenuDecorated: paint.Decorated("action.border"), InputDecorated: paint.Decorated("input.border"), PrimaryDecorated: paint.Decorated("primary"),
		MenuBorder: paint.Widget("action.border"), InputBorder: paint.Widget("input.border"),
		Primary: paint.Widget("primary.background"), PrimaryHover: paint.Widget("primary.hover"), PrimaryPressed: paint.Widget("primary.pressed"), PrimaryText: paint.Widget("primary.text"),
	}
}

func lastCheck(last updatecheck.Summary, t func(string) string) string {
	if last.At.IsZero() {
		return t("尚未检查更新")
	}
	var result string
	switch last.Outcome {
	case updatecheck.UpToDate:
		result = t("当前已是最新版本")
	case updatecheck.Available:
		result = fmt.Sprintf(t("发现新版本 %s"), last.Version)
	case updatecheck.Failed:
		result = t("检查失败")
	default:
		return t("尚未检查更新")
	}
	return t("最近检查") + " · " + last.At.Local().Format("2006-01-02 15:04") + " · " + result
}

func (c *Engine) git(h Host, p Program, normalized string, wrong error, t func(string) string) settingsview.Git {
	matches := wrong == nil && normalized == p.Candidate
	probed := p.Probe != nil && !p.Loading && matches
	v := settingsview.Git{Busy: p.Loading, SettingsBusy: h.Git().Verifying(), ProbeDisabled: p.Loading || wrong != nil, JobError: p.Problem, JobErrorDetail: p.Error, CancelKey: p.Task}
	if wrong != nil {
		v.Error = h.Text(wrong.Error())
	}
	if p.Verified && (!probed || p.Probe.Executable != p.Active.Executable) {
		v.Current, v.CurrentPath = fmt.Sprintf(t("当前：%s"), p.Active.Version), p.Active.Path
	}
	if probed {
		v.Probe = p.Probe.Path + " · " + p.Probe.Version
	}
	if p.Error != "" && matches {
		v.Failure, v.FailureDetail = t("Git 探测失败，当前配置未更改"), p.Error
		if p.Probe != nil {
			v.Failure = t("设置保存失败，当前配置未更改")
		}
	}
	return v
}

// invalid names the first field that keeps the form from being saved.
func invalid(fields []settingsview.Field, t func(string) string) (name, message string) {
	count := 0
	for _, field := range fields {
		if !field.Invalid {
			continue
		}
		count++
		if count > 1 {
			continue
		}
		name = field.Name
		for _, category := range settingsview.Categories() {
			if settingsview.FieldCategory(name) == category.Value {
				message = t(category.Label) + " › " + field.Label
				break
			}
		}
	}
	if count == 0 {
		return "", ""
	}
	message = t("请检查") + "  " + message
	if count > 1 {
		message += fmt.Sprintf(t("（共 %d 项）"), count)
	}
	return name, message
}

// list makes the fields of the form.
type list struct {
	h         Host
	s         State
	text      func(string) string
	fields    []settingsview.Field
	badNumber bool
}

func option(value, label string) settingsview.Choice {
	return settingsview.Choice{Value: value, Label: label}
}

// add gives the field for what still has to be set. The next one moves it.
func (l *list) add(name, label, value, caption string, kind settingsview.Kind) *settingsview.Field {
	l.fields = append(l.fields, settingsview.Field{Name: name, Label: l.text(label), Value: value, Caption: l.text(caption), Kind: kind})
	return &l.fields[len(l.fields)-1]
}

func (l *list) typed(name, label, key, value, caption string) *settingsview.Field {
	f := l.add(name, label, value, caption, settingsview.Text)
	f.InputKey, f.Lifetime = key, l.s.Lifetime(l.h.Run())
	return f
}

func (l *list) toggle(name, label, caption string, value bool) *settingsview.Field {
	return l.add(name, label, strconv.FormatBool(value), caption, settingsview.Toggle)
}

func (l *list) menu(name, label, value, caption string, options []settingsview.Choice) *settingsview.Field {
	f := l.add(name, label, value, caption, settingsview.Menu)
	f.Options = options
	return f
}

// counts is a menu of numbers.
func (l *list) counts(name, label string, value int, numbers []int, caption func(int) string) *settingsview.Field {
	options := make([]settingsview.Choice, 0, len(numbers))
	for _, n := range numbers {
		options = append(options, option(strconv.Itoa(n), caption(n)))
	}
	return l.menu(name, label, strconv.Itoa(value), caption(value), options)
}

func (l *list) number(name, label string) {
	n, _ := numberField(name, l.s.form, l.h.Text)
	typed, ok := l.s.numbers[n.key]
	if !ok {
		typed = n.shown()
	}
	f := l.add(name, label, "", label, settingsview.Number)
	f.InputKey, f.Lifetime = "settings/"+name, l.s.Lifetime(l.h.Run())
	f.NumberKey, f.NumberValue, f.Low, f.High, f.NumberState = n.key, n.value, n.low, n.high, typed
	if typed.Initialized && !typed.Valid {
		l.badNumber = true
		f.Invalid, f.Tooltip = true, fmt.Sprintf(l.text("请输入 %g 到 %g 之间的数字"), n.low, n.high)
	}
}

// chosen is a value of the form, or the one in use if the form has none.
func chosen[T any](draft *T, used T) T {
	if draft != nil {
		return *draft
	}
	return used
}

func (l *list) general(used preferences.Values, themes []Theme) {
	t, form := l.text, l.s.form
	f := l.add("language", "语言 / Language", form.Language, "", settingsview.Segmented)
	f.Header = t("界面外观")
	f.Options = []settingsview.Choice{option("zh-Hans", "简体中文"), option("en", "English")}
	f = l.add("theme", "主题", form.Theme, colors.Label(form.Theme), settingsview.Theme)
	for _, theme := range themes {
		f.Options = append(f.Options, option(theme.ID, theme.Name))
		if form.Theme == theme.ID {
			f.Caption = theme.Name
		}
	}
	l.toggle("automationEnabled", "本机 CLI 连接", "启用 xggitctl", chosen(form.AutomationEnabled, used.AutomationEnabled))
	l.toggle("cliUsageRecording", "使用记录", "记录 xggitctl 调用", chosen(form.CLIUsageRecording, used.CLIUsageRecording))
	l.toggle("cliFeedback", "主动反馈", "接收 AI 主动反馈", chosen(form.CLIFeedback, used.CLIFeedback))
	l.toggle("activityMotion", "活动光点动画", "启用动画", chosen(form.ActivityMotion, !used.ActivityMotionDisabled))
	l.counts("toolbarSlots", "标题栏快捷入口数", chosen(form.ToolbarSlots, used.ToolbarSlots), slotCounts, strconv.Itoa)
	l.toggle("autoUpdateChecks", "检查方式", "自动检查更新", chosen(form.AutoUpdateChecks, !used.AutoUpdateChecksDisabled)).Header = t("更新检查")
	interval := form.AutoUpdateCheckIntervalHours
	if interval == 0 {
		interval = used.AutoUpdateCheckIntervalHours
	}
	l.counts("autoUpdateCheckIntervalHours", "自动检查更新间隔", updatecheck.Hours(interval), updatecheck.Intervals(), func(hours int) string {
		switch hours {
		case 1:
			return t("1 小时")
		case 168:
			return t("7 天")
		}
		return fmt.Sprintf(t("%d 小时"), hours)
	})
}

func (l *list) hovers() {
	for _, o := range preferences.ListHovers {
		l.toggle(o.Field, "", o.Label, !slices.Contains(l.s.form.ListHoverDisabled, o.List)).Standalone = true
	}
}

func (l *list) commits(validLimit bool) {
	t, form := l.text, l.s.form
	labels := map[string]string{"always": "直接显示", "shift": "按住 Shift", "alt": "按住 Option / Alt"}
	var options []settingsview.Choice
	for _, key := range modifiers {
		options = append(options, option(key, t(labels[key])))
	}
	held := preferences.Modifier(form.HoverModifier)
	f := l.menu("hoverModifier", "提交悬停预览", held, labels[held], options)
	f.Header, f.Tooltip = t("提交与分支"), t("普通按钮和完整文本提示直接显示；此设置仅控制提交与引用的丰富预览")
	for _, f := range avatarFields(form.Avatars(), t) {
		if f.InputKey != "" {
			f.Lifetime = l.s.Lifetime(l.h.Run())
		}
		l.fields = append(l.fields, f)
	}
	l.number("hashLength", "短 hash 长度")
	l.number("graphLaneSpacing", "分支图横向间距")
	l.counts("historyBatch", "每批加载提交数", form.HistoryBatch, batches, func(n int) string {
		if n == 0 {
			return t("全部")
		}
		return strconv.Itoa(n)
	}).Fill = true
	f = l.typed("autoHistoryLimit", "自动加载全部的上限", "settings/auto-limit", l.s.limit, "自动加载提交上限")
	f.Kind, f.Selected, f.Invalid = settingsview.AutoLimit, limitText(form.AutoHistoryLimit, t), !validLimit
	f.Tooltip = t("当前筛选结果不超过此数量时自动加载全部；超过时按每批数量读取")
	for _, n := range []int{0, 10000, 50000, 100000, 500000, -1} {
		f.Options = append(f.Options, option(limitText(n, t), limitText(n, t)))
	}
}

func (l *list) fonts() {
	t, form := l.text, l.s.form
	l.typed("font", "代码字体", "settings/font", form.Font, "代码字体").Header = t("字体与排版")
	l.number("fontSize", "字号")
	sizes := []int{0}
	for size := 9; size <= 30; size++ {
		sizes = append(sizes, size)
	}
	points := func(size int) string {
		if size == 0 {
			return t("默认字号")
		}
		return fmt.Sprintf(t("%d 点"), size)
	}
	for _, region := range typeface.Regions {
		key, label, value := "typeface."+region.Key, t(region.Label), form.Typefaces[region.Key]
		f := l.typed(key+".family", fmt.Sprintf(t("%s字体"), label), "settings/"+key+".family", value.Family, fmt.Sprintf(t("%s字体"), label))
		f.Placeholder, f.Region = t("默认字体"), label
		name := fmt.Sprintf(t("%s字号"), label)
		l.counts(key+".size", name, value.Size, sizes, points).AccessibleLabel = name + " · " + points(value.Size)
	}
	l.number("tabWidth", "Tab 宽度")
}

func (l *list) diffs() {
	t, form := l.text, l.s.form
	lines := func(context string) string {
		if context == "full" {
			return t("全文")
		}
		return fmt.Sprintf(t("%s 行"), context)
	}
	var options []settingsview.Choice
	for _, context := range preferences.DiffContexts {
		options = append(options, option(context, lines(context)))
	}
	context := preferences.DiffContext(form.DiffContext)
	l.menu("diffContext", "新页 Diff 上下文", context, lines(context), options).Header = t("差异显示")
	l.toggle("showWhitespace", "不可见字符", "新页显示", form.ShowWhitespace)
	l.add("columns", "新页 Diff", strconv.Itoa(2-form.Layout), "", settingsview.Segmented).Options = []settingsview.Choice{option("2", t("双栏")), option("1", t("单栏"))}
	l.add("diffMarkerPosition", "Diff 增删标记位置", preferences.Markers(form.DiffMarkerPosition), "", settingsview.Segmented).Options = []settingsview.Choice{option(preferences.MarkersFixed, t("固定栏")), option(preferences.MarkersNative, t("原生行首"))}
	l.toggle("diffWrap", "", "新页 Diff 自动换行", form.Wrap).Header = t("自动换行")
	l.toggle("sourceWrap", "", "新页源码自动换行", preferences.SourceWraps(form.Wrap, form.SourceWrap))
	l.toggle("blameWrap", "", "Blame 自动换行", form.BlameWrap)
	l.toggle("searchContextWrap", "", "搜索上下文自动换行", form.SearchContextWrap)
	l.toggle("markdownCodeWrap", "", "Markdown 代码块自动换行", form.MarkdownCodeWrap)
	l.toggle("commandOutputWrap", "", "命令结果自动换行", form.CommandOutputWrap)
}

func (l *list) repository() {
	f := l.typed("gitExecutable", "可执行文件", "settings/git-executable", l.s.form.GitExecutable, "Git 可执行文件")
	f.Header, f.Placeholder = l.text("本地 Git"), l.text("默认：PATH 中的 git")
	l.toggle("recordOperations", "", "记录操作历史", l.s.form.RecordOperations).Standalone = true
}

func (l *list) logs() {
	t, logs := l.text, l.s.form.Diagnostics
	var options []settingsview.Choice
	for _, level := range logLevels {
		options = append(options, option(level, strings.ToUpper(level)))
	}
	f := l.menu("logLevel", "日志级别", logs.Level, strings.ToUpper(logs.Level), options)
	f.Header, f.Fill = t("诊断日志"), true
	l.toggle("logSave", "", "保存日志到磁盘", logs.Save)
	f = l.toggle("logCaptureGit", "", "记录 Git 命令和输出", logs.CaptureGit)
	f.Disabled, f.Tooltip = logs.Level != "debug", t("仅 Debug 生效；可能包含路径、搜索词、作者和文件内容，不记录环境变量")
	l.counts("logFileMiB", "单文件大小", logs.FileMiB, logSizes, func(n int) string { return fmt.Sprintf("%d MiB", n) }).Fill = true
	l.number("logFiles", "保留文件数")
	l.counts("logDays", "保留天数", logs.Days, logDays, func(n int) string {
		if n == 0 {
			return t("不限天数")
		}
		return strconv.Itoa(n)
	}).Fill = true
	f = l.counts("logOutputKiB", "单次输出上限", logs.OutputKiB, logOutputs, func(n int) string { return fmt.Sprintf("%d KiB", n) })
	f.Fill, f.Tooltip = true, fmt.Sprintf(t("每个输入/输出流实际上限 %d KiB；也受轮转大小限制，截断会明确标记"), logs.OutputBytes()>>10)
	for i, n := range logOutputs {
		f.Options[i].Disabled = n > logs.FileMiB*128
	}
}

// Check reports why what was drawn does not fit the window any more, or why its
// report cannot be from it.
func (c *Engine) Check(h Host, frame settingsview.Snapshot, report settingsui.Report) error {
	v := frame.Values()
	if h.Closing() || !c.State.open || c.Scene(h) != v.Scene || c.State.reading.Version != v.Reading.Version {
		return errors.New("设置窗口已变化")
	}
	for _, input := range report.Inputs {
		if input.Key != settingsview.SearchInputKey && !slices.ContainsFunc(frame.Fields(), func(f settingsview.Field) bool { return f.InputKey != "" && f.InputKey == input.Key }) {
			return errors.New("未知设置输入组件")
		}
	}
	for _, reading := range report.Numbers {
		if !slices.ContainsFunc(frame.Fields(), func(f settingsview.Field) bool { return f.NumberKey != "" && f.NumberKey == reading.Key }) {
			return errors.New("未知设置数字组件")
		}
	}
	if report.HasReading && (!position(report.X) || !position(report.Y)) {
		return errors.New("无效设置滚动位置")
	}
	return nil
}

func position(v float32) bool { return v >= 0 && !math.IsInf(float64(v), 0) }

// Order is the command that a control of the window asks for.
type Order struct {
	Command   string // "" cancels the program that is being tried
	Arguments any
	Continues bool // later controls of the same drawing still count
}

// Fits reports why a control is not one of the form that is edited. The form
// may have changed since it was drawn, but only by the controls before it,
// which leave it at the expected token.
func (c *Engine) Fits(h Host, frame settingsview.Snapshot, expected string, action settingsui.Action) error {
	v := frame.Values()
	if action.Scene != v.Scene || action.Token != v.FormToken || c.Scene(h) != v.Scene || c.Token(h) != expected {
		return errors.New("设置草稿已变化，请重新查询")
	}
	return nil
}

// Order reads one control that Fits. Updates is the state of the check that was
// drawn.
func (c *Engine) Order(frame settingsview.Snapshot, updates, expected string, action settingsui.Action) (Order, error) {
	named := func(command, name, value string) Order {
		args := map[string]string{}
		if value != "" {
			args[name] = value
		}
		return Order{Command: command, Arguments: args}
	}
	var o Order
	switch action.Kind {
	case settingsui.Category:
		o = Order{Command: "settings.edit", Arguments: Edit{Category: action.Value, Token: expected}}
	case settingsui.Search:
		o = Order{Command: "settings.edit", Arguments: Edit{Query: &action.Value, Token: expected}}
	case settingsui.Reveal:
		o = Order{Command: "settings.edit", Arguments: Edit{Reveal: action.Value, Token: expected}}
	case settingsui.Edit:
		o = Order{Command: "settings.edit", Arguments: Edit{Fields: []Field{{Name: action.Name, Value: action.Value}}, Token: expected}, Continues: true}
	case settingsui.Apply:
		o = named("settings.apply", "", "")
	case settingsui.Close:
		o = named("panel.close", "panel", "settings")
	case settingsui.Updates:
		o = named("app.updates", "", "")
	case settingsui.CheckUpdates:
		if action.Source != "button" || updates == "" || frame.Values().UpdateCheckReason != "" {
			return o, errors.New("更新状态已变化，请重新查询")
		}
		o = named("updates.check", "projectionToken", updates)
	case settingsui.Diagnostics:
		o = named("diagnostics.open", "", "")
	case settingsui.EditTheme:
		o = named("theme.editor", "target", action.Value)
	case settingsui.UsageReport:
		o = named("automation.report", "kind", action.Value)
	case settingsui.UsageCopy:
		o = named("clipboard.copy", "kind", "cli-usage")
	case settingsui.AgentCopy:
		o = named("clipboard.copy", "kind", "cli-ai")
	case settingsui.AutomationCopy:
		o = named("clipboard.copy", "kind", "cli-connection")
	case settingsui.ProbeGit:
		// What was typed in the same drawing has already reached the form.
		o = Order{Command: "git.probe", Arguments: map[string]string{"executable": c.State.form.GitExecutable}}
	case settingsui.CancelGit:
		return Order{}, nil
	default:
		return o, errors.New("未知设置语义事件")
	}
	if !slices.Contains([]string{"button", "menu", "internal"}, action.Source) && !(action.Source == "shortcut" && action.Kind == settingsui.Reveal) {
		return o, errors.New("未知设置事件来源")
	}
	return o, nil
}

type CLIObservation struct {
	Path, Instance, Problem       string
	Running, Recording, Listening bool
	Calls, Notes                  int
}

func (o CLIObservation) Describe(status, text func(string) string, visible func() bool, preview func() string) CLI {
	v := CLI{Path: o.Path, Instance: o.Instance, Status: status("已停用")}
	if o.Problem != "" {
		v.Status = o.Problem
	} else if o.Running {
		v.Status = status("已启动")
	}
	if o.Recording || o.Listening {
		v.Usage = fmt.Sprintf(text("调用 %d 条 · 反馈 %d 条"), o.Calls, o.Notes)
		if visible() {
			v.Report = preview()
		}
	}
	return v
}
