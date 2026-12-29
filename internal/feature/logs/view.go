package logs

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"xggit/internal/gitread"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/diagnostic"
	"xggit/internal/logui"
	"xggit/internal/logview"
	"xggit/internal/readingcontrol"
)

// Frame is what the application adds to draw the console.
type Frame struct {
	Locale string
	Text   func(string) string
	Task   func(operation string) string // the name of a task for the user

	NoRowHover    bool
	QueryLifetime string
	Style         logview.Style
	Colors        Colors
	Icons         []logview.Icon
	Theme         editor.Theme
	Reader        Reader
}

// Colors are those of a record by what became of it.
type Colors struct{ Error, Warning, Running, Success, Other ui.Color }

func (c Colors) of(e diagnostic.Entry) ui.Color {
	switch diagnostic.Level(e) {
	case "ERROR":
		return c.Error
	case "WARN":
		return c.Warning
	}
	switch e.Result {
	case "running":
		return c.Running
	case "ok":
		return c.Success
	}
	return c.Other
}

// Reader is the shown text as the reader of the application knows it. Without a
// token there is none.
type Reader struct {
	Token, Source    string
	FindKey, GoToKey string // of the input fields
	FocusKind        string
	FocusSerial      uint64
}

// Action is the command behind a control. More controls of the same frame may
// follow one that Continues.
type Action struct {
	Command   string
	Arguments json.RawMessage
	Continues bool
}

// Panel is the console as one frame offers it. A control works only while the
// console is still the one it was drawn for.
type Panel struct {
	Model  logview.Snapshot
	run    string
	store  *diagnostic.Store
	epoch  uint64
	record uint64 // epoch of the opened record
	text   *readingcontrol.Text
	reader Reader

	token   string // of the console after the actions so far
	version uint64 // of the text after them
}

var labels = []string{"诊断控制台", "命令与状态", "更新诊断快照", "复制诊断", "导出", "当前筛选快照", "完整诊断包", "清理", "清理过期日志", "清空所有日志", "关闭", "日志设置", "搜索任务、仓库或结果…", "搜索诊断日志", "清除日志搜索", "跟随最新", "返回操作历史", "暂无匹配日志", "暂无日志", "清除全部日志条件", "筛选", "筛选 · %d", "%d 项条件", "移除筛选条件：", "导出前请检查记录中的路径、参数和正文。", "时间", "级别", "类型", "任务", "任务 / Git 调用", "仓库", "耗时", "结果", "日志表头分隔线", "Git 读取日志", "Git 命令与输出", "复制记录", "复制分区", "复制整条记录", "导出此记录 JSON", "导出当前分区原始内容", "关闭命令详情", "命令", "自动换行", "搜索输出", "复制当前分区", "命令输出内容", "正则无效", "正则无效 · 缺少 ]", "没有匹配", "查找文本", "关闭文件内查找", "区分大小写", "全词匹配", "正则表达式", "仅选中范围", "上一个匹配", "下一个匹配", "当前 %d 行 · %d 列   共 %d 行", "请输入有效位置（1–%d 行）", "跳转到行", "关闭文件跳行"}

// Panel describes the console and the opened record.
func (l *Engine) Panel(h Host, f Frame) Panel {
	c, store := l.Console(), h.Store()
	p := Panel{run: h.Run(), store: store, epoch: c.Epoch, record: c.Detail.Epoch, token: l.Token(h.Run()), version: l.State.bodyVersion}
	seen := l.reading()
	v := logview.Values{NoRowHover: f.NoRowHover, Scene: l.sceneName(h), Token: p.token, Open: c.Open, Query: c.Query, QueryLifetime: f.QueryLifetime, FromOperations: c.FromOperations, Follow: c.Follow, Following: seen.Position.Following, ReadBusy: l.task.Busy, ExportBusy: h.Exports().Busy, ConsoleVersion: l.State.version, FollowEpoch: c.FollowEpoch, ListPosition: seen.Position, ListAnchor: l.State.anchor, RestorePending: l.State.anchor != "", Style: f.Style}
	l.describe(h, f, &v)
	rows := []logview.Row{}
	for _, row := range l.rows() {
		rows = append(rows, l.line(f, row))
	}
	detail, body := l.describeRecord(f, &p, v)
	detail.ExportBusy = v.ExportBusy
	text := map[string]string{}
	for _, key := range labels {
		text[key] = f.Text(key)
	}
	p.Model = logview.New(v, detail, body, rows, l.filters(f), f.Icons, text)
	return p
}

