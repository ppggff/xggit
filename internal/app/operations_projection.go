package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"time"
	"xggit/internal/cmdkernel"
	"xggit/internal/diagnostic"
	"xggit/internal/operation"
	"xggit/internal/operationsview"
)

type operationsFrame struct {
	model                    operationsview.Snapshot
	run                      string
	store                    *operation.Store
	owner                    *session
	ownerEpoch, panelSession uint64
}

func (a *App) operationsScene() string {
	return fmt.Sprintf("%s:operations:%d:%s", a.commandRun(), a.actionView.session, cmdkernel.Key(fmt.Sprintf("%p", a.actions)))
}

func (a *App) operationsReadingValue() operationsview.Reading {
	v := operationsview.Reading{Position: a.actionView.position, Version: a.actionView.readingVersion}
	if scene, reading, ok := a.operationsUI.Reading(); ok && scene == a.operationsScene() && scene == a.actionView.readingScene && reading.Version == v.Version {
		return reading
	}
	return v
}
func (a *App) operationsProjection(c *ui.Context) operationsFrame {
	// New is memory-only Core ownership initialization; persistence is opened by
	// startup, never by the renderer. The actual UI receives neither capability.
	store := a.operationStore()
	a.refreshOperationEntries()
	f := operationsFrame{run: a.commandRun(), store: store, owner: a.current(), panelSession: a.actionView.session}
	if f.owner != nil {
		f.ownerEpoch = f.owner.commandEpoch
	}
	state := a.operationsUIState()
	t := func(key string) string { return localize(c.Locale(), key) }
	v := operationsview.Values{NoRowHover: a.prefs.noListHover("operations"), Scene: a.operationsScene(), Token: state.Token, Query: state.Query, QueryLifetime: a.textLifetime("operations/filter"), Result: state.Result, ResultLabel: t(operationResultLabel(state.Result)), Open: state.Open, RepoOnly: state.Scope == "repository", Recording: state.Recording, SaveFailure: state.Failure != "", Reading: a.operationsReadingValue()}
	v.MenuDecorated, v.MenuBorder = widgetDecorated(c, "action.border", a), paletteWidget(c, "action.border", a)
	v.InputDecorated, v.InputBorder = widgetDecorated(c, "input.border", a), paletteWidget(c, "input.border", a)
	for _, redo := range []bool{false, true} {
		cmd, reason := a.undoReady(f.owner, redo)
		label, kind := "撤销", "undo"
		if redo {
			label, kind = "重做", "redo"
		}
		label = t(label)
		if cmd.group != nil {
			entry := undoStackEntryState(f.owner.undo.past)
			if redo {
				entry = undoStackEntryState(f.owner.undo.future)
			}
			label = fmt.Sprintf("%s · %s · %d/%d", label, cmd.group.Name, entry.GroupRemaining, cmd.group.Count)
		} else if cmd.kind == "favorite" {
			kind := "favorite-add"
			if cmd.wasStarred {
				kind = "favorite-remove"
			}
			label += " · " + actionLabel(kind, c.Locale()) + " · " + operationBookmarkName(cmd.bookmark)
		} else if cmd.kind != "" {
			label += " · " + actionLabel(map[string]string{"filter": "filter", "scope": "scope", "favorite": "favorite", "close-page": "close-page"}[cmd.kind], c.Locale())
		}
		inverse := operationsview.Inverse{Label: label, Reason: t(reason), Enabled: reason == "", Identity: fmt.Sprintf("%s:%p:%d:%s", v.Scene, f.owner, f.ownerEpoch, kind)}
		if f.owner != nil && f.owner.repo != nil {
			inverse.Token = a.undoState(f.owner).Token
		}
		if redo {
			v.Redo = inverse
		} else {
			v.Undo = inverse
		}
	}
	if f.owner != nil {
		if f.owner.repo != nil {
			v.Owner = t("当前仓库") + " · " + repositoryLabels(a.sessions)[f.owner]
		}
		notice := f.owner.undo.notice
		if notice == "" {
			for _, redo := range []bool{false, true} {
				cmd, why := a.undoReady(f.owner, redo)
				if cmd.kind != "" && why != "" {
					notice = why
					break
				}
			}
		}
		v.Notice = t(notice)
		if v.Notice == "" && a.actionView.inverseToken == v.Token {
			v.Notice = t("已完成") + " · " + a.actionView.inverseNotice
		}
	}
	rows := []operationsview.Row{}
	var inspections []operationsview.Row
	for _, record := range a.visibleOperations() {
		r := operationsview.Row{ID: record.ID, Label: actionLabel(record.Kind, c.Locale()) + " · " + actionStatus(record.Status, c.Locale()), Started: record.Started.Local().Format("01-02 15:04:05"), Kind: actionLabel(record.Kind, c.Locale()), Target: record.Target, DetailTarget: record.Target, Repository: record.Repository, Status: actionStatus(record.Status, c.Locale()), Expanded: state.Expanded == record.ID, Color: c.Theme().TextMuted}
		r.Target = operationDisplayTarget(record)
		r.DetailTarget = r.Target
		elapsed := record.Finished.Sub(record.Started)
		switch record.Status {
		case "running":
			elapsed = time.Since(record.Started)
			r.Color = logColor(c.Theme(), "info")
			v.Running = true
		case "failed":
			r.Color = logColor(c.Theme(), "error")
		case "partial", "interrupted":
			r.Color = logColor(c.Theme(), "warn")
		case "succeeded":
			r.Color = logColor(c.Theme(), "success")
		}
		r.Duration = diagnosticDuration(diagnostic.Entry{Duration: max(0, elapsed)}, time.Now())
		if r.Expanded {
			r.HasTasks = len(record.Tasks) > 0
			r.TaskOverflow, r.StateOmitted = record.TaskOverflow, record.StateOmitted
			if command := record.Command; command != nil {
				r.HasCommand = true
				r.Command = command.ID + " · " + command.Source
				r.Arguments = string(command.Arguments)
			}
			facts := record.Receipts.Summary()
			r.HasReceipts, r.Untracked = facts.Available, facts.Untracked
			r.ReceiptsLabel = fmt.Sprintf(t("实际收据 · %d"), facts.Count)
			if facts.Omitted > 0 {
				r.Omitted = fmt.Sprintf(t("未保留 %d 条收据"), facts.Omitted)
			}
			r.Before, r.After = operationRecordSummary(record, true, c.Locale()), operationRecordSummary(record, false, c.Locale())
			r.AfterLabel = t("操作后")
			if !record.AfterApplied {
				r.AfterLabel = t("请求或中间状态")
			}
			for _, task := range record.Tasks {
				r.Tasks = append(r.Tasks, operationsview.Task{Key: operationTaskKey(task), Label: fmt.Sprintf("#%d %s · %s", task.ID, actionTaskLabel(task.Kind, c.Locale()), actionTaskResult(task.Result, c.Locale()))})
			}
		}
		// Reading the log appends an audit entry. Keep these observations
		// after the actions they inspect so opening a row doesn't move it.
		if record.Command != nil && record.Command.ID == "operations.select" && record.Status == "succeeded" && state.Query == "" {
			inspections = append(inspections, r)
		} else {
			rows = append(rows, r)
		}
	}
	rows = append(rows, inspections...)
	v.Count = fmt.Sprintf(t("%d 条操作"), len(rows))
	v.Filtered = state.Query != "" || v.RepoOnly || state.Result != "all"
	if v.Filtered {
		v.Count = fmt.Sprintf(t("显示 %d / %d 条操作"), len(rows), state.Retained)
	} else if state.Retained > 0 || v.SaveFailure {
		v.ClearLabel = fmt.Sprintf(t("清空全部 %d 条…"), state.Retained)
		v.ConfirmLabel = fmt.Sprintf(t("确认清空所有仓库的 %d 条操作记录"), state.Retained)
	}
	icons := []operationsview.Icon{}
	for _, name := range []string{"close", "copy"} {
		color := paletteIcon(c, name, a)
		if widgetDecorated(c, "icon", a) {
			color = paletteWidget(c, "icon", a)
		}
		icons = append(icons, operationsview.Icon{Name: name, Image: appIcons[name], Color: color})
	}
	labels := map[string]string{}
	for _, key := range []string{"仅删除记录，保留收藏和撤销历史", "清除操作筛选", "操作历史", "搜索操作、仓库或目标…", "搜索操作历史", "清除操作搜索", "当前仓库", "清空操作记录", "关闭操作历史", "操作结果", "全部结果", "仅异常", "正在运行", "已取消", "操作记录已关闭，已有历史保留", "操作历史暂无法保存，当前记录仅保留在内存", "暂无匹配的操作记录", "用户操作列表", "相关诊断", "复制操作记录", "查看命令与状态", "部分执行未逐项采集", "无收据数据", "操作前", "部分读取任务未逐项保留", "状态参数超出保留上限，快照不完整"} {
		labels[key] = t(key)
	}
	f.model = operationsview.New(v, rows, icons, labels)
	return f
}
