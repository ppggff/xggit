package app

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"xggit/internal/gitread"
	"xggit/internal/settingsview"
	"xggit/internal/updatecheck"

	"github.com/egoist/mygo/ui"
)

type settingsFrame struct {
	model            settingsview.Snapshot
	gitCancel        *UICommandRequest
	gitIdentity      string
	updateCheckToken string
}

func updateCheckDescription(last updatecheck.Summary, t func(string) string) string {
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

func (a *App) settingsScene() string {
	return fmt.Sprintf("%s:settings:%d", a.commandRun(), a.settingsSession)
}
func (a *App) settingsReadingValue() settingsview.Reading {
	value := a.settingsScroll
	if scene, reading, ok := a.settingsUI.Reading(); ok && scene == a.settingsReadingScene && reading.Version == value.Version {
		value.X, value.Y = reading.X, reading.Y
	}
	return value
}
func (a *App) settingsProjection(c *ui.Context) settingsFrame {
	d := a.settingsDraft
	t := func(key string) string { return localize(c.Locale(), key) }
	v := settingsview.Values{NoResultHover: a.prefs.noListHover("settings-results"), Category: settingsview.NormalizeCategory(a.settingsCategory), Scene: a.settingsScene(), FormToken: a.settingsFormState().Token, Session: a.settingsSession, Open: a.settings, SampleFont: d.Font, SampleSize: d.FontSize, Reading: a.settingsReadingValue(), NumbersValid: true}
	v.CLIInstance, _ = a.cliInstance()
	v.CLIPath = cliPath()
	v.CLIStatus = a.tr("已停用")
	if a.automation.err != "" {
		v.CLIStatus = a.automation.err
	} else if a.automation.server != nil {
		v.CLIStatus = a.tr("已启动")
	}
	active, count := a.automation.server.UsageState()
	feedbackOn, n := a.automation.server.FeedbackState()
	if active || feedbackOn {
		v.CLIUsageStatus = fmt.Sprintf(t("调用 %d 条 · 反馈 %d 条"), count, n)
		if a.cliReportVisible() {
			v.CLIReport = a.cliReportPreview()
		}
	}
	v.CLIHint = a.tr("允许本机程序读取已登记仓库（含 SSH）、控制窗口并发表讨论。")
	navigation := a.activeSettingsNavigation()
	v.SearchQuery, v.RevealedField, v.RevealVersion = navigation.query, navigation.reveal, navigation.revealVersion
	_, v.AutoLimitValid = parseAutoLimit(d.autoLimitText, c.Locale())
	style := &v.Style
	style.MenuDecorated, style.InputDecorated, style.PrimaryDecorated = widgetDecorated(c, "action.border", a), widgetDecorated(c, "input.border", a), widgetDecorated(c, "primary", a)
	style.MenuBorder, style.InputBorder = paletteWidget(c, "action.border", a), paletteWidget(c, "input.border", a)
	style.Primary, style.PrimaryHover, style.PrimaryPressed, style.PrimaryText = paletteWidget(c, "primary.background", a), paletteWidget(c, "primary.hover", a), paletteWidget(c, "primary.pressed", a), paletteWidget(c, "primary.text", a)
	fields := []settingsview.Field{}
	choice := func(value, label string) settingsview.Choice { return settingsview.Choice{Value: value, Label: label} }
	add := func(name, label, value, caption string, kind settingsview.Kind) int {
		fields = append(fields, settingsview.Field{Name: name, Label: t(label), Value: value, Caption: t(caption), Kind: kind})
		return len(fields) - 1
	}
	text := func(name, label, key, value, caption string) int {
		i := add(name, label, value, caption, settingsview.Text)
		fields[i].InputKey = key
		fields[i].Lifetime = a.textLifetime(key)
		return i
	}
	toggle := func(name, label, caption string, value bool) int {
		return add(name, label, strconv.FormatBool(value), caption, settingsview.Toggle)
	}
	menu := func(name, label, value, caption string, options []settingsview.Choice, fill bool) int {
		i := add(name, label, value, caption, settingsview.Menu)
		fields[i].Options, fields[i].Fill = options, fill
		return i
	}
	number := func(name, label string) {
		key, value, lo, hi, _ := a.settingsNumberSpec(name, d)
		state := settingsNumberDefault(value, lo, hi)
		if n := a.numberDrafts[key]; n != nil {
			state = *n
		}
		if state.Initialized && !state.Valid {
			v.NumbersValid = false
		}
		i := add(name, label, "", label, settingsview.Number)
		fields[i].InputKey = "settings/" + name
		fields[i].Lifetime = a.textLifetime(fields[i].InputKey)
		fields[i].Invalid = state.Initialized && !state.Valid
		if fields[i].Invalid {
			fields[i].Tooltip = fmt.Sprintf(t("请输入 %g 到 %g 之间的数字"), lo, hi)
		}
		fields[i].NumberKey = key
		fields[i].NumberValue, fields[i].Low, fields[i].High, fields[i].NumberState = value, lo, hi, state
	}
	i := add("language", "语言 / Language", d.Language, "", settingsview.Segmented)
	fields[i].Header = t("界面外观")
	fields[i].Options = []settingsview.Choice{choice("zh-Hans", "简体中文"), choice("en", "English")}
	i = add("theme", "主题", d.Theme, themeLabel(d.Theme), settingsview.Theme)
	for _, theme := range a.themeSummaries(c.Locale()) {
		fields[i].Options = append(fields[i].Options, choice(theme.ID, theme.Name))
		if d.Theme == theme.ID {
			fields[i].Caption = theme.Name
		}
	}
	enabled, motion, slots := a.prefs.AutomationEnabled, !a.prefs.ActivityMotionDisabled, a.prefs.ToolbarSlots
	if d.AutomationEnabled != nil {
		enabled = *d.AutomationEnabled
	}

	if d.ActivityMotion != nil {
		motion = *d.ActivityMotion
	}
	if d.ToolbarSlots != nil {
		slots = *d.ToolbarSlots
	}
	toggle("automationEnabled", "本机 CLI 连接", "启用 xggitctl", enabled)
	recording := a.prefs.CLIUsageRecording
	if d.CLIUsageRecording != nil {
		recording = *d.CLIUsageRecording
	}
	toggle("cliUsageRecording", "使用记录", "记录 xggitctl 调用", recording)
	feedback := a.prefs.CLIFeedback
	if d.CLIFeedback != nil {
		feedback = *d.CLIFeedback
	}
	toggle("cliFeedback", "主动反馈", "接收 AI 主动反馈", feedback)

	toggle("activityMotion", "活动光点动画", "启用动画", motion)
	options := []settingsview.Choice{}
	for n := 0; n <= 5; n++ {
		options = append(options, choice(fmt.Sprint(n), fmt.Sprint(n)))
	}
	menu("toolbarSlots", "标题栏快捷入口数", fmt.Sprint(slots), fmt.Sprint(slots), options, false)
	autoUpdateChecks := !a.prefs.AutoUpdateChecksDisabled
	if d.AutoUpdateChecks != nil {
		autoUpdateChecks = *d.AutoUpdateChecks
	}
	i = toggle("autoUpdateChecks", "检查方式", "自动检查更新", autoUpdateChecks)
	fields[i].Header = t("更新检查")
	interval := d.AutoUpdateCheckIntervalHours
	if interval == 0 {
		interval = a.prefs.AutoUpdateCheckIntervalHours
	}
	interval = updatecheck.Hours(interval)
	intervalLabel := func(hours int) string {
		if hours == 1 {
			return t("1 小时")
		}
		if hours == 168 {
			return t("7 天")
		}
		return fmt.Sprintf(t("%d 小时"), hours)
	}
	supported := updatecheck.Intervals()
	intervals := make([]settingsview.Choice, 0, len(supported))
	for _, hours := range supported {
		intervals = append(intervals, choice(strconv.Itoa(hours), intervalLabel(hours)))
	}
	menu("autoUpdateCheckIntervalHours", "自动检查更新间隔", strconv.Itoa(interval), intervalLabel(interval), intervals, false)
	checkCommand, _ := findCommand("updates.check")
	v.UpdateResult = updateCheckDescription(a.updates.LatestCheck(), t)
	v.UpdateCheckLabel = t("立即检查")
	v.UpdateCheckReason = a.commandDisabled(checkCommand)
	if a.updates.Task().Busy && !a.updates.State.Installing() {
		v.UpdateCheckLabel = t("正在检查更新…")
	}
	for _, option := range listHoverOptions {
		i := toggle(option.field, "", option.label, !slices.Contains(d.ListHoverDisabled, option.list))
		fields[i].Standalone = true
	}
	hover := normalizeHoverModifier(d.HoverModifier)
	options = []settingsview.Choice{choice("always", t("直接显示")), choice("shift", t("按住 Shift")), choice("alt", t("按住 Option / Alt"))}
	label := ""
	for _, o := range options {
		if o.Value == hover {
			label = o.Label
		}
	}
	i = menu("hoverModifier", "提交悬停预览", hover, label, options, false)
	fields[i].Header = t("提交与分支")
	fields[len(fields)-1].Tooltip = t("普通按钮和完整文本提示直接显示；此设置仅控制提交与引用的丰富预览")
	for _, f := range d.avatars().Fields(t) {
		if f.InputKey != "" {
			f.Lifetime = a.textLifetime(f.InputKey)
		}
		fields = append(fields, f)
	}
	number("hashLength", "短 hash 长度")
	number("graphLaneSpacing", "分支图横向间距")
	options = nil
	label = fmt.Sprint(d.HistoryBatch)
	for _, n := range []int{100, 200, 500, 1000, 0} {
		text := fmt.Sprint(n)
		if n == 0 {
			text = t("全部")
		}
		options = append(options, choice(fmt.Sprint(n), text))
		if n == d.HistoryBatch {
			label = text
		}
	}
	menu("historyBatch", "每批加载提交数", fmt.Sprint(d.HistoryBatch), label, options, true)
	i = text("autoHistoryLimit", "自动加载全部的上限", "settings/auto-limit", d.autoLimitText, "自动加载提交上限")
	fields[i].Kind = settingsview.AutoLimit
	fields[i].Selected = autoLimitText(d.AutoHistoryLimit, c.Locale())
	fields[i].Invalid = !v.AutoLimitValid
	fields[i].Tooltip = t("当前筛选结果不超过此数量时自动加载全部；超过时按每批数量读取")
	for _, n := range []int{0, 10000, 50000, 100000, 500000, -1} {
		fields[i].Options = append(fields[i].Options, choice(autoLimitText(n, c.Locale()), autoLimitText(n, c.Locale())))
	}
	i = text("font", "代码字体", "settings/font", d.Font, "代码字体")
	fields[i].Header = t("字体与排版")
	number("fontSize", "字号")
	fontSizes := []settingsview.Choice{choice("0", t("默认字号"))}
	for size := 9; size <= 30; size++ {
		fontSizes = append(fontSizes, choice(strconv.Itoa(size), fmt.Sprintf(t("%d 点"), size)))
	}
	for _, region := range interfaceFontRegions {
		key := "typeface." + region.key
		label, value := t(region.label), d.Typefaces[region.key]
		familyKey := key + ".family"
		at := text(familyKey, fmt.Sprintf(t("%s字体"), label), "settings/"+familyKey, value.Family, fmt.Sprintf(t("%s字体"), label))
		fields[at].Placeholder = t("默认字体")
		fields[at].Region = label
		sizeLabel := t("默认字号")
		if value.Size != 0 {
			sizeLabel = fmt.Sprintf(t("%d 点"), value.Size)
		}
		sizeFieldLabel := fmt.Sprintf(t("%s字号"), label)
		at = menu(key+".size", sizeFieldLabel, strconv.Itoa(value.Size), sizeLabel, fontSizes, false)
		fields[at].AccessibleLabel = sizeFieldLabel + " · " + sizeLabel
	}
	number("tabWidth", "Tab 宽度")
	options = nil
	for _, value := range diffContextChoices {
		options = append(options, choice(value, diffContextLabel(c, value)))
	}
	context := defaultDiffContext(d.DiffContext)
	i = menu("diffContext", "新页 Diff 上下文", context, diffContextLabel(c, context), options, false)
	fields[i].Header = t("差异显示")
	toggle("showWhitespace", "不可见字符", "新页显示", d.ShowWhitespace)
	i = add("columns", "新页 Diff", fmt.Sprint(2-d.Layout), "", settingsview.Segmented)
	fields[i].Options = []settingsview.Choice{choice("2", t("双栏")), choice("1", t("单栏"))}
	i = add("diffMarkerPosition", "Diff 增删标记位置", normalizedDiffMarkerPosition(d.DiffMarkerPosition), "", settingsview.Segmented)
	fields[i].Options = []settingsview.Choice{choice(diffMarkerFixed, t("固定栏")), choice(diffMarkerNative, t("原生行首"))}
	i = toggle("diffWrap", "", "新页 Diff 自动换行", d.Wrap)
	fields[i].Header = t("自动换行")
	toggle("sourceWrap", "", "新页源码自动换行", sourceWrapValue(d.Wrap, d.SourceWrap))
	toggle("blameWrap", "", "Blame 自动换行", d.BlameWrap)
	toggle("searchContextWrap", "", "搜索上下文自动换行", d.SearchContextWrap)
	toggle("markdownCodeWrap", "", "Markdown 代码块自动换行", d.MarkdownCodeWrap)
	toggle("commandOutputWrap", "", "命令结果自动换行", d.CommandOutputWrap)
	i = text("gitExecutable", "可执行文件", "settings/git-executable", d.GitExecutable, "Git 可执行文件")
	fields[i].Header = t("本地 Git")
	fields[i].Placeholder = t("默认：PATH 中的 git")
	i = toggle("recordOperations", "", "记录操作历史", d.RecordOperations)
	fields[i].Standalone = true
	options = nil
	for _, level := range []string{"off", "error", "warn", "info", "debug"} {
		options = append(options, choice(level, strings.ToUpper(level)))
	}
	i = menu("logLevel", "日志级别", d.Diagnostics.Level, strings.ToUpper(d.Diagnostics.Level), options, true)
	fields[i].Header = t("诊断日志")
	toggle("logSave", "", "保存日志到磁盘", d.Diagnostics.Save)
	i = toggle("logCaptureGit", "", "记录 Git 命令和输出", d.Diagnostics.CaptureGit)
	fields[i].Disabled = d.Diagnostics.Level != "debug"
	fields[i].Tooltip = t("仅 Debug 生效；可能包含路径、搜索词、作者和文件内容，不记录环境变量")
	options = nil
	for _, n := range []int{1, 2, 4, 8} {
		options = append(options, choice(fmt.Sprint(n), fmt.Sprintf("%d MiB", n)))
	}
	menu("logFileMiB", "单文件大小", fmt.Sprint(d.Diagnostics.FileMiB), fmt.Sprintf("%d MiB", d.Diagnostics.FileMiB), options, true)
	number("logFiles", "保留文件数")
	options = nil
	label = fmt.Sprint(d.Diagnostics.Days)
	for _, n := range []int{1, 3, 7, 14, 30, 90, 0} {
		text := fmt.Sprint(n)
		if n == 0 {
			text = t("不限天数")
		}
		options = append(options, choice(fmt.Sprint(n), text))
		if n == d.Diagnostics.Days {
			label = text
		}
	}
	menu("logDays", "保留天数", fmt.Sprint(d.Diagnostics.Days), label, options, true)
	options = nil
	for _, n := range []int{8, 32, 64, 128, 256, 1024} {
		o := choice(fmt.Sprint(n), fmt.Sprintf("%d KiB", n))
		o.Disabled = n > d.Diagnostics.FileMiB*128
		options = append(options, o)
	}
	i = menu("logOutputKiB", "单次输出上限", fmt.Sprint(d.Diagnostics.OutputKiB), fmt.Sprintf("%d KiB", d.Diagnostics.OutputKiB), options, true)
	fields[i].Tooltip = fmt.Sprintf(t("每个输入/输出流实际上限 %d KiB；也受轮转大小限制，截断会明确标记"), d.Diagnostics.OutputBytes()>>10)
	normalized, pathError := gitread.NormalizeExecutable(d.GitExecutable)
	matches := pathError == nil && normalized == a.git.candidate
	probeVisible := a.git.probe != nil && !a.git.job.Busy && matches
	v.Git.Busy, v.Git.SettingsBusy = a.git.job.Busy, a.git.job.Busy && a.git.mode == "settings"
	v.Git.ProbeDisabled = a.git.job.Busy || pathError != nil
	if pathError != nil {
		v.Git.Error = a.tr(pathError.Error())
	}
	if a.git.active != nil && a.git.active.Executable == a.prefs.GitExecutable && (!probeVisible || a.git.probe.Executable != a.git.active.Executable) {
		v.Git.Current = fmt.Sprintf(t("当前：%s"), a.git.active.Version)
		v.Git.CurrentPath = a.git.active.Path
	}
	if probeVisible {
		v.Git.Probe = a.git.probe.Path + " · " + a.git.probe.Version
	}
	if a.git.job.Err != "" && matches {
		v.Git.Failure = t("Git 探测失败，当前配置未更改")
		if a.git.probe != nil {
			v.Git.Failure = t("设置保存失败，当前配置未更改")
		}
		v.Git.FailureDetail = a.git.job.Err
	}
	v.Git.JobError, v.Git.JobErrorDetail = jobErrorFor(c, &a.git.job), a.git.job.Err
	f := settingsFrame{updateCheckToken: a.updates.Token(a.commandRun())}
	for _, task := range a.activityJobs() {
		if task.Name == "git-configuration" {
			f.gitCancel, f.gitIdentity = task.Cancel, task.Identity
			break
		}
	}
	if f.gitCancel != nil {
		v.Git.CancelKey = f.gitIdentity
	}
	v.SaveDisabled = !v.AutoLimitValid || !d.avatars().DirectoryValid() || !v.NumbersValid || a.git.job.Busy || pathError != nil
	invalidCount := 0
	for i, field := range fields {
		if field.Name == "gitExecutable" && pathError != nil {
			fields[i].Invalid = true
		}
		if !fields[i].Invalid {
			continue
		}
		invalidCount++
		if v.InvalidField != "" {
			continue
		}
		v.InvalidField = field.Name
		for _, category := range settingsview.Categories() {
			if settingsview.FieldCategory(field.Name) == category.Value {
				v.ValidationMessage = t(category.Label) + " › " + field.Label
				break
			}
		}
	}
	if invalidCount > 0 {
		v.ValidationMessage = t("请检查") + "  " + v.ValidationMessage
		if invalidCount > 1 {
			v.ValidationMessage += fmt.Sprintf(t("（共 %d 项）"), invalidCount)
		}
	}
	labels := map[string]string{}
	for _, category := range settingsview.Categories() {
		labels[category.Label] = t(category.Label)
		if category.Tooltip != "" {
			labels[category.Tooltip] = t(category.Tooltip)
		}
	}

	for _, key := range []string{"全部分类", "阅读列表", "导航与查找", "管理面板", "关闭", "代码预览", "切换分类不会保存或丢弃修改", "设置分类", "设置", "版本与更新", "复制给 AI", "复制使用报告", "查看报告", "收起报告", "清空记录", "本机内存保留最近 200 次调用摘要，主动反馈不限条数。分享前请检查反馈文字。关闭对应开关即清除，停用连接或退出全部清空。", "可在本机或通过 SSH 连接当前实例。", "复制状态命令", "实例 ID", "编辑主题", "加载上限预设", "探测版本", "读取中…", "取消", "诊断控制台", "保存", "阅读设置选项", "搜索设置项", "清除设置搜索", "没有匹配的设置项", "设置搜索结果", "请完成数字输入，并保持在允许范围内", "上限可填写 1–1000000000，或选择关闭/无限", "关闭保存不会立即删除旧日志；可在控制台清空。详细内容默认关闭，导出前请检查。", "func 示例() { return 42 }"} {
		labels[key] = t(key)
	}
	f.model = settingsview.New(v, fields, labels)
	return f
}