func (l *Engine) sceneName(h Host) string {
	return fmt.Sprintf("%s:log:%d:%s", h.Run(), l.State.Session(), cmdkernel.Key(fmt.Sprintf("%p", h.Store())))
}

// describe says what the list shows and how the store is doing.
func (l *Engine) describe(h Host, f Frame, v *logview.Values) {
	c, t := l.Console(), f.Text
	if c.Action != "" || c.Task != "" {
		v.Association = t("正在查看此操作的关联诊断")
		if c.Task != "" {
			run, id := splitKey(c.Task)
			v.Association = fmt.Sprintf("#%d @%s", id, shortRun(run))
		}
	}
	v.Filtered = c.Query != "" || v.Association != "" || c.Repository != "" || c.Operation != "" || c.Source != "current" || c.Level != "all" || c.Result != "all" || c.Kind != "all"
	policy, store := h.Store().Config(), h.Store().Status()
	v.Status = fmt.Sprintf(t("快照 %s · %d 条 · 采集 %s · 磁盘最多 %d MiB"), l.content.captured.Format("15:04:05"), len(l.shown()), strings.ToUpper(policy.Level), policy.FileMiB*policy.Files)
	if l.task.Busy {
		v.Status = t("正在读取诊断日志…")
	}
	switch {
	case !policy.Save:
		v.Status += " · " + t("未保存到磁盘")
	case store.Failure == "storage-in-use":
		v.Warning = t("日志目录由其他实例使用；本实例仅保留内存记录")
	case !store.Enabled:
		v.Warning = t("日志写盘不可用，保留内存记录")
	}
	if store.Dropped > 0 {
		v.Status += fmt.Sprintf(t(" · 繁忙丢弃 %d 条记录"), store.Dropped)
	}
	if l.content.failure != "" {
		v.Status += " · " + t("部分磁盘日志读取失败")
	}
}

func (l *Engine) line(f Frame, row row) logview.Row {
	e, t := row.entry, f.Text
	title, tip := e.Operation, ""
	if e.Kind == "app" {
		title = f.Task(e.Operation)
	}
	if e.Result == "interrupted" {
		tip = t("未观察到任务完成，最终结果未知")
	}
	return logview.Row{StatusTip: tip, Key: Key(e), Label: fmt.Sprintf("#%d %s · %s", e.ID, e.Operation, status(e, t)), Time: e.Started.Local().Format("15:04:05.000"), Level: diagnostic.Level(e), ID: fmt.Sprintf("#%d", e.ID), Title: strings.Repeat("  ", row.depth) + title, Repository: repositoryKey(e), Duration: duration(e, l.content.captured), Status: status(e, t), Task: e.Kind == "app", Color: f.Colors.of(e)}
}

// filters are the fields above the list with the values that can be chosen.
func (l *Engine) filters(f Frame) []logview.FilterField {
	c, t := l.Console(), f.Text
	fields := []logview.FilterField{}
	add := func(name, value, label, accessible string, width float32, grow bool, choices []logview.Choice) {
		fields = append(fields, logview.FilterField{Name: name, Value: value, Label: label, Accessible: t(accessible), Width: width, Grow: grow, Choices: choices})
	}
	fixed := func(name, value, accessible string, width float32, choices ...logview.Choice) {
		label := t(choices[0].Label)
		for i := range choices {
			choices[i].Label = t(choices[i].Label)
			if choices[i].Value == value {
				label = choices[i].Label
			}
		}
		add(name, value, label, accessible, width, false, choices)
	}
	found := func(name, value, all, accessible string, width float32, grow bool, values []string) {
		choices := []logview.Choice{{Label: t(all)}}
		for _, v := range values {
			choices = append(choices, logview.Choice{Value: v, Label: v})
		}
		label := value
		if value == "" {
			label = t(all)
		}
		add(name, value, label, accessible, width, grow, choices)
	}
	repositories, operations := l.names()
	fixed("source", c.Source, "日志运行范围", 110, logview.Choice{Value: "current", Label: "本次运行"}, logview.Choice{Value: "previous", Label: "上次运行"}, logview.Choice{Value: "all", Label: "全部运行"})
	found("repository", c.Repository, "全部仓库", "日志仓库", 0, true, repositories)
	fixed("kind", c.Kind, "日志类型", 104, logview.Choice{Value: "all", Label: "全部类型"}, logview.Choice{Value: "app", Label: "应用任务"}, logview.Choice{Value: "git", Label: "Git 调用"})
	found("operation", c.Operation, "全部任务", "日志任务", 170, false, operations)
	fixed("result", c.Result, "日志结果", 100, logview.Choice{Value: "all", Label: "全部结果"}, logview.Choice{Value: "abnormal", Label: "仅异常"}, logview.Choice{Value: "running", Label: "正在运行"})
	fixed("level", c.Level, "显示级别", 100, logview.Choice{Value: "all", Label: "全部级别"}, logview.Choice{Value: "INFO", Label: "INFO"}, logview.Choice{Value: "WARN", Label: "WARN"}, logview.Choice{Value: "ERROR", Label: "ERROR"})
	return fields
}

