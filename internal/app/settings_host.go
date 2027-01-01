package app

// Native mount. Project the settings frame and consume its reports and task cancellations.

import (
	"encoding/json"
	"fmt"
	"xggit/internal/automation"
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
	check := commandSummaryFor("updates.check")
	in.Updates = settings.Updates{Last: a.updates.LatestCheck(), Checking: a.updates.Task().Busy && !a.updates.State.Installing(), Unusable: a.summaryDisabled(check, commandInput{})}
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
	instance, _ := a.cliInstance()
	server := a.automation.server
	var state automation.ReportState
	var report automation.UsageReport
	if a.cliReportVisible() {
		state, report = server.ReportPreview()
	} else {
		state = server.ReportState()
	}
	return settings.CLIObservation{Version: settingsview.ReportVersion(state.Version), Path: cli.Path(), Instance: instance, Problem: a.automation.err, Running: server != nil,
		Recording: state.Usage, Listening: state.Feedback, Calls: state.Calls, Notes: state.Notes}.Describe(a.tr, text, a.cliReportVisible, func() string { return cli.ReportPreview(report, a.tr) })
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
		request := UICommandRequest{Version: UICommandSchema, ID: order.Command, Source: action.Source, Arguments: raw}
		if action.UsesReport() {
			version := automation.ReportVersion(v.CLIReportVersion)
			if version != a.automation.server.ReportState().Version {
				return a.reportErrorFor(automation.ErrReportChanged)
			}
			request = request.withReport(bindReport(version))
		}
		if result := a.ExecuteUICommand(request); result.Error != nil {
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
