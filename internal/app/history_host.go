package app

// Native mount. Consume native reports only for the still-current frame and its command.

import (
	"fmt"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/historyui"
	"xggit/internal/historyview"
	"xggit/internal/searchterm"
	viewstate "xggit/internal/viewstate"
)

func (a *App) installHistoryComponentReading(frame historyFrame, report historyui.Report) error {
	if !a.historyFrameValid(frame) || report.Scene != frame.scene {
		return fmt.Errorf("历史组件场景已变化")
	}
	p := frame.page
	model := frame.model.Values()
	reading := report.Reading
	if historyProjectionToken(p) != model.Projection || reading.Rows != model.Reading.Rows ||
		model.ComparisonView == "" && reading.Rows != historyReadingRowsToken(p) {
		return nil
	}
	if frame.model.Count() == 0 && p.restoreUnfinished() {
		return nil
	}
	// An upward scroll can produce a negative inset before the native list
	// lays out and re-anchors. Keep the last valid position until that happens.
	// Primitive reading never gates an otherwise valid semantic intent.
	position := reading.Position
	if model.ComparisonView == "" && reading.Version == model.Reading.Version && reading.Version == p.historyReadingVersion &&
		position.Row >= 0 && position.Row < max(1, frame.model.Count()) && viewstate.ValidCoordinate(position.Offset) {
		p.timeline = p.timeline.WithPosition(position)
	}
	if p.historyFindReveal != 0 && reading.RevealSerial == p.historyFindReveal &&
		reading.RevealSerial == p.historyRevealSerial {
		p.historyRevealIndex = -1
		p.historyFindReveal = 0
	}
	if model.ComparisonView != "" {
		return nil
	}
	if reading.GraphVersion == model.Reading.GraphVersion && reading.GraphVersion == p.historyGraphReadingVersion {
		if viewstate.ValidCoordinate(float64(reading.GraphX)) {
			p.timeline = p.timeline.WithGraphX(reading.GraphX)
		}
		if viewstate.ValidCoordinate(float64(report.GraphViewport)) {
			p.graphViewport = report.GraphViewport
		}
	}
	if reading.ConditionVersion == model.Reading.ConditionVersion && reading.ConditionVersion == p.historyConditionReadingVersion &&
		viewstate.ValidCoordinate(float64(reading.ConditionX)) && viewstate.ValidCoordinate(float64(reading.ConditionY)) {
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
		if !a.verifyHistoryMenuResult(frame, report.MenuResult) {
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
		if err := bridge.selectionAcknowledged(report.Selection, report.SelectionResult); err != nil {
			return err
		}
	}
	if !bridge.valid() {
		return fmt.Errorf("历史视图已变化")
	}
	fields := map[string]bool{}
	meta := frame.model.Values()
	for _, field := range []historyview.Field{meta.Query, meta.Path, meta.Since, meta.Until, meta.RecordFilter} {
		fields[field.Key] = true
	}
	for _, input := range report.Inputs {
		if !fields[input.Key] {
			return fmt.Errorf("未知历史输入")
		}
		a.registerNativeInput(input.Key, input.Element)
	}
	if err := a.installHistoryComponentReading(frame, report); err != nil {
		return err
	}
	if report.FocusConsumed != 0 && report.FocusConsumed == meta.FocusSerial && frame.page.historyFocusSerial == report.FocusConsumed {
		expected := meta.FocusField
		if expected == "query" {
			expected = "text"
		}
		if frame.page.timeline.ConditionFocus() == expected {
			frame.page.timeline = frame.page.timeline.WithConditionFocus("")
		}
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
		if action.Source != "button" && action.Source != "menu" && action.Source != "shortcut" && action.Source != "internal" {
			return fmt.Errorf("未知历史事件来源")
		}
		id := ""
		args := historyEventInput{Repository: frame.ownerKey, Page: frame.page.ID()}
		continued := false
		switch action.Kind {
		case historyview.Edit:
			id = "search.input"
			continued = true
			switch action.Name {
			case "query":
				if meta.LocateMode || meta.LocalSearch {
					id = "history.find"
				}
				args.Query = cmdexec.Text(action.Value)
			case "kind":
				if meta.LocateMode {
					id = "history.find"
				}
				if strings.HasPrefix(action.Value, "syntax:") || meta.Expression && action.Value != "ref" && action.Value != "code" && action.Value != "commit" {
					op := strings.TrimPrefix(action.Value, "syntax:")
					if op == action.Value {
						op = searchterm.Alias(searchterm.Kind(op))
					}
					args.Query = cmdexec.Text(searchterm.Insert(meta.Kind, meta.Query.Value, meta.Regexp, op))
					args.Kind = "commit"
					args.Regexp = cmdexec.Bool(false)
				} else {
					args.Kind = action.Value
				}
			case "path", "since", "until":
				args.Target = action.Name
				args.Query = cmdexec.Text(action.Value)
				ownFilterDraft = true
			case "search-records":
				args.Target = "search-records"
				args.Query = cmdexec.Text(action.Value)
			default:
				return fmt.Errorf("未知历史输入字段")
			}
		case historyview.Copy:
			if _, ok := frame.model.Index(action.Target); !ok || action.Name != "hash" && action.Name != "message" {
				return fmt.Errorf("原提交复制目标无效")
			}
			id = "clipboard.copy"
			args.Kind, args.Target = action.Name, action.Target
		case historyview.Fold:
			if _, ok := frame.model.Index(action.Target); !ok {
				return fmt.Errorf("原历史图目标不存在")
			}
			id = "history.fold"
			args.Target = action.Target
			args.ProjectionToken = meta.Projection
			args.Mode = "expand"
			if action.Enabled {
				args.Mode = "collapse"
			}
		case historyview.RecordsPanel:
			id = "layout.panel"
			args.Panel = "search-records"
			args.Visible = cmdexec.Bool(action.Enabled)
		case historyview.Button, historyview.Check, historyview.MenuAction:
			if action.Key == "history-submit" {
				if _, ok := frame.model.Index(action.Target); !ok || meta.ComparisonView == "" && historyGraphCursor(frame.page) != action.Target {
					return fmt.Errorf("原历史提交已变化")
				}
				if meta.ComparisonView != "" {
					id, args.Target = "comparison.inspect", action.Target
				} else {
					id = "search.open"
				}
			} else {
				request, ok := frame.plan.requests[action.Key]
				if !ok {
					return fmt.Errorf("历史控件缺少正式命令")
				}
				if !a.navigationMenuValid(frame.plan) {
					return fmt.Errorf("原历史控件目标已变化")
				}
				request.Source = action.Source
				if request.ID == "history.search" && meta.Kind != "ref" && meta.Kind != "code" && action.Key == meta.Search.Key && (frame.page.timeline.Draft().Text() == "" || frame.page.timeline.Draft().Kind() == "组合") {
					return nil
				}
				if ownFilterDraft && request.ID == "history.filter.add" {
					draft := frame.page.timeline.Draft().Filter()
					request.Arguments = cmdexec.EncodeArgs(historyEventInput{Repository: frame.ownerKey, Page: frame.page.ID(), Path: draft.Path, Since: draft.Since, Until: draft.Until})
				}
				result := a.ExecuteUICommand(request)
				if result.Error != nil {
					return fmt.Errorf("%s", result.Error.Message)
				}
				return nil
			}
		default:
			return fmt.Errorf("未知历史意图")
		}
		result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: id, Arguments: cmdexec.EncodeArgs(args), Source: action.Source})
		if result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
		if !continued || result.Status != "completed" {
			return nil
		}
		bridge.expected = a.historyFrameToken(frame.owner, frame.page)
	}
	if report.CommandError != "" {
		return fmt.Errorf("%s", report.CommandError)
	}
	return nil
}

type historyEventInput struct {
	cmdexec.Empty
	ProjectionToken string  `json:"projectionToken,omitempty"`
	Mode            string  `json:"mode,omitempty"`
	Repository      string  `json:"repository,omitempty"`
	Page            string  `json:"page,omitempty"`
	Target          string  `json:"target,omitempty"`
	Path            string  `json:"path,omitempty"`
	Kind            string  `json:"kind,omitempty"`
	Query           *string `json:"query,omitempty"`
	Panel           string  `json:"panel,omitempty"`
	Visible         *bool   `json:"visible,omitempty"`
	Regexp          *bool   `json:"regexp,omitempty"`
	Since           string  `json:"since,omitempty"`
	Until           string  `json:"until,omitempty"`
}

func (a *App) beginHistoryMount() { a.historyMount.rendered = false }

func (a *App) releaseHiddenHistory() {
	if a.historyUI != nil {
		a.historyMount.releaseHidden((*page).captureHistoryComponentPose, a.historyUI.ReleaseScenes)
	}
}