// names are the repositories in the order they appear and the tasks by name.
func (l *Engine) names() (repositories, operations []string) {
	seen := map[[2]string]bool{}
	once := func(kind, name string) bool {
		known := seen[[2]string{kind, name}]
		seen[[2]string{kind, name}] = true
		return !known
	}
	for _, e := range l.content.entries {
		if key := repositoryKey(e); once("repository", key) {
			repositories = append(repositories, key)
		}
		if e.Kind == "app" && once("operation", e.Operation) {
			operations = append(operations, e.Operation)
		}
	}
	slices.Sort(operations)
	return repositories, operations
}

// describeRecord shows the opened record and the chosen section of its output.
func (l *Engine) describeRecord(f Frame, p *Panel, v logview.Values) (logview.Detail, logview.Body) {
	e, t, c := l.record.entry, f.Text, l.Console().Detail
	section := l.State.section()
	d := logview.Detail{Scene: fmt.Sprintf("%s:detail:%d:%s", v.Scene, c.Epoch, Key(e)), Token: v.Token, Key: Key(e), Section: section, Open: c.Open, Loaded: c.Loaded, HasOutput: e.Detail != nil, Wrap: c.Wrap, Level: diagnostic.Level(e), Color: f.Colors.of(e), ReaderVersion: l.State.bodyVersion, BodyFocusSerial: l.State.focused, Reveal: l.State.reveal}
	d.Summary = fmt.Sprintf("#%d @%s · %s · %s · %s", e.ID, shortRun(e.Run), e.Operation, duration(e, time.Now()), status(e, t))
	if e.Result == "interrupted" {
		d.Summary += " · " + t("未观察到任务完成，最终结果未知")
	}
	if d.Note = l.note(f.Locale, t); !c.Loaded {
		d.Note = t("记录尚未加载或已不再保留")
	}
	var body logview.Body
	if c.Open {
		body.Theme = f.Theme
		d.ReaderToken = fmt.Sprintf("unloaded:%s:%d", d.Key, c.Epoch)
		if c.Loaded {
			p.text = l.text()
			body.Text, body.Reading = p.text.String(), l.textReading(section)
			if r := f.Reader; r.Token != "" {
				p.reader = r
				d.ReaderToken, d.ReaderSource, d.FindKey, d.GoToKey = r.Token, r.Source, r.FindKey, r.GoToKey
				d.FocusSerial, d.FocusKind = r.FocusSerial, r.FocusKind
			}
		} else {
			body.Reading = l.State.reading(section)
		}
	}
	d.EmptyBody = body.Text == "" && !body.Reading.FindOpen && !body.Reading.GoToOpen && d.FocusSerial == 0
	return d, body
}

// Drawn says that the component draws this frame from now on.
func (l *Engine) Drawn(p Panel) { l.scene = p.Model.Values().Scene }

