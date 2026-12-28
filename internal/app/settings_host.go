package app

// Native mount. Project the settings frame and consume its reports and task cancellations.

import (
	"encoding/json"
	"fmt"
	"xggit/internal/feature/cli"

	"xggit/internal/feature/settings"
	"xggit/internal/settingsui"
	"xggit/internal/settingsview"

	"github.com/egoist/mygo/ui"
)

// settingsFrame is one drawing of the settings window.
type settingsFrame struct {
	model   settingsview.Snapshot
	cancel  *UICommandRequest // of the Git program that is being tried
	updates string            // state of the update check
}

func (a *App) settingsFrame(c *ui.Context) settingsFrame {
	text := func(key string) string { return localize(c.Locale(), key) }
	f := settingsFrame{updates: a.updates.Token(a.commandRun())}
	in := settings.WindowInput{Text: text, Paint: a.paint(c), CLI: a.settingsCLI(text)}
	for _, theme := range a.themeList(c.Locale()) {
		in.Themes = append(in.Themes, settings.Theme{ID: theme.ID, Name: theme.Name})
	}
	check, _ := findCommand("updates.check")
	in.Updates = settings.Updates{Last: a.updates.LatestCheck(), Checking: a.updates.Task().Busy && !a.updates.State.Installing(), Unusable: a.commandDisabled(check)}
	program, git := a.connections.Program(a.prefs.GitExecutable), &in.Program
	task, _ := a.connections.Slots()
	git.Active, git.Verified, git.Candidate, git.Probe = program.Active, program.Verified, program.Candidate, program.Probe
	git.Loading, git.Error, git.Problem = program.Loading, program.Error, jobErrorFor(c, task)
	var identity string
	if identity, f.cancel = a.namedTask("git-configuration"); f.cancel != nil {
		git.Task = identity
	}
	f.model = a.settings.Window(a.settingsHost(), in)
	return f
}

// settingsCLI is what the window says about the connection for xggitctl.
func (a *App) settingsCLI(text func(string) string) settings.CLI {
	v := settings.CLI{Path: cli.Path(), Status: a.tr("已停用")}
	v.Instance, _ = a.cliInstance()
	if a.automation.err != "" {
		v.Status = a.automation.err
	} else if a.automation.server != nil {
		v.Status = a.tr("已启动")
	}
	recording, calls := a.automation.server.UsageState()
	listening, notes := a.automation.server.FeedbackState()
	if recording || listening {
		v.Usage = fmt.Sprintf(text("调用 %d 条 · 反馈 %d 条"), calls, notes)
		if a.cliReportVisible() {
			v.Report = a.cliReportPreview()
		}
	}
	return v
}

func (a *App) settingsView(c *ui.Context) {
	if !a.settings.State.Open() {
		return
	}
	a.ensureSettingsUI()
	frame := a.settingsFrame(c)
	report := a.settingsUI.Render(c, frame.model)
	a.keepSettingsScene(frame.model.Values().Scene)
	if err := a.consumeSettingsReport(frame, report); err != nil {
		a.reportError(err.Error())
	}
}

func (a *App) consumeSettingsReport(f settingsFrame, report settingsui.Report) error {
	h, v := a.settingsHost(), f.model.Values()
	if err := a.settings.Check(h, f.model, report); err != nil {
		return err
	}
	for _, input := range report.Inputs {
		a.registerNativeInput(input.Key, input.Element)
	}
	if report.HasReading {
		a.settings.Scrolled(report.X, report.Y)
	}
	expected := v.FormToken
	for _, action := range report.Actions {
		if err := a.settings.Fits(h, f.model, expected, action); err != nil {
			return err
		}
		order, err := a.settings.Order(f.model, f.updates, expected, action)
		if !order.Continues {
			a.settings.Read(h, v.Session, report.Numbers)
		}
		if err != nil {
			return err
		}
		if order.Command == "" {
			return a.cancelSettingsTask(f, action.Value)
		}
		raw, err := json.Marshal(order.Arguments)
		if err != nil {
			return err
		}
		if result := a.invokeRawCommand(order.Command, action.Source, raw); result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
		if !order.Continues {
			return nil
		}
		expected = a.settings.Token(h)
	}
	a.settings.Read(h, v.Session, report.Numbers)
	return nil
}

func (a *App) cancelSettingsTask(f settingsFrame, identity string) error {
	if f.cancel == nil || identity != f.model.Values().Git.CancelKey || !a.taskRuns(identity) {
		return fmt.Errorf("设置任务已变化")
	}
	a.cancelTaskFromUI(f.cancel)
	return nil
}

func (a *App) ensureSettingsUI() {
	if a.settingsUI == nil {
		a.settingsUI = settingsui.New()
	}
}
func (a *App) keepSettingsScene(scene string) { a.settingsReadingScene = scene }
