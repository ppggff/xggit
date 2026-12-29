package operations

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/diagnostic"
	"xggit/internal/operation"
	"xggit/internal/operationsui"
	"xggit/internal/operationsview"
)

// Frame is what the application adds to draw the window.
type Frame struct {
	Text          Text
	NoRowHover    bool
	QueryLifetime string
	Style         Style
	Colors        Colors
	Icons         []operationsview.Icon
	Owner, Notice string // the repository in front, and why it cannot step back
	Undo, Redo    operationsview.Inverse
}

type Style struct {
	MenuDecorated, InputDecorated bool
	MenuBorder, InputBorder       ui.Color
}

// Colors are those of a record by what became of it.
type Colors struct{ Running, Failed, Partial, Succeeded, Other ui.Color }

func (c Colors) of(status string) ui.Color {
	switch status {
	case "running":
		return c.Running
	case "failed":
		return c.Failed
	case "partial", "interrupted":
		return c.Partial
	case "succeeded":
		return c.Succeeded
	}
	return c.Other
}

// Panel is the window as one frame offers it. A control works only while the
// window is still the one it was drawn for.
type Panel struct {
	Model   operationsview.Snapshot
	run     string
	store   *operation.Store
	session uint64
	token   string // of the window after the actions so far
}

var labels = []string{"仅删除记录，保留收藏和撤销历史", "清除操作筛选", "操作历史", "搜索操作、仓库或目标…", "搜索操作历史", "清除操作搜索", "当前仓库", "清空操作记录", "关闭操作历史", "操作结果", "全部结果", "仅异常", "正在运行", "已取消", "操作记录已关闭，已有历史保留", "操作历史暂无法保存，当前记录仅保留在内存", "暂无匹配的操作记录", "用户操作列表", "相关诊断", "复制操作记录", "查看命令与状态", "部分执行未逐项采集", "无收据数据", "操作前", "部分读取任务未逐项保留", "状态参数超出保留上限，快照不完整"}

func (l *Engine) sceneName(h Host) string {
	return fmt.Sprintf("%s:operations:%d:%s", h.Run(), l.State.session, cmdkernel.Key(fmt.Sprintf("%p", h.Store())))
}

// Mount gives the component that draws the window.
func (l *Engine) Mount(c Component) { l.mounted = c }

// reading is where the list stands: what the component reports for this
// window, or else what the state asks for.
func (l *Engine) reading(h Host) operationsview.Reading {
	if l.mounted != nil {
		if scene, v, ok := l.mounted.Reading(); ok && scene == l.sceneName(h) && scene == l.scene && v.Version == l.State.version {
			return v
		}
	}
	return operationsview.Reading{Position: l.State.position, Version: l.State.version}
}

func (l *Engine) Panel(h Host, f Frame) Panel {
	s, t := l.Summary(h), f.Text
	p := Panel{run: h.Run(), store: h.Store(), session: l.State.session, token: s.Token}
	v := operationsview.Values{
		NoRowHover: f.NoRowHover, Scene: l.sceneName(h), Token: s.Token, Query: s.Query, QueryLifetime: f.QueryLifetime,
		Result: s.Result, ResultLabel: t(resultName(s.Result)), Open: s.Open, RepoOnly: l.State.here, Recording: s.Recording, SaveFailure: s.Failure != "",
		Reading: l.reading(h), Owner: f.Owner, Notice: f.Notice, Undo: f.Undo, Redo: f.Redo,
		MenuDecorated: f.Style.MenuDecorated, MenuBorder: f.Style.MenuBorder, InputDecorated: f.Style.InputDecorated, InputBorder: f.Style.InputBorder,
	}
	v.Undo.Identity, v.Redo.Identity = v.Scene+":"+f.Undo.Identity, v.Scene+":"+f.Redo.Identity
	if v.Notice == "" && f.Owner != "" && l.undone.token == v.Token {
		v.Notice = t("已完成") + " · " + l.undone.label
	}
	rows := []operationsview.Row{}
	var looks []operationsview.Row
	for _, r := range l.visible(h) {
		v.Running = v.Running || r.Status == "running"
		row := line(f, r, s.Expanded == r.ID)
		// Opening a record adds one itself. It goes last, so that the record
		// that was opened stays where it is.
		if r.Command != nil && r.Command.ID == selectCommand && r.Status == "succeeded" && s.Query == "" {
			looks = append(looks, row)
		} else {
			rows = append(rows, row)
		}
	}
	rows = append(rows, looks...)
	v.Count = fmt.Sprintf(t("%d 条操作"), len(rows))
	v.Filtered = s.Query != "" || v.RepoOnly || s.Result != allResults
	if v.Filtered {
		v.Count = fmt.Sprintf(t("显示 %d / %d 条操作"), len(rows), s.Retained)
	} else if s.Retained > 0 || v.SaveFailure {
		v.ClearLabel = fmt.Sprintf(t("清空全部 %d 条…"), s.Retained)
		v.ConfirmLabel = fmt.Sprintf(t("确认清空所有仓库的 %d 条操作记录"), s.Retained)
	}
	text := map[string]string{}
	for _, key := range labels {
		text[key] = t(key)
	}
	p.Model = operationsview.New(v, rows, f.Icons, text)
	return p
}