// Check refuses a report about a console, or a record, that is no longer shown.
func (l *Engine) Check(h Host, p Panel, record bool) error {
	if h.Closing() || h.Run() != p.run || h.Store() != p.store || l.State.Session() != p.epoch || l.Token(h.Run()) != p.token {
		return fmt.Errorf("日志控制台已变化")
	}
	if record && (l.State.console.Detail.Epoch != p.record || !l.State.DetailOpen() || l.State.bodyVersion != p.version) {
		return fmt.Errorf("日志详情已变化")
	}
	return nil
}

// Install keeps where the user has scrolled and selected.
func (l *Engine) Install(p Panel, report logui.Report, record bool) error {
	if report.HasReading {
		at := report.Reading.Position
		if record || report.Reading.Version != l.State.version || at.Row < 0 || at.Offset < 0 || math.IsNaN(at.Offset) || math.IsInf(at.Offset, 0) {
			return fmt.Errorf("无效日志列表阅读")
		}
		l.drawn = true
		l.State = l.State.withPosition(at, l.task.Busy)
	}
	if report.HasBody {
		d, section := p.Model.Detail(), l.State.section()
		if !record || p.text == nil || l.record.texts[section] != p.text || report.Body.Identity != d.ReaderToken || report.Body.Version != d.ReaderVersion {
			return fmt.Errorf("日志正文实例已变化")
		}
		l.mounted = mounted{identity: d.ReaderToken, section: section, record: l.State.console.Detail.Key, version: d.ReaderVersion}
		return l.installTextReading(report.Body)
	}
	return nil
}

// Next expects the controls that follow one that changed the console.
func (l *Engine) Next(h Host, p *Panel) { p.token, p.version = l.Token(h.Run()), l.State.bodyVersion }

// Resolve returns the command of a control that was used in this frame.
func (l *Engine) Resolve(h Host, p Panel, action logui.Action) (Action, error) {
	v, d := p.Model.Values(), p.Model.Detail()
	if action.Scene != v.Scene || action.Token != v.Token || l.Token(h.Run()) != p.token {
		return Action{}, fmt.Errorf("日志界面事件已失效")
	}
	command := func(id string, args controlInput) (Action, error) {
		args.ProjectionToken = p.token
		return Action{Command: id, Arguments: cmdexec.EncodeArgs(args)}, nil
	}
	record := func(message string) error {
		if action.DetailScene != d.Scene || l.State.console.Detail.Epoch != p.record {
			return fmt.Errorf("%s", message)
		}
		return nil
	}
	switch action.Kind {
	case logview.Filter:
		return l.resolveFilter(p, action.Name, action.Value)
	case logview.ClearAssociation:
		return raw("diagnostics.filter", map[string]any{"action": "", "task": "", "projectionToken": p.token}, false)
	case logview.ClearFilters:
		return command("diagnostics.filters.clear", controlInput{})
	case logview.Follow:
		return command("diagnostics.follow", controlInput{Enabled: cmdexec.Bool(action.Enabled)})
	case logview.Refresh:
		return command(refreshCommand, controlInput{})
	case logview.Close:
		return command(closeCommand, controlInput{})
	case logview.Clean:
		return command(cleanCommand, controlInput{Mode: action.Value})
	case logview.OpenCommands:
		return raw("commands.open", nil, false)
	case logview.OpenSettings:
		return raw("diagnostics.settings", nil, false)
	case logview.OpenOperations:
		return raw("diagnostics.operations", nil, false)
	case logview.Cancel:
		return raw(cancelCommand, nil, false)
	case logview.Copy, logview.Export:
		if action.Value == "record" || action.Value == "section" {
			if err := record("日志输出已变化"); err != nil {
				return Action{}, err
			}
		}
		id := copyCommand
		if action.Kind == logview.Export {
			id = exportCommand
		}
		return command(id, controlInput{Scope: action.Value})
	case logview.SelectRecord, logview.SelectTask:
		task := action.Kind == logview.SelectTask
		if !slices.ContainsFunc(p.Model.Rows(), func(r logview.Row) bool { return r.Key == action.Value && r.Task == task }) {
			return Action{}, fmt.Errorf("日志行已失效")
		}
		id := "diagnostics.select"
		if task {
			id = "diagnostics.task"
		}
		return command(id, controlInput{Target: action.Value})
	case logview.CloseDetail, logview.Section, logview.Wrap:
		if err := record("日志详情已变化"); err != nil {
			return Action{}, err
		}
		switch action.Kind {
		case logview.Section:
			return command("diagnostics.section", controlInput{Section: action.Value})
		case logview.Wrap:
			return command("diagnostics.wrap", controlInput{Enabled: cmdexec.Bool(action.Enabled)})
		}
		return command("diagnostics.detail.close", controlInput{})
	case logview.Reader:
		if record("") != nil || action.ReaderToken != d.ReaderToken || action.ReaderVersion != d.ReaderVersion || l.State.bodyVersion != p.version || p.reader.Token == "" {
			return Action{}, fmt.Errorf("日志阅读目标已变化")
		}
		return resolveReader(p, action.Reader)
	}
	return Action{}, fmt.Errorf("未知日志语义事件")
}

