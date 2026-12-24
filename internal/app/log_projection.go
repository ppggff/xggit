package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"sort"
	"strings"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/diagnostic"
	"xggit/internal/logview"
	"xggit/internal/readingcontrol"
)

type logFrame struct {
	model                     logview.Snapshot
	run                       string
	store                     *diagnostic.Store
	consoleEpoch, detailEpoch uint64
	reader                    *readingcontrol.Text
	readerArgs                cmdexec.Args
}

func (a *App) logProjection(c *ui.Context) logFrame {
	d := &a.diagnostic
	t := func(key string) string { return localize(c.Locale(), key) }
	f := logFrame{run: a.commandRun(), store: diagnostic.Default, consoleEpoch: d.consoleEpoch, detailEpoch: d.detailEpoch}
	state := a.diagnosticConsoleState()
	native := a.diagnosticConsoleReadingValue()
	v := logview.Values{NoRowHover: a.prefs.noListHover("diagnostics"), Scene: fmt.Sprintf("%s:log:%d:%s", f.run, d.consoleEpoch, cmdkernel.Key(fmt.Sprintf("%p", f.store))), Token: a.diagnosticConsoleToken(), Open: d.open, Query: d.query, QueryLifetime: a.textLifetime("diagnostic/query"), FromOperations: d.fromOperations, Follow: state.Follow, Following: native.Position.Following, ReadBusy: d.job.Busy, ExportBusy: a.exportJob.Busy, ConsoleVersion: d.readingVersion, FollowEpoch: d.followEpoch, ListPosition: native.Position, ListAnchor: d.restoreAnchor, RestorePending: d.restoreAnchor != ""}
	v.Style = logview.Style{MenuDecorated: widgetDecorated(c, "action.border", a), InputDecorated: widgetDecorated(c, "input.border", a), MenuBorder: paletteWidget(c, "action.border", a), InputBorder: paletteWidget(c, "input.border", a)}
	if d.actionID != "" || d.taskID != 0 {
		v.Association = t("正在查看此操作的关联诊断")
		if d.taskID != 0 {
			v.Association = fmt.Sprintf("#%d @%s", d.taskID, shortRun(d.taskRun))
		}
	}
	var filters []logview.FilterField
	add := func(name, value, label, accessible string, width float32, grow bool, choices []logview.Choice) {
		filters = append(filters, logview.FilterField{Name: name, Value: value, Label: label, Accessible: t(accessible), Width: width, Grow: grow, Choices: choices})
	}
	choices := func(values, labels []string) []logview.Choice {
		out := make([]logview.Choice, len(values))
		for i, value := range values {
			out[i] = logview.Choice{Value: value, Label: t(labels[i])}
		}
		return out
	}
	sources := choices([]string{"current", "previous", "all"}, []string{"本次运行", "上次运行", "全部运行"})
	sourceLabel := sources[0].Label
	for _, choice := range sources {
		if choice.Value == state.Source {
			sourceLabel = choice.Label
		}
	}
	add("source", state.Source, sourceLabel, "日志运行范围", 110, false, sources)
	repositories := []logview.Choice{{Value: "", Label: t("全部仓库")}}
	seen := map[string]bool{}
	operations := []string{}
	for _, entry := range d.entries {
		key := diagnosticRepoKey(entry)
		if !seen["repo:"+key] {
			seen["repo:"+key] = true
			repositories = append(repositories, logview.Choice{Value: key, Label: key})
		}
		if entry.Kind == "app" && !seen["operation:"+entry.Operation] {
			seen["operation:"+entry.Operation] = true
			operations = append(operations, entry.Operation)
		}
	}
	repository := d.repository
	if repository == "" {
		repository = t("全部仓库")
	}
	add("repository", d.repository, repository, "日志仓库", 0, true, repositories)
	kinds := choices([]string{"all", "app", "git"}, []string{"全部类型", "应用任务", "Git 调用"})
	label := kinds[0].Label
	for _, choice := range kinds {
		if choice.Value == state.Kind {
			label = choice.Label
		}
	}
	add("kind", state.Kind, label, "日志类型", 104, false, kinds)
	sort.Strings(operations)
	ops := []logview.Choice{{Value: "", Label: t("全部任务")}}
	for _, name := range operations {
		ops = append(ops, logview.Choice{Value: name, Label: name})
	}
	operation := d.operation
	if operation == "" {
		operation = t("全部任务")
	}
	add("operation", d.operation, operation, "日志任务", 170, false, ops)
	results := choices([]string{"all", "abnormal", "running"}, []string{"全部结果", "仅异常", "正在运行"})
	label = results[0].Label
	for _, choice := range results {
		if choice.Value == state.Result {
			label = choice.Label
		}
	}
	add("result", state.Result, label, "日志结果", 100, false, results)
	levels := choices([]string{"all", "INFO", "WARN", "ERROR"}, []string{"全部级别", "INFO", "WARN", "ERROR"})
	label = levels[0].Label
	for _, choice := range levels {
		if choice.Value == state.Level {
			label = choice.Label
		}
	}
	add("level", state.Level, label, "显示级别", 100, false, levels)
	v.Filtered = v.Query != "" || v.Association != "" || d.repository != "" || d.operation != "" || state.Source != "current" || state.Level != "all" || state.Result != "all" || state.Kind != "all"
	entries := a.filteredDiagnostics()
	cfg := diagnostic.Default.Config()
	status := diagnostic.Default.Status()
	v.Status = fmt.Sprintf(t("快照 %s · %d 条 · 采集 %s · 磁盘最多 %d MiB"), d.captured.Format("15:04:05"), len(entries), strings.ToUpper(cfg.Level), cfg.FileMiB*cfg.Files)
	if d.job.Busy {
		v.Status = t("正在读取诊断日志…")
	}
	if !cfg.Save {
		v.Status += " · " + t("未保存到磁盘")
	} else if status.Failure == "storage-in-use" {
		v.Warning = t("日志目录由其他实例使用；本实例仅保留内存记录")
	} else if !status.Enabled {
		v.Warning = t("日志写盘不可用，保留内存记录")
	}
	if status.Dropped > 0 {
		v.Status += fmt.Sprintf(t(" · 繁忙丢弃 %d 条记录"), status.Dropped)
	}
	if d.failure != "" {
		v.Status += " · " + t("部分磁盘日志读取失败")
	}
	rows := []logview.Row{}
	for _, row := range a.diagnosticRows() {
		e := row.entry
		title := e.Operation
		if e.Kind == "app" {
			title = actionTaskLabel(e.Operation, c.Locale())
		}
		title = strings.Repeat("  ", row.depth) + title
		tip := ""
		if e.Result == "interrupted" {
			tip = t("未观察到任务完成，最终结果未知")
		}
		rows = append(rows, logview.Row{StatusTip: tip, Key: diagnosticKey(e), Label: fmt.Sprintf("#%d %s · %s", e.ID, e.Operation, diagnosticStatus(e, c.Locale())), Time: e.Started.Local().Format("15:04:05.000"), Level: diagnostic.Level(e), ID: fmt.Sprintf("#%d", e.ID), Title: title, Repository: diagnosticRepoKey(e), Duration: diagnosticDuration(e, d.captured), Status: diagnosticStatus(e, c.Locale()), Task: e.Kind == "app", Color: diagnosticColor(c, e)})
	}
	detail := logview.Detail{Scene: fmt.Sprintf("%s:detail:%d:%s", v.Scene, d.detailEpoch, diagnosticKey(d.detail)), Token: v.Token, Key: diagnosticKey(d.detail), Section: diagnosticSectionID(d.detailSection), Open: d.detailOpen, Loaded: d.detailLoaded, HasOutput: d.detail.Detail != nil, Wrap: d.detailWrap, ExportBusy: a.exportJob.Busy, Level: diagnostic.Level(d.detail), Color: diagnosticColor(c, d.detail), ReaderVersion: d.readerVersion, BodyFocusSerial: d.bodyFocusSerial, Reveal: d.readerReveal}
	e := d.detail
	detail.Summary = fmt.Sprintf("#%d @%s · %s · %s · %s", e.ID, shortRun(e.Run), e.Operation, diagnosticDuration(e, time.Now()), diagnosticStatus(e, c.Locale()))
	detail.Note = a.diagnosticNote(c.Locale())
	if e.Result == "interrupted" {
		detail.Summary += " · " + t("未观察到任务完成，最终结果未知")
	}
	if !d.detailLoaded && e.Detail == nil {
		detail.Note = t("记录尚未加载或已不再保留")
	}
	var body logview.Body
	if d.detailOpen && !d.detailLoaded {
		saved := d.detailReading[diagnosticSectionKey(d.detailSection)]
		body.Reading = *cloneCommandReading(&saved)
		body.Theme = *a.customCodeTheme(c)
		detail.ReaderToken = fmt.Sprintf("unloaded:%s:%d", detail.Key, d.detailEpoch)
	}
	if d.detailOpen && d.detailLoaded {
		ed := a.diagnosticText()
		f.reader = ed
		body.Text = ed.String()
		body.Reading = a.diagnosticBodyReadingValue(diagnosticSectionKey(d.detailSection))
		body.Theme = *a.customCodeTheme(c)
		if m, err := a.readerMount(cmdexec.Args{Scope: "diagnostic", Target: "source"}); err == nil {
			detail.ReaderToken, detail.ReaderSource = m.identity, m.args.Source
			f.readerArgs = m.args
			f.readerArgs.ProjectionToken = m.identity
			binding := readerBinding{args: m.args}
			detail.FindKey, detail.GoToKey = binding.fieldKey("find"), binding.fieldKey("goto")
			if a.readerFocus.Token == m.identity {
				detail.FocusSerial, detail.FocusKind = a.readerFocus.Serial, a.readerFocus.Kind
			}
		} else {
			detail.ReaderToken = fmt.Sprintf("unloaded:%s:%d", detail.Key, d.detailEpoch)
		}
	}
	detail.EmptyBody = body.Text == "" && !body.Reading.FindOpen && !body.Reading.GoToOpen && detail.FocusSerial == 0
	icons := []logview.Icon{}
	for _, name := range []string{"code", "refresh", "copy", "settings", "close", "search", "up", "down"} {
		color := paletteIcon(c, name, a)
		if widgetDecorated(c, "icon", a) {
			color = paletteWidget(c, "icon", a)
		}
		icons = append(icons, logview.Icon{Name: name, Image: appIcons[name], Color: color})
	}
	labels := map[string]string{}
	for _, key := range []string{"诊断控制台", "命令与状态", "更新诊断快照", "复制诊断", "导出", "当前筛选快照", "完整诊断包", "清理", "清理过期日志", "清空所有日志", "关闭", "日志设置", "搜索任务、仓库或结果…", "搜索诊断日志", "清除日志搜索", "跟随最新", "返回操作历史", "暂无匹配日志", "暂无日志", "清除全部日志条件", "筛选", "筛选 · %d", "%d 项条件", "移除筛选条件：", "导出前请检查记录中的路径、参数和正文。", "时间", "级别", "类型", "任务", "任务 / Git 调用", "仓库", "耗时", "结果", "日志表头分隔线", "Git 读取日志", "Git 命令与输出", "复制记录", "复制分区", "复制整条记录", "导出此记录 JSON", "导出当前分区原始内容", "关闭命令详情", "命令", "自动换行", "搜索输出", "复制当前分区", "命令输出内容", "正则无效", "正则无效 · 缺少 ]", "没有匹配", "查找文本", "关闭文件内查找", "区分大小写", "全词匹配", "正则表达式", "仅选中范围", "上一个匹配", "下一个匹配", "当前 %d 行 · %d 列   共 %d 行", "请输入有效位置（1–%d 行）", "跳转到行", "关闭文件跳行"} {
		labels[key] = t(key)
	}
	f.model = logview.New(v, detail, body, rows, filters, icons, labels)
	return f
}
