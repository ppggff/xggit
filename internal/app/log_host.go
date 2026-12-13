package app

import (
	"encoding/json"
	"fmt"
	"github.com/egoist/mygo/ui"
	"math"
	"xggit/internal/diagnostic"
	"xggit/internal/logui"
	"xggit/internal/logview"
)

func (a *App) consumeLogReport(f logFrame, report logui.Report, detailView bool) error {
	d := &a.diagnostic
	v, detail := f.model.Values(), f.model.Detail()
	if a.closing || a.commandRun() != f.run || diagnostic.Default != f.store || d.consoleEpoch != f.consoleEpoch || a.diagnosticConsoleToken() != v.Token {
		return fmt.Errorf("日志控制台已变化")
	}
	if detailView && (d.detailEpoch != f.detailEpoch || !d.detailOpen || d.readerVersion != detail.ReaderVersion) {
		return fmt.Errorf("日志详情已变化")
	}
	keys := map[string]bool{"diagnostic/query": true}
	if detail.FindKey != "" {
		keys[detail.FindKey] = true
	}
	if detail.GoToKey != "" {
		keys[detail.GoToKey] = true
	}
	for _, input := range report.Inputs {
		if !keys[input.Key] {
			return fmt.Errorf("未知日志输入组件")
		}
		a.registerNativeInput(input.Key, input.Element)
	}
	if report.HasReading {
		reading := report.Reading
		if detailView || reading.Version != d.readingVersion || reading.Position.Row < 0 || reading.Position.Offset < 0 || math.IsNaN(reading.Position.Offset) || math.IsInf(reading.Position.Offset, 0) {
			return fmt.Errorf("无效日志列表阅读")
		}
		d.position = reading.Position
		d.listDrawn = true
		if d.restoreAnchor != "" && !d.job.busy {
			d.restoreAnchor = ""
		}
	}
	if report.HasBody {
		if !detailView || f.reader == nil || d.detailTexts[diagnosticSectionKey(d.detailSection)] != f.reader || report.Body.Identity != detail.ReaderToken || report.Body.Version != detail.ReaderVersion {
			return fmt.Errorf("日志正文实例已变化")
		}
		d.nativeReaderKey, d.nativeReaderSection, d.nativeReaderRecord, d.nativeReaderVersion = detail.ReaderToken, diagnosticSectionKey(d.detailSection), diagnosticKey(d.detail), detail.ReaderVersion
		if err := a.installDiagnosticComponentReading(report.Body); err != nil {
			return err
		}
	}
	if report.FocusConsumed != 0 && report.FocusConsumed == a.readerFocus.Serial && a.readerFocus.Token == detail.ReaderToken {
		a.readerFocus.Token, a.readerFocus.Kind = "", ""
	}
	expected, readerVersion := v.Token, detail.ReaderVersion
	for _, action := range report.Actions {
		if action.Scene != v.Scene || action.Token != v.Token || a.diagnosticConsoleToken() != expected {
			return fmt.Errorf("日志界面事件已失效")
		}
		if action.Source != "button" && action.Source != "menu" && action.Source != "shortcut" && action.Source != "internal" {
			return fmt.Errorf("未知日志事件来源")
		}
		id := ""
		args := map[string]any{}
		continued := false
		switch action.Kind {
		case logview.Filter:
			if action.Name != "query" && action.Name != "source" && action.Name != "repository" && action.Name != "kind" && action.Name != "operation" && action.Name != "result" && action.Name != "level" {
				return fmt.Errorf("未知日志筛选字段")
			}
			id = "diagnostics.filter"
			args["projectionToken"] = expected
			args[action.Name] = action.Value
			continued = true
		case logview.Refresh:
			id = "diagnostics.refresh"
			args["projectionToken"] = expected
		case logview.Close:
			id = "diagnostics.close"
			args["projectionToken"] = expected
		case logview.OpenCommands:
			id = "commands.open"
		case logview.Copy, logview.Export:
			id = "diagnostics.copy"
			if action.Kind == logview.Export {
				id = "diagnostics.export"
			}
			args["scope"], args["projectionToken"] = action.Value, expected
			if action.Value == "record" || action.Value == "section" {
				if action.DetailScene != detail.Scene || d.detailEpoch != f.detailEpoch {
					return fmt.Errorf("日志输出已变化")
				}
			}
		case logview.Clean:
			id = "diagnostics.clean"
			args["mode"], args["projectionToken"] = action.Value, expected
		case logview.OpenSettings:
			id = "diagnostics.settings"
		case logview.Follow:
			id = "diagnostics.follow"
			args["enabled"], args["projectionToken"] = action.Enabled, expected
		case logview.ClearFilters:
			id = "diagnostics.filters.clear"
			args["projectionToken"] = expected
		case logview.ClearAssociation:
			id = "diagnostics.filter"
			args["action"], args["task"], args["projectionToken"] = "", "", expected
		case logview.OpenOperations:
			id = "diagnostics.operations"
		case logview.SelectRecord, logview.SelectTask:
			found := false
			for _, row := range f.model.Rows() {
				if row.Key == action.Value && row.Task == (action.Kind == logview.SelectTask) {
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("日志行已失效")
			}
			id = "diagnostics.select"
			if action.Kind == logview.SelectTask {
				id = "diagnostics.task"
			}
			args["target"], args["projectionToken"] = action.Value, expected
		case logview.CloseDetail, logview.Section, logview.Wrap:
			if action.DetailScene != detail.Scene || d.detailEpoch != f.detailEpoch {
				return fmt.Errorf("日志详情已变化")
			}
			args["projectionToken"] = expected
			switch action.Kind {
			case logview.CloseDetail:
				id = "diagnostics.detail.close"
			case logview.Section:
				id = "diagnostics.section"
				args["section"] = action.Value
			case logview.Wrap:
				id = "diagnostics.wrap"
				args["enabled"] = action.Enabled
			}
		case logview.Reader:
			if action.DetailScene != detail.Scene || d.detailEpoch != f.detailEpoch || action.ReaderToken != detail.ReaderToken || action.ReaderVersion != detail.ReaderVersion || d.readerVersion != readerVersion || f.readerArgs.ProjectionToken == "" {
				return fmt.Errorf("日志阅读目标已变化")
			}
			intent := action.Reader
			id = "reader.control"
			args = map[string]any{"scope": "diagnostic", "target": "source", "source": f.readerArgs.Source, "projectionToken": f.readerArgs.ProjectionToken, "mode": intent.Mode}
			if intent.HasQuery {
				args["query"] = intent.Query
			}
			if intent.HasLine {
				args["line"] = intent.Line
			}
			if intent.Direction != "" {
				args["direction"] = intent.Direction
			}
			if intent.Option != "" {
				if intent.Option != "caseSensitive" && intent.Option != "wholeWord" && intent.Option != "regexp" && intent.Option != "inSelection" {
					return fmt.Errorf("未知查找选项")
				}
				args[intent.Option] = intent.Enabled
			}
			continued = intent.Mode == "find.edit" || intent.Mode == "goto"
		case logview.Cancel:
			id = "diagnostics.cancel"
		default:
			return fmt.Errorf("未知日志语义事件")
		}
		raw, err := json.Marshal(args)
		if err != nil {
			return err
		}
		result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: id, Arguments: raw, Source: action.Source})
		if result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
		if !continued || result.Status != "completed" {
			return nil
		}
		expected, readerVersion = a.diagnosticConsoleToken(), d.readerVersion
	}
	return nil
}
func (a *App) diagnosticsView(c *ui.Context) {
	if a.diagnostic.open {
		if a.logUI == nil {
			a.logUI = logui.New()
		}
		a.bindDiagnosticServices(c)
		frame := a.logProjection(c)
		report := a.logUI.Console(c, frame.model)
		a.diagnostic.readingScene = frame.model.Values().Scene
		if err := a.consumeLogReport(frame, report, false); err != nil {
			a.error = err.Error()
		}
	}
	a.diagnosticDetailView(c)
}
func (a *App) diagnosticDetailView(c *ui.Context) {
	if !a.diagnostic.detailOpen {
		return
	}
	if a.logUI == nil {
		a.logUI = logui.New()
	}
	a.bindDiagnosticServices(c)
	frame := a.logProjection(c)
	report := a.logUI.Detail(c, frame.model)
	if err := a.consumeLogReport(frame, report, true); err != nil {
		a.error = err.Error()
	}
	if a.diagnostic.detailOpen {
		if native, ok := a.diagnosticNativeBody(); ok {
			detail := frame.model.Detail()
			a.registerNativeKeyboard("diagnostic/detail/"+a.diagnostic.detailSection, "log", detail.Scene, "", native.Identity, native.Version)
		}
	}
}