func line(f Frame, r operation.Record, expanded bool) operationsview.Row {
	t := f.Text
	kind, status, elapsed := Kind(r.Kind, t), Status(r.Status, t), r.Finished.Sub(r.Started)
	if r.Status == "running" {
		elapsed = time.Since(r.Started)
	}
	row := operationsview.Row{ID: r.ID, Label: kind + " · " + status, Started: r.Started.Local().Format("01-02 15:04:05"), Kind: kind, Target: target(r), Repository: r.Repository, Status: status, Expanded: expanded, Color: f.Colors.of(r.Status), Duration: diagnostic.DurationText(max(0, elapsed))}
	row.DetailTarget = row.Target
	if !expanded {
		return row
	}
	row.HasTasks, row.TaskOverflow, row.StateOmitted = len(r.Tasks) > 0, r.TaskOverflow, r.StateOmitted
	if c := r.Command; c != nil {
		row.HasCommand, row.Command, row.Arguments = true, c.ID+" · "+c.Source, string(c.Arguments)
	}
	facts := r.Receipts.Summary()
	row.HasReceipts, row.Untracked = facts.Available, facts.Untracked
	row.ReceiptsLabel = fmt.Sprintf(t("实际收据 · %d"), facts.Count)
	if facts.Omitted > 0 {
		row.Omitted = fmt.Sprintf(t("未保留 %d 条收据"), facts.Omitted)
	}
	row.Before, row.After, row.AfterLabel = Before(r, t), After(r, t), t("操作后")
	if !r.AfterApplied {
		row.AfterLabel = t("请求或中间状态")
	}
	for _, task := range r.Tasks {
		row.Tasks = append(row.Tasks, operationsview.Task{Key: TaskKey(task), Label: fmt.Sprintf("#%d %s · %s", task.ID, Task(task.Kind, t), Outcome(task.Result, t))})
	}
	return row
}

// Drawn says that the component draws this frame from now on.
func (l *Engine) Drawn(p Panel) { l.scene = p.Model.Values().Scene }

// Check refuses a report about a window that is no longer shown.
func (l *Engine) Check(h Host, p Panel) error {
	if h.Closing() || !l.State.open || h.Run() != p.run || h.Store() != p.store || l.State.session != p.session || l.Token(h) != p.token {
		return fmt.Errorf("操作历史视图已变化")
	}
	return nil
}

// Install keeps where the user has scrolled.
func (l *Engine) Install(reading operationsview.Reading) error {
	at := reading.Position
	if reading.Version != l.State.version || at.Row < 0 || at.Offset < 0 || math.IsNaN(at.Offset) || math.IsInf(at.Offset, 0) {
		return fmt.Errorf("无效操作历史阅读位置")
	}
	l.State = l.State.withPosition(at)
	return nil
}

// Action is the command behind a control. More controls of the same frame may
// follow one that Continues. A step back or forward names its label.
type Action struct {
	Command   string
	Arguments json.RawMessage
	Continues bool
	Step      string
}

// Next expects the controls that follow one that changed the window.
func (l *Engine) Next(h Host, p *Panel) { p.token = l.Token(h) }

// Undone shows that a step back or forward has been made.
func (l *Engine) Undone(h Host, label string) { l.undone = undone{label, l.Token(h)} }

