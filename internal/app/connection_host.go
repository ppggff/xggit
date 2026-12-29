package app

// Native mount. Build the Git and SSH forms from the current frame and consume their reports.

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdexec"
	"xggit/internal/colors"
	"xggit/internal/connectionform"
	"xggit/internal/connectionui"
	"xggit/internal/connectionview"
	"xggit/internal/feature/connections"
)

// connectionFrame is one drawing of a window about connections: opening a
// repository, the SSH window or the management of the catalog.
type connectionFrame struct {
	model   connectionview.Snapshot
	run     string
	jobs    map[string]UICommandRequest
	inputs  []string                                                                       // besides those of the fields
	current func() error                                                                   // why what it shows has gone
	tokens  func() connectionform.Tokens                                                   // as they are now
	order   func(connectionform.Tokens, connectionui.Action) (connectionform.Order, error) // what a control asks for
	reading func(connectionview.Reading) error                                             // nil when the window keeps none
	ran     func(id string, result cmdexec.Result)                                         // nil, or told about each command
}

func (a *App) connectionStyle(c *ui.Context) connectionview.Style {
	paint := a.paint(c)
	return connectionview.Style{LinkText: colors.Link(c.Theme()), MenuDecorated: paint.Decorated("action.border"), InputDecorated: paint.Decorated("input.border"), PrimaryDecorated: paint.Decorated("primary"), MenuBorder: paint.Widget("action.border"), InputBorder: paint.Widget("input.border"), Primary: paint.Widget("primary.background"), PrimaryHover: paint.Widget("primary.hover"), PrimaryPressed: paint.Widget("primary.pressed"), PrimaryText: paint.Widget("primary.text")}
}

// connectionForm starts the drawing of such a window.
func (a *App) connectionForm(c *ui.Context) (*connectionform.Builder, connectionview.Values) {
	b := connectionform.NewBuilder(func(key string) string { return localize(c.Locale(), key) }, a.textLifetime)
	return b, connectionview.Values{NoRowHover: a.prefs.NoListHover("repositories"), Style: a.connectionStyle(c), Available: a.catalog.Store() != nil, PanelToken: a.catalogToken()}
}

func (a *App) connectionIcons(c *ui.Context) []connectionview.Icon {
	icons := []connectionview.Icon{}
	for _, name := range []string{"plus", "close"} {
		color := a.paint(c).Control(name)
		icons = append(icons, connectionview.Icon{Name: name, Image: appIcons[name], Color: color})
	}
	return icons
}

// connectionJob shows a task with the request that cancels it.
func (a *App) connectionJob(c *ui.Context, f *connectionFrame, name string, j *cmdexec.Slot) connectionview.Job {
	value := connectionview.Job{Busy: j.Busy, Error: jobErrorFor(c, j), ErrorDetail: j.Err}
	identity, cancel := a.namedTask(name)
	if value.Identity = identity; cancel != nil {
		value.Cancel, f.jobs[identity] = true, *cancel
	}
	return value
}

func (a *App) connectionComponent() *connectionui.Runtime {
	if a.connectionUI == nil {
		a.connectionUI = connectionui.New()
	}
	return a.connectionUI
}

// sshFrame draws the window of the connections feature.
func (a *App) sshFrame(c *ui.Context) connectionFrame {
	f := connectionFrame{run: a.commandRun(), jobs: map[string]UICommandRequest{}}
	session := a.connections.State.Session()
	b, v := a.connectionForm(c)
	v.Scene = fmt.Sprintf("%s:ssh:%d", f.run, session)
	v.RowsToken = a.catalog.RowsToken(f.run)
	_, testing := a.connections.Slots()
	window := a.connections.Window(b, v, connections.WindowInput{
		Servers: connections.Known(a.prefs.SSHProfiles), Token: a.draftFormState("ssh", "").Token, Opening: a.openJob.Busy,
		Testing: a.connectionJob(c, &f, "ssh-probe", testing), Open: a.connectionJob(c, &f, "open-repository", a.repositoryOpenSlot()),
	}, a.connectionIcons(c))
	f.model = window.Model
	f.current = func() error {
		if s := a.connections.State; !s.Open() || s.Session() != session {
			return fmt.Errorf("SSH 窗口已变化")
		}
		return nil
	}
	f.tokens = func() connectionform.Tokens {
		return connectionform.Tokens{Draft: a.draftFormState("ssh", "").Token}
	}
	f.order = func(tokens connectionform.Tokens, action connectionui.Action) (connectionform.Order, error) {
		return window.Order(a.connections.State.Form(), tokens, action)
	}
	return f
}

func (a *App) sshOpenView(c *ui.Context) {
	if !a.connections.State.Open() {
		return
	}
	frame := a.sshFrame(c)
	report := a.connectionComponent().SSH(c, frame.model)
	if err := a.consumeConnectionReport(frame, report); err != nil {
		a.reportError(err.Error())
	}
}

// consumeConnectionReport runs what the controls of a window ask for, as long as
// they belong to what is there now.
func (a *App) consumeConnectionReport(f connectionFrame, report connectionui.Report) error {
	if a.closing || a.commandRun() != f.run {
		return fmt.Errorf("应用现场已变化")
	}
	events, err := connectionform.Begin(f.model, f.current)
	if err != nil {
		return err
	}
	if len(report.Inputs) > 0 {
		keys := connectionform.InputKeys(f.model, f.inputs)
		for _, input := range report.Inputs {
			if !slices.Contains(keys, input.Key) {
				return fmt.Errorf("未知连接输入组件")
			}
			a.registerNativeInput(input.Key, input.Element)
		}
	}
	if report.HasReading {
		if err := connectionform.RecordReading(report.Reading, f.reading); err != nil {
			return err
		}
	}
	for _, action := range report.Actions {
		next, err := events.Next(action, f.tokens, f.order)
		if err != nil {
			return err
		}
		if next.Cancel {
			return a.cancelConnectionJob(f, next.Job)
		}
		result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: next.Command, Arguments: next.Arguments, Source: next.Source})
		if f.ran != nil {
			f.ran(next.Command, result)
		}
		if result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
		if !events.Advance(next, result.Status, f.tokens) {
			return nil
		}
	}
	return nil
}

func (a *App) cancelConnectionJob(f connectionFrame, identity string) error {
	request, ok := f.jobs[identity]
	if !ok {
		return fmt.Errorf("原任务已失效")
	}
	if !a.taskRuns(identity) {
		return fmt.Errorf("任务已变化")
	}
	a.cancelTaskFromUI(&request)
	return nil
}
