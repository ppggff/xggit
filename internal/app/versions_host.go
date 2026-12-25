package app

import (
	"encoding/json"
	"fmt"

	"github.com/egoist/mygo/ui"

	"xggit/internal/feature/versions"
	"xggit/internal/navigationui"
	"xggit/internal/navigationview"
)

func (a *App) versionsView(c *ui.Context) {
	if !a.versions.State.Open() {
		return
	}
	if a.navigationUI == nil {
		a.navigationUI = navigationui.New()
	}
	frame := a.versionsFrame(c)
	report := a.navigationUI.FilePicker(c, frame)
	a.navigationFilePickerScene = frame.Values().FilePicker.Scene
	if err := a.consumeVersions(frame, report); err != nil {
		a.error = err.Error()
	}
}

func (a *App) versionsFrame(c *ui.Context) navigationview.Snapshot {
	t := func(key string) string { return localize(c.Locale(), key) }
	look := versions.Look{Short: a.short, NoRowHover: a.prefs.NoListHover("version-files"), CommandsOpen: a.commands.panel.open}
	frame := navigationFrame{}
	a.navigationPresentation(c, &frame, navigationview.Values{FilePicker: a.versions.Window(a.versionsHost(), t, look)})
	return frame.model
}

// consumeVersions runs what the controls ask for, one after the other. What was
// typed in a frame comes before the button that was pressed in it.
func (a *App) consumeVersions(drawn navigationview.Snapshot, report navigationui.Report) error {
	h, frame := a.versionsHost(), drawn.Values().FilePicker
	if err := a.versions.Check(h, frame, report); err != nil {
		return err
	}
	for _, input := range report.Inputs {
		a.registerNativeInput(input.Key, input.Element)
	}
	a.versions.Install(report)
	token := frame.Token
	for _, action := range report.Actions {
		order, err := a.versions.Order(h, frame, token, action)
		if err != nil || order.Command == "" {
			return err
		}
		data, err := json.Marshal(order.Arguments)
		if err != nil {
			return err
		}
		result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: order.Command, Arguments: data, Source: action.Source})
		if result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
		if !order.Continues || result.Status != "completed" {
			return nil
		}
		token = a.versions.Token(h)
	}
	return nil
}

// releaseVersions lets go of a window that is no longer drawn.
func (a *App) releaseVersions() {
	h := a.versionsHost()
	if a.versions.Scene(h) == a.navigationFilePickerScene {
		return
	}
	a.versions.Capture(h)
	a.navigationUI.Release(a.navigationFilePickerScene)
	a.navigationFilePickerScene = ""
}

func (a *App) restoreVersions(saved versions.Saved) {
	a.versions.Restore(a.versionsHost(), saved)
	a.retireFileChoices(nil)
}
