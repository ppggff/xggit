package app

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdexec"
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
	inputs  []string                                                                 // besides those of the fields
	current func() error                                                             // why what it shows has gone
	tokens  func() connections.Tokens                                                // as they are now
	order   func(connections.Tokens, connectionui.Action) (connections.Order, error) // what a control asks for
	reading func(connectionview.Reading) error                                       // nil when the window keeps none
	ran     func(id string, result cmdexec.Result)                                   // nil, or told about each command
}

func (a *App) connectionStyle(c *ui.Context) connectionview.Style {
	return connectionview.Style{LinkText: dialogLinkColor(c.Theme()), MenuDecorated: widgetDecorated(c, "action.border", a), InputDecorated: widgetDecorated(c, "input.border", a), PrimaryDecorated: widgetDecorated(c, "primary", a), MenuBorder: paletteWidget(c, "action.border", a), InputBorder: paletteWidget(c, "input.border", a), Primary: paletteWidget(c, "primary.background", a), PrimaryHover: paletteWidget(c, "primary.hover", a), PrimaryPressed: paletteWidget(c, "primary.pressed", a), PrimaryText: paletteWidget(c, "primary.text", a)}
}

// connectionForm starts the drawing of such a window.
func (a *App) connectionForm(c *ui.Context) (*connectionform.Builder, connectionview.Values) {
	b := connectionform.NewBuilder(func(key string) string { return localize(c.Locale(), key) }, a.textLifetime)
	return b, connectionview.Values{NoRowHover: a.prefs.noListHover("repositories"), Style: a.connectionStyle(c), Available: a.catalog.store != nil, PanelToken: a.catalogPanelToken()}
}

func (a *App) connectionIcons(c *ui.Context) []connectionview.Icon {
	icons := []connectionview.Icon{}
	for _, name := range []string{"plus", "close"} {
		color := paletteIcon(c, name, a)
		if widgetDecorated(c, "icon", a) {
			color = paletteWidget(c, "icon", a)
		}
		icons = append(icons, connectionview.Icon{Name: name, Image: appIcons[name], Color: color})
	}
	return icons
}

// connectionJob shows a task with the request that cancels it.
func (a *App) connectionJob(c *ui.Context, f *connectionFrame, name string, j *cmdexec.Slot) connectionview.Job {
	value := connectionview.Job{Busy: j.Busy, Error: jobErrorFor(c, j), ErrorDetail: j.Err}
	for _, task := range a.activityJobs() {
		if task.Name != name {
			continue
		}
		value.Identity, value.Cancel = task.Identity, task.Cancel != nil
		if task.Cancel != nil {
			request := *task.Cancel
			request.Arguments = slices.Clone(request.Arguments)
			f.jobs[value.Identity] = request
		}
		break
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
	v.RowsToken = a.catalogRowsToken()
	_, testing := a.connections.Slots()
	window := a.connections.Window(b, v, connections.WindowInput{
		Servers: connections.Known(a.prefs.SSHProfiles), Token: a.draftFormState("ssh", "").Token, Opening: a.openJob.Busy,
		Testing: a.connectionJob(c, &f, "ssh-probe", testing), Open: a.connectionJob(c, &f, "open-repository", &a.openJob),
	}, a.connectionIcons(c))
	f.model = window.Model
	f.current = func() error {
		if s := a.connections.State; !s.Open() || s.Session() != session {
			return fmt.Errorf("SSH 窗口已变化")
		}
		return nil
	}
	f.tokens = func() connections.Tokens {
		return connections.Tokens{Draft: a.draftFormState("ssh", "").Token}
	}
	f.order = func(tokens connections.Tokens, action connectionui.Action) (connections.Order, error) {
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
		a.error = err.Error()
	}
}

// consumeConnectionReport runs what the controls of a window ask for, as long as
// they belong to what is there now.
func (a *App) consumeConnectionReport(f connectionFrame, report connectionui.Report) error {
	v := f.model.Values()
	if a.closing || a.commandRun() != f.run {
		return fmt.Errorf("应用现场已变化")
	}
	if err := f.current(); err != nil {
		return err
	}
	keys := slices.Clone(f.inputs)
	for _, field := range f.model.Fields() {
		if field.InputKey != "" {
			keys = append(keys, field.InputKey)
		}
	}
	for _, input := range report.Inputs {
		if !slices.Contains(keys, input.Key) {
			return fmt.Errorf("未知连接输入组件")
		}
		a.registerNativeInput(input.Key, input.Element)
	}
	if report.HasReading {
		if f.reading == nil {
			return fmt.Errorf("无效仓库管理阅读状态")
		}
		if err := f.reading(report.Reading); err != nil {
			return err
		}
	}
	expected := connections.Tokens{Panel: v.PanelToken, Draft: v.DraftToken}
	selected := "" // once a row is, the editor drawn with it belongs to another entry
	for _, action := range report.Actions {
		if action.Scene != v.Scene || action.PanelToken != v.PanelToken || action.DraftToken != v.DraftToken {
			return fmt.Errorf("连接表单已变化")
		}
		source := action.Source
		if source != "button" && source != "menu" && source != "internal" {
			return fmt.Errorf("未知连接事件来源")
		}
		if now := f.tokens(); now.Panel != expected.Panel {
			return fmt.Errorf("仓库管理已变化，请重新查询")
		} else if now.Draft != expected.Draft {
			return fmt.Errorf("连接草稿已变化，请重新查询")
		}
		if selected != "" && (action.Kind != connectionview.ActivateRow || action.Value != selected) {
			return fmt.Errorf("选择后旧编辑器事件已失效")
		}
		if action.Kind == connectionview.CancelJob {
			return a.cancelConnectionJob(f, action.Value)
		}
		order, err := f.order(expected, action)
		if err != nil {
			return err
		}
		if action.Kind == connectionview.SelectRow {
			selected = action.Value
		}
		data, err := json.Marshal(order.Arguments)
		if err != nil {
			return err
		}
		result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: order.Command, Arguments: data, Source: source})
		if f.ran != nil {
			f.ran(order.Command, result)
		}
		if result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
		if !order.Continues || result.Status != "completed" {
			return nil
		}
		expected = f.tokens()
	}
	return nil
}

func (a *App) cancelConnectionJob(f connectionFrame, identity string) error {
	request, ok := f.jobs[identity]
	if !ok {
		return fmt.Errorf("原任务已失效")
	}
	for _, task := range a.activityJobs() {
		if task.Identity == identity && task.Cancel != nil {
			a.cancelTaskFromUI(&request)
			return nil
		}
	}
	return fmt.Errorf("任务已变化")
}