// Resolve returns the command of a control that was used in this frame.
func (l *Engine) Resolve(h Host, p Panel, c operationsui.Action) (Action, error) {
	v := p.Model.Values()
	if c.Scene != v.Scene || c.Token != v.Token || h.Store() != p.store || l.State.session != p.session || l.Token(h) != p.token {
		return Action{}, fmt.Errorf("操作历史事件已失效")
	}
	switch c.Kind {
	case operationsview.Filter:
		if !slices.Contains([]string{"query", "scope", "result"}, c.Name) {
			return Action{}, fmt.Errorf("未知操作历史筛选")
		}
		a, err := command(filterCommand, map[string]any{c.Name: c.Value, "projectionToken": p.token})
		a.Continues = true
		return a, err
	case operationsview.ResetFilters:
		return command(filterCommand, map[string]any{"query": "", "scope": "all", "result": allResults, "projectionToken": p.token})
	case operationsview.Clear:
		if v.ClearLabel == "" || c.Source != "menu" || p.token != v.Token {
			return Action{}, fmt.Errorf("操作历史已变化，请重新确认")
		}
		return command(clearCommand, map[string]any{"projectionToken": p.token})
	case operationsview.Close:
		return command("panel.close", map[string]any{"panel": "operations"})
	case operationsview.Undo:
		return inverse("history.undo", v.Undo, c)
	case operationsview.Redo:
		return inverse("history.redo", v.Redo, c)
	case operationsview.Select, operationsview.Copy, operationsview.Diagnostics, operationsview.Inspect, operationsview.Receipts:
		rows := p.Model.Rows()
		i := slices.IndexFunc(rows, func(r operationsview.Row) bool { return r.ID == c.Target })
		if i < 0 {
			return Action{}, fmt.Errorf("操作记录已不在原视图")
		}
		return ofRow(rows[i], p.token, c)
	}
	return Action{}, fmt.Errorf("未知操作历史语义事件")
}

func inverse(id string, v operationsview.Inverse, c operationsui.Action) (Action, error) {
	if !v.Enabled || c.Inverse != v.Token {
		return Action{}, fmt.Errorf("原逆向载荷已变化")
	}
	a, err := command(id, map[string]any{"projectionToken": v.Token})
	a.Step = v.Label
	return a, err
}

func ofRow(row operationsview.Row, token string, c operationsui.Action) (Action, error) {
	switch c.Kind {
	case operationsview.Select:
		return command(selectCommand, map[string]any{"target": row.ID, "visible": c.Enabled, "projectionToken": token})
	case operationsview.Copy:
		return command("clipboard.copy", map[string]any{"kind": "operation", "target": row.ID})
	case operationsview.Diagnostics:
		if !row.Expanded || !row.HasTasks {
			return Action{}, fmt.Errorf("原任务诊断不可用")
		}
		if c.Task != "" && !slices.ContainsFunc(row.Tasks, func(t operationsview.Task) bool { return t.Key == c.Task }) {
			return Action{}, fmt.Errorf("任务不属于原记录")
		}
		return command(diagnosticsCommand, map[string]any{"target": row.ID, "task": c.Task, "projectionToken": token})
	case operationsview.Inspect:
		if !row.Expanded || !row.HasCommand {
			return Action{}, fmt.Errorf("原记录没有命令")
		}
		return command("commands.open", map[string]any{"operation": row.ID})
	}
	if !row.Expanded || !row.HasReceipts {
		return Action{}, fmt.Errorf("原记录没有实际收据")
	}
	return command("commands.open", map[string]any{"target": receiptsCommand, "fields": []cmdexec.FormField{{Name: "target", Value: row.ID}}})
}

func command(id string, args map[string]any) (Action, error) {
	raw, err := json.Marshal(args)
	return Action{Command: id, Arguments: raw}, err
}

// InverseStep contains only presentation data. The live capability to
// undo or redo the step stays with the repository that offered it.
type InverseStep struct {
	Kind, Group         string
	Grouped, WasStarred bool
	Remaining, Total    int
	Favorite            Favorite
}

func (s InverseStep) View(redo bool, owner, token, reason string, text Text) operationsview.Inverse {
	name, direction := "撤销", "undo"
	if redo {
		name, direction = "重做", "redo"
	}
	label := text(name)
	switch {
	case s.Grouped:
		label = fmt.Sprintf("%s · %s · %d/%d", label, s.Group, s.Remaining, s.Total)
	case s.Kind == "favorite":
		done := "favorite-add"
		if s.WasStarred {
			done = "favorite-remove"
		}
		label += " · " + Kind(done, text) + " · " + s.Favorite.Name()
	case s.Kind != "":
		label += " · " + Kind(s.Kind, text)
	}
	return operationsview.Inverse{Label: label, Reason: text(reason), Enabled: reason == "", Token: token, Identity: owner + ":" + direction}
}

// UndoNotice gives an execution failure priority over a blocked step.
// An empty stack is not a failure.
func UndoNotice(notice string, ready func(bool) (string, string)) string {
	if notice != "" {
		return notice
	}
	for _, redo := range []bool{false, true} {
		if kind, reason := ready(redo); kind != "" && reason != "" {
			return reason
		}
	}
	return ""
}

func CheckInput(key string) error {
	if key != operationsview.FilterKey {
		return fmt.Errorf("未知操作历史输入")
	}
	return nil
}

// Inverse commands have an additional repository guard in the host.
// Reject foreign event sources before asking for that repository state.
func CheckSource(source string) error {
	if !slices.Contains([]string{"button", "menu", "internal"}, source) {
		return fmt.Errorf("未知操作历史事件来源")
	}
	return nil
}
