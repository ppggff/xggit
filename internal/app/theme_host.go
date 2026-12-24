package app

import (
	"encoding/json"
	"fmt"
	"github.com/egoist/mygo/ui"
	"math"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/themeui"
	"xggit/internal/themeview"
)

func (a *App) consumeThemeReport(f themeFrame, report themeui.Report) error {
	v := f.model.Values()
	if a.closing || a.commandRun() != f.run || cmdkernel.Key(a.prefs) != f.prefsKey || !a.themeEditor.Open || a.themeInputSession != f.inputSession || a.draftFormState("theme", "").Token != v.Token || a.themeEditorScroll.Version != v.Reading.Version {
		return fmt.Errorf("主题编辑会话已变化")
	}
	for _, input := range report.Inputs {
		if input.Key != "theme/name" && input.Key != "theme/query" && input.Key != "theme/hex" {
			return fmt.Errorf("未知主题输入")
		}
		a.registerNativeInput(input.Key, input.Element)
	}
	reading := report.Reading
	if reading.Version != a.themeEditorScroll.Version || reading.X < 0 || reading.Y < 0 || math.IsNaN(float64(reading.X)) || math.IsNaN(float64(reading.Y)) || math.IsInf(float64(reading.X), 0) || math.IsInf(float64(reading.Y), 0) {
		return fmt.Errorf("无效主题阅读位置")
	}
	a.themeEditorScroll.X, a.themeEditorScroll.Y = reading.X, reading.Y
	expected := v.Token
	for _, action := range report.Actions {
		if action.Scene != v.Scene || action.Token != v.Token || a.themeInputSession != f.inputSession || a.draftFormState("theme", "").Token != expected {
			return fmt.Errorf("主题事件已失效")
		}
		if action.Source != "button" && action.Source != "menu" && action.Source != "internal" {
			return fmt.Errorf("未知主题事件来源")
		}
		id := ""
		args := map[string]any{"projectionToken": expected}
		continued, focus := false, false
		switch action.Kind {
		case themeview.Edit:
			if action.Name != "name" && action.Name != "hex" {
				return fmt.Errorf("未知主题字段")
			}
			id = "theme.draft"
			args["projectionToken"] = expected
			args["fields"] = []cmdexec.FormField{{Name: action.Name, Value: action.Value}}
			if action.Role != "" {
				found := false
				for _, row := range f.model.Rows() {
					if row.ID == action.Role {
						found = true
						break
					}
				}
				if !found {
					return fmt.Errorf("主题颜色目标已失效")
				}
				args["role"] = action.Role
			}
			continued = true
		case themeview.Filter:
			id = "theme.filter"
			if action.Name == "current" && action.Value == v.Role && v.Role != "" {
				args["query"] = v.Role
				args["modifiedOnly"] = false
			} else if action.Name == "query" {
				args["query"] = action.Value
			} else if action.Name == "modifiedOnly" {
				args["modifiedOnly"] = action.Enabled
			} else {
				return fmt.Errorf("未知主题筛选")
			}
			continued = true
		case themeview.Group:
			id = "theme.group"
			args["group"] = action.Value
		case themeview.SelectRole:
			id = "theme.role.select"
			args["role"] = action.Role
			focus = true
		case themeview.MoveRole:
			id = "theme.role.move"
			args["direction"] = action.Value
		case themeview.SearchSubmit:
			roles := a.visibleThemeRoles()
			if len(roles) == 0 {
				continue
			}
			role := roles[0].ID
			for _, candidate := range roles {
				if candidate.ID == a.themeEditor.Role {
					role = candidate.ID
					break
				}
			}
			id = "theme.role.select"
			args["role"] = role
			focus = true
		case themeview.Preview:
			id = "theme.preview"
			args["visible"] = action.Enabled
		case themeview.Reset:
			id = "theme.reset"
			if action.Role != "" {
				args["role"] = action.Role
			}
		case themeview.Cancel:
			id = "theme.cancel"
		case themeview.Save:
			id = "theme.save"
		case themeview.Duplicate:
			id = "theme.duplicate"
			if action.Value != "" {
				args["target"] = action.Value
			}
		case themeview.OpenSaved:
			id = "theme.editor"
			args["target"] = action.Value
		case themeview.Import:
			id = "theme.import"
			args["projectionToken"] = expected
		case themeview.Export:
			id = "theme.export"
			args["projectionToken"] = expected
		case themeview.Delete:
			id = "theme.delete"
			args["target"] = action.Value
		case themeview.CancelJob:
			if f.cancel == nil || action.Value != f.cancelIdentity || cmdkernel.Key(a.jobCancelRequest(&a.chooseJob)) != f.cancelIdentity {
				return fmt.Errorf("主题任务已变化")
			}
			result := a.ExecuteUICommand(*f.cancel)
			if result.Error != nil {
				return fmt.Errorf("%s", result.Error.Message)
			}
			return nil
		default:
			return fmt.Errorf("未知主题语义事件")
		}
		raw, err := json.Marshal(args)
		if err != nil {
			return err
		}
		result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: id, Arguments: raw, Source: action.Source})
		if result.Error != nil {
			a.themeNotice = result.Error.Message
			a.themeNoticeToken = expected
			return fmt.Errorf("%s", result.Error.Message)
		}
		a.themeNotice = ""
		if result.Status != "completed" {
			return nil
		}
		if focus {
			a.themeFocusHex++
		}
		if !continued {
			return nil
		}
		expected = a.draftFormState("theme", "").Token
	}
	return nil
}
func (a *App) themeEditorView(c *ui.Context) {
	if !a.themeEditor.Open || a.commands.panel.open || a.settings {
		return
	}
	if a.themeUI == nil {
		a.themeUI = themeui.New()
	}
	frame := a.themeProjection(c)
	report := a.themeUI.Render(c, frame.model)
	a.themeReadingScene = frame.model.Values().Scene
	if err := a.consumeThemeReport(frame, report); err != nil {
		a.error = err.Error()
	}
}
