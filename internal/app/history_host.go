package app

// Native mount. Consume native reports only for the still-current frame and its command.

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/feature/history"
	"xggit/internal/historyui"
)

func (a *App) installHistoryComponentReading(frame historyFrame, report historyui.Report) error {
	if !a.historyFrameValid(frame) || report.Scene != frame.scene {
		return fmt.Errorf("历史组件场景已变化")
	}
	p := frame.page
	model := frame.model.Values()
	reading := report.Reading
	if historyProjectionToken(p) != model.Projection || reading.Rows != model.Reading.Rows ||
		model.ComparisonView == "" && reading.Rows != p.timeline.ReadingRowsToken(p.commandInstance) {
		return nil
	}
	if frame.model.Count() == 0 && p.restoreUnfinished() {
		return nil
	}
	versions := history.ReadingVersions{List: p.historyReadingVersion, Graph: p.historyGraphReadingVersion, Conditions: p.historyConditionReadingVersion}
	accepted := versions.Accept(model.Reading, reading, frame.model.Count(), model.ComparisonView != "", report.GraphViewport, p.historyFindReveal, p.historyRevealSerial)
	if accepted.List {
		p.timeline = p.timeline.WithPosition(reading.Position)
	}
	if accepted.Reveal {
		p.historyRevealIndex = -1
		p.historyFindReveal = 0
	}
	if accepted.Graph {
		p.timeline = p.timeline.WithGraphX(reading.GraphX)
	}
	if accepted.Viewport {
		p.graphViewport = report.GraphViewport
	}
	if accepted.Conditions {
		p.timeline = p.timeline.WithConditionX(reading.ConditionX).WithConditionY(reading.ConditionY)
	}
	return nil
}
func (a *App) consumeHistoryReport(frame historyFrame, bridge *historyCommandBridge, report historyui.Report) error {
	if report.Scene != frame.scene {
		return fmt.Errorf("历史组件报告场景不匹配")
	}
	// Native menu builders can run between frames. A sealed notification from
	// their original command source is observed, never executed for a second time.
	if report.MenuExecuted {
		if !a.historyProofs.VerifyMenu(frame.proofSource(), report.MenuResult) {
			return fmt.Errorf("历史菜单通知缺少原执行确认")
		}
		if report.MenuResult.Error != "" {
			return fmt.Errorf("%s", report.MenuResult.Error)
		}
		return nil
	}
	if report.HasSelection {
		if !report.SelectionSubmitted {
			return fmt.Errorf("历史原生选择缺少正式命令合同")
		}
		if err := bridge.app.historyProofs.VerifySelection(bridge.frame.proofSource(), report.Selection, report.SelectionResult); err != nil {
			return err
		}
	}
	if !bridge.valid() {
		return fmt.Errorf("历史视图已变化")
	}
	meta := frame.model.Values()
	for _, input := range report.Inputs {
		if !history.RecognizesInput(&meta, input.Key) {
			return fmt.Errorf("未知历史输入")
		}
		a.registerNativeInput(input.Key, input.Element)
	}
	if err := a.installHistoryComponentReading(frame, report); err != nil {
		return err
	}
	if history.ConfirmedFocus(&meta, report.FocusConsumed, frame.page.historyFocusSerial, frame.page.timeline.ConditionFocus()) {
		frame.page.timeline = frame.page.timeline.WithConditionFocus("")
	}
	if report.HasColumns {
		args := feature.ColumnArguments(report.Reading.Columns)
		args.Repository, args.Page, args.ProjectionToken = frame.ownerKey, frame.page.ID(), meta.ColumnsToken
		result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: "history.columns", Arguments: cmdexec.EncodeArgs(args), Source: "button"})
		if result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
		return nil
	}
	ownFilterDraft := false
	for _, action := range report.Actions {
		if !bridge.valid() || action.Scene != frame.scene || action.Token != frame.token {
			return fmt.Errorf("历史意图已失效")
		}
		event := history.NativeAction(action)
		plan, err := event.Interpret(&meta, &frame.model, frame.page.timeline.Cursor)
		if err != nil {
			return err
		}
		ownFilterDraft = ownFilterDraft || plan.EditsFilter
		var request UICommandRequest
		if plan.Registered {
			var ok bool
			request, ok = frame.plan.requests[action.Key]
			if !ok {
				return fmt.Errorf("历史控件缺少正式命令")
			}
			if !a.navigationMenuValid(frame.plan) {
				return fmt.Errorf("原历史控件目标已变化")
			}
			args, skip := event.RegisteredInput(request.ID, &meta, frame.page.timeline.Draft(), ownFilterDraft)
			if skip {
				return nil
			}
			if args != nil {
				args.Repository, args.Page = frame.ownerKey, frame.page.ID()
				request.Arguments = cmdexec.EncodeArgs(*args)
			}
		} else {
			plan.Input.Repository, plan.Input.Page = frame.ownerKey, frame.page.ID()
			request = UICommandRequest{Version: UICommandSchema, ID: plan.ID, Arguments: cmdexec.EncodeArgs(plan.Input)}
		}
		request.Source = action.Source
		result := a.ExecuteUICommand(request)
		if result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
		if !plan.Continue || result.Status != "completed" {
			return nil
		}
		bridge.expected = a.historyFrameToken(frame.owner, frame.page)
	}
	if report.CommandError != "" {
		return fmt.Errorf("%s", report.CommandError)
	}
	return nil
}

func (a *App) beginHistoryMount() { a.historyMount.rendered = false }

func (a *App) releaseHiddenHistory() {
	if a.historyUI != nil {
		a.historyMount.releaseHidden((*page).captureHistoryComponentPose, a.historyUI.ReleaseScenes)
	}
}
