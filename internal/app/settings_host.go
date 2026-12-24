package app

import (
	"fmt"
	"math"
	"xggit/internal/cmdexec"
	"xggit/internal/settingsui"
	"xggit/internal/settingsview"

	"github.com/egoist/mygo/ui"
)

func (a *App) consumeSettingsReport(frame settingsFrame, report settingsui.Report) error {
	v := frame.model.Values()
	if a.closing || !a.settings || a.settingsSession != v.Session || a.settingsScene() != v.Scene || a.settingsScroll.Version != v.Reading.Version {
		return fmt.Errorf("设置窗口已变化")
	}
	inputs := map[string]bool{settingsview.SearchInputKey: true}
	numbers := map[string]bool{}
	for _, field := range frame.model.Fields() {
		if field.InputKey != "" {
			inputs[field.InputKey] = true
		}
		if field.NumberKey != "" {
			numbers[field.NumberKey] = true
		}
	}
	for _, input := range report.Inputs {
		if !inputs[input.Key] {
			return fmt.Errorf("未知设置输入组件")
		}
		a.registerNativeInput(input.Key, input.Element)
	}
	for _, reading := range report.Numbers {
		if !numbers[reading.Key] {
			return fmt.Errorf("未知设置数字组件")
		}
	}
	if report.HasReading {
		if report.X < 0 || report.Y < 0 || math.IsNaN(float64(report.X)) || math.IsNaN(float64(report.Y)) || math.IsInf(float64(report.X), 0) || math.IsInf(float64(report.Y), 0) {
			return fmt.Errorf("无效设置滚动位置")
		}
		a.settingsScroll.X, a.settingsScroll.Y = report.X, report.Y
	}
	expected := v.FormToken
	for _, action := range report.Actions {
		if action.Scene != v.Scene || action.Token != v.FormToken || a.settingsScene() != v.Scene || a.settingsFormState().Token != expected {
			return fmt.Errorf("设置草稿已变化，请重新查询")
		}
		if action.Kind != settingsui.Edit {
			for _, reading := range report.Numbers {
				a.installSettingsNumberReading(reading.Key, v.Session, reading.Reading)
			}
		}
		id, args := "", cmdexec.Args{}
		switch action.Kind {
		case settingsui.Category, settingsui.Edit, settingsui.Search, settingsui.Reveal:
			id = "settings.edit"
		case settingsui.Apply:
			id = "settings.apply"
		case settingsui.Close:
			id = "panel.close"
			args.Panel = "settings"
		case settingsui.Updates:
			id = "app.updates"
		case settingsui.CheckUpdates:
			if action.Source != "button" || frame.updateCheckToken == "" || v.UpdateCheckReason != "" {
				return fmt.Errorf("更新状态已变化，请重新查询")
			}
			id = "updates.check"
			args.ProjectionToken = frame.updateCheckToken
		case settingsui.Diagnostics:
			id = "diagnostics.open"
		case settingsui.EditTheme:
			id = "theme.editor"
			args.Target = action.Value
		case settingsui.UsageReport:
			id = "automation.report"
			args.Kind = action.Value
		case settingsui.UsageCopy:
			id = "clipboard.copy"
			args.Kind = "cli-usage"
		case settingsui.AgentCopy:
			id = "clipboard.copy"
			args.Kind = "cli-ai"
		case settingsui.AutomationCopy:
			id = "clipboard.copy"
			args.Kind = "cli-connection"
		case settingsui.ProbeGit:
			id = "git.probe"
			// expected advanced only through this report's accepted edit prefix.
			// Probe that published draft, not the frame preceding native input.
			args.Executable = cmdexec.Text(a.settingsDraft.GitExecutable)
		case settingsui.CancelGit:
			if frame.gitCancel == nil || action.Value != frame.gitIdentity {
				return fmt.Errorf("设置任务已变化")
			}
			current := false
			for _, ref := range a.commandJobRefs() {
				if ref.name == "git-configuration" && a.activityJobIdentity(ref) == frame.gitIdentity {
					current = true
					break
				}
			}
			if !current {
				return fmt.Errorf("设置任务已变化")
			}
			a.cancelTaskFromUI(frame.gitCancel)
			return nil
		default:
			return fmt.Errorf("未知设置语义事件")
		}
		source := action.Source
		if source != "button" && source != "menu" && source != "internal" && !(source == "shortcut" && action.Kind == settingsui.Reveal) {
			return fmt.Errorf("未知设置事件来源")
		}
		var result cmdexec.Result
		switch action.Kind {
		case settingsui.Category:
			result = a.submitSettingsEdit(source, settingsEditRequest{Category: action.Value, ProjectionToken: expected})
		case settingsui.Search:
			result = a.submitSettingsEdit(source, settingsEditRequest{Query: &action.Value, ProjectionToken: expected})
		case settingsui.Reveal:
			result = a.submitSettingsEdit(source, settingsEditRequest{Reveal: action.Value, ProjectionToken: expected})
		case settingsui.Edit:
			result = a.submitSettingsEdit(source, settingsEditRequest{Fields: []cmdexec.FormField{{Name: action.Name, Value: action.Value}}, ProjectionToken: expected})
		default:
			result = a.invokeCommand(id, source, args)
		}
		if result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
		if action.Kind != settingsui.Edit {
			return nil
		}
		expected = a.settingsFormState().Token
	}
	for _, reading := range report.Numbers {
		a.installSettingsNumberReading(reading.Key, v.Session, reading.Reading)
	}
	return nil
}
func (a *App) settingsView(c *ui.Context) {
	if !a.settings {
		return
	}
	if a.settingsUI == nil {
		a.settingsUI = settingsui.New()
	}
	frame := a.settingsProjection(c)
	report := a.settingsUI.Render(c, frame.model)
	a.settingsReadingScene = frame.model.Values().Scene
	if err := a.consumeSettingsReport(frame, report); err != nil {
		a.error = err.Error()
	}
}
