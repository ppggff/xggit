package app

import (
	"encoding/json"
	"fmt"
	"github.com/egoist/mygo/ui"
	"math"
	"xggit/internal/cmdexec"
	"xggit/internal/operationsui"
	"xggit/internal/operationsview"
)

func (a *App) consumeOperationsReport(f operationsFrame, report operationsui.Report) error {
	v := f.model.Values()
	view := &a.actionView
	if a.closing || !view.open || a.commandRun() != f.run || a.actions != f.store || view.session != f.panelSession || a.operationProjectionToken() != v.Token {
		return fmt.Errorf("操作历史视图已变化")
	}
	for _, input := range report.Inputs {
		if input.Key != "operations/filter" {
			return fmt.Errorf("未知操作历史输入")
		}
		a.registerNativeInput(input.Key, input.Element)
	}
	reading := report.Reading
	if reading.Version != view.readingVersion || reading.Position.Row < 0 || reading.Position.Offset < 0 || math.IsNaN(reading.Position.Offset) || math.IsInf(reading.Position.Offset, 0) {
		return fmt.Errorf("无效操作历史阅读位置")
	}
	view.position = reading.Position
	expected := v.Token
	for _, action := range report.Actions {
		if action.Scene != v.Scene || action.Token != v.Token || a.actions != f.store || view.session != f.panelSession || a.operationProjectionToken() != expected {
			return fmt.Errorf("操作历史事件已失效")
		}
		if action.Source != "button" && action.Source != "menu" && action.Source != "internal" {
			return fmt.Errorf("未知操作历史事件来源")
		}
		id := ""
		args := map[string]any{}
		continued := false
		switch action.Kind {
		case operationsview.Filter:
			if action.Name != "query" && action.Name != "scope" && action.Name != "result" {
				return fmt.Errorf("未知操作历史筛选")
			}
			id = "operations.filter"
			args[action.Name], args["projectionToken"] = action.Value, expected
			continued = true
		case operationsview.ResetFilters:
			id = "operations.filter"
			args["query"], args["scope"], args["result"], args["projectionToken"] = "", "all", "all", expected
		case operationsview.Clear:
			if v.ClearLabel == "" || action.Source != "menu" || expected != v.Token {
				return fmt.Errorf("操作历史已变化，请重新确认")
			}
			id = "operations.clear"
			args["projectionToken"] = expected
		case operationsview.Close:
			id = "panel.close"
			args["panel"] = "operations"
		case operationsview.Undo, operationsview.Redo:
			if a.current() != f.owner || f.owner == nil || f.owner.commandEpoch != f.ownerEpoch {
				return fmt.Errorf("原逆向仓库已变化")
			}
			id = "history.undo"
			inverse := v.Undo
			if action.Kind == operationsview.Redo {
				id = "history.redo"
				inverse = v.Redo
			}
			if !inverse.Enabled || action.Inverse != inverse.Token || a.undoState(f.owner).Token != inverse.Token {
				return fmt.Errorf("原逆向载荷已变化")
			}
			args["projectionToken"] = inverse.Token
		case operationsview.Select, operationsview.Copy, operationsview.Diagnostics, operationsview.Inspect, operationsview.Receipts:
			var row operationsview.Row
			found := false
			for _, candidate := range f.model.Rows() {
				if candidate.ID == action.Target {
					row, found = candidate, true
					break
				}
			}
			if !found {
				return fmt.Errorf("操作记录已不在原视图")
			}
			switch action.Kind {
			case operationsview.Select:
				id = "operations.select"
				args["target"], args["visible"], args["projectionToken"] = row.ID, action.Enabled, expected
			case operationsview.Copy:
				id = "clipboard.copy"
				args["kind"], args["target"] = "operation", row.ID
			case operationsview.Diagnostics:
				if !row.Expanded || !row.HasTasks {
					return fmt.Errorf("原任务诊断不可用")
				}
				if action.Task != "" {
					found = false
					for _, task := range row.Tasks {
						if task.Key == action.Task {
							found = true
							break
						}
					}
					if !found {
						return fmt.Errorf("任务不属于原记录")
					}
				}
				id = "operations.diagnostics"
				args["target"], args["task"], args["projectionToken"] = row.ID, action.Task, expected
			case operationsview.Inspect:
				if !row.Expanded || !row.HasCommand {
					return fmt.Errorf("原记录没有命令")
				}
				id = "commands.open"
				args["operation"] = row.ID
			case operationsview.Receipts:
				if !row.Expanded || !row.HasReceipts {
					return fmt.Errorf("原记录没有实际收据")
				}
				id = "commands.open"
				args["target"] = "operations.receipts"
				args["fields"] = []cmdexec.FormField{{Name: "target", Value: row.ID}}
			}
		default:
			return fmt.Errorf("未知操作历史语义事件")
		}
		raw, err := json.Marshal(args)
		if err != nil {
			return err
		}
		result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: id, Arguments: raw, Source: action.Source})
		if result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
		if result.Status == "completed" && (action.Kind == operationsview.Undo || action.Kind == operationsview.Redo) {
			label := v.Undo.Label
			if action.Kind == operationsview.Redo {
				label = v.Redo.Label
			}
			view.inverseNotice = label
			view.inverseToken = a.operationProjectionToken()
		}
		if !continued || result.Status != "completed" {
			return nil
		}
		expected = a.operationProjectionToken()
	}
	return nil
}
func (a *App) operationsView(c *ui.Context) {
	if !a.actionView.open {
		return
	}
	if a.operationsUI == nil {
		a.operationsUI = operationsui.New()
	}
	a.bindDiagnosticServices(c)
	frame := a.operationsProjection(c)
	report := a.operationsUI.Render(c, frame.model)
	a.actionView.readingScene = frame.model.Values().Scene
	if err := a.consumeOperationsReport(frame, report); err != nil {
		a.error = err.Error()
	}
}
