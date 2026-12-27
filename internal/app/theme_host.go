package app

// Native mount. Bind theme editor input and file cancellation to the currently rendered
// frame.

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature/theme"
	"xggit/internal/themeui"
	"xggit/internal/themeview"
)

// themeFrame is one drawing of the theme editor.
type themeFrame struct {
	model  themeview.Snapshot
	cancel *UICommandRequest // of the file dialog that is open
}

func (a *App) themeEditorView(c *ui.Context) {
	if !a.themes.State.Open() || a.commandPanel.Open() || a.settings.State.Open() {
		return
	}
	if a.themeUI == nil {
		a.themeUI = themeui.New()
	}
	frame := a.themeFrame(c)
	report := a.themeUI.Render(c, frame.model)
	a.themeReadingScene = frame.model.Values().Scene
	if err := a.consumeThemeReport(frame, report); err != nil {
		a.reportError(err.Error())
	}
}

func (a *App) themeFrame(c *ui.Context) themeFrame {
	text := func(key string) string { return localize(c.Locale(), key) }
	f := themeFrame{cancel: a.jobCancelRequest(a.chooserSlot())}
	job := themeview.Job{Label: text("读取中…"), Error: jobErrorFor(c, a.chooserSlot()), Detail: a.chooseJob.Err, Busy: a.chooseJob.Busy, CanCancel: f.cancel != nil}
	if f.cancel != nil {
		job.Identity = cmdkernel.Key(f.cancel)
	}
	f.model = a.themes.Window(a.themeHost(), theme.WindowInput{Text: text, Dark: c.Theme().Dark, Job: job})
	return f
}

// consumeThemeReport runs what the controls ask for, one after the other. The
// rest is left out once one of them has changed what the window edits.
func (a *App) consumeThemeReport(f themeFrame, report themeui.Report) error {
	h := a.themeHost()
	if err := a.themes.Belongs(h, f.model, report.Reading); err != nil {
		return err
	}
	for _, input := range report.Inputs {
		if !slices.Contains(theme.Inputs, input.Key) {
			return fmt.Errorf("未知主题输入")
		}
		a.registerNativeInput(input.Key, input.Element)
	}
	a.themes.Scrolled(report.Reading)
	expected := f.model.Values().Token
	for _, action := range report.Actions {
		order, ok, err := a.themes.Order(h, f.model, expected, action)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		if order.Command == "" {
			return a.cancelThemeFile(f, action.Value)
		}
		raw, err := json.Marshal(order.Arguments)
		if err != nil {
			return err
		}
		result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: order.Command, Arguments: raw, Source: action.Source})
		if result.Error != nil {
			a.themes.Refused(h, result.Error.Message)
			return fmt.Errorf("%s", result.Error.Message)
		}
		a.themes.Refused(h, "")
		if result.Status != "completed" {
			return nil
		}
		if order.Focus {
			a.themes.Focus()
		}
		if !order.Continues {
			return nil
		}
		expected = a.draftFormState("theme", "").Token
	}
	return nil
}

func (a *App) cancelThemeFile(f themeFrame, identity string) error {
	if f.cancel == nil || identity != f.model.Values().Job.Identity || cmdkernel.Key(a.jobCancelRequest(a.chooserSlot())) != identity {
		return fmt.Errorf("主题任务已变化")
	}
	if result := a.ExecuteUICommand(*f.cancel); result.Error != nil {
		return fmt.Errorf("%s", result.Error.Message)
	}
	return nil
}