func raw(id string, args map[string]any, continues bool) (Action, error) {
	if args == nil {
		args = map[string]any{}
	}
	data, err := json.Marshal(args)
	return Action{Command: id, Arguments: data, Continues: continues}, err
}

func (l *Engine) resolveFilter(p Panel, field, value string) (Action, error) {
	if !slices.Contains([]string{"query", "source", "repository", "kind", "operation", "result", "level"}, field) {
		return Action{}, fmt.Errorf("未知日志筛选字段")
	}
	return raw("diagnostics.filter", map[string]any{field: value, "projectionToken": p.token}, true)
}

// resolveReader names the text, which the reader of the application searches.
func resolveReader(p Panel, v logui.ReaderIntent) (Action, error) {
	args := map[string]any{"scope": "diagnostic", "target": "source", "source": p.reader.Source, "projectionToken": p.reader.Token, "mode": v.Mode}
	if v.HasQuery {
		args["query"] = v.Query
	}
	if v.HasLine {
		args["line"] = v.Line
	}
	if v.Direction != "" {
		args["direction"] = v.Direction
	}
	if v.Option != "" {
		if !slices.Contains([]string{"caseSensitive", "wholeWord", "regexp", "inSelection"}, v.Option) {
			return Action{}, fmt.Errorf("未知查找选项")
		}
		args[v.Option] = v.Enabled
	}
	return raw("reader.control", args, v.Mode == "find.edit" || v.Mode == "goto")
}

// controlInput carries only the choices this view can submit.
type controlInput struct {
	cmdexec.Empty
	ProjectionToken string `json:"projectionToken,omitempty"`
	Section         string `json:"section,omitempty"`
	Scope           string `json:"scope,omitempty"`
	Enabled         *bool  `json:"enabled,omitempty"`
	Mode            string `json:"mode,omitempty"`
	Target          string `json:"target,omitempty"`
}

// RepositoryReport accepts a diagnostic identifier instead of a filesystem path.
func RepositoryReport(token string, c gitread.Capabilities, bare, shallow bool) string {
	partial := fmt.Sprint(c.PartialClone)
	if !c.PartialCloneKnown {
		partial = "unknown"
	}
	if token == "" {
		token = "unrecorded"
	}
	return fmt.Sprintf("%s · %s · %s · bare=%t · shallow=%t · partial=%s", token, c.GitVersion, c.ObjectFormat, bare, shallow, partial)
}

// RecordColor is shared by the log and operation panels.
func RecordColor(darkTheme bool, kind string) string {
	light := map[string]string{"info": "#124570", "success": "#0c5028", "warn": "#653600", "error": "#81202e"}
	dark := map[string]string{"info": "#add4ff", "success": "#98e9be", "warn": "#ffdc9c", "error": "#ffb4bb"}
	colors := light
	if darkTheme {
		colors = dark
	}
	return colors[kind]
}

// CheckInput allows the query and only the two reader inputs carried by
// this particular frame. A hidden reader has no valid empty input key.
func (p Panel) CheckInput(key string) error {
	d := p.Model.Detail()
	if key == logview.QueryKey || key != "" && (key == d.FindKey || key == d.GoToKey) {
		return nil
	}
	return fmt.Errorf("未知日志输入组件")
}

func CheckSource(source string) error {
	if !slices.Contains([]string{"button", "menu", "shortcut", "internal"}, source) {
		return fmt.Errorf("未知日志事件来源")
	}
	return nil
}
