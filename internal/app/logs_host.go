package app

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/logs"
	"xggit/internal/feature/operations"
	"xggit/internal/logui"
	"xggit/internal/logview"
)

func (a *App) logsPanel(c *ui.Context) logs.Panel {
	paint := a.paint(c)
	f := logs.Frame{
		Locale: c.Locale(), Text: func(key string) string { return localize(c.Locale(), key) },
		Task: func(operation string) string {
			return operations.Task(operation, func(key string) string { return localize(c.Locale(), key) })
		},
		NoRowHover: a.prefs.NoListHover("diagnostics"), QueryLifetime: a.textLifetime("diagnostic/query"),
		Style: logview.Style{
			MenuDecorated: paint.Decorated("action.border"), InputDecorated: paint.Decorated("input.border"),
			MenuBorder: paint.Widget("action.border"), InputBorder: paint.Widget("input.border"),
		},
		Colors: logs.Colors{Error: logColor(c.Theme(), "error"), Warning: logColor(c.Theme(), "warn"), Running: logColor(c.Theme(), "info"), Success: logColor(c.Theme(), "success"), Other: c.Theme().TextMuted},
		Theme:  *a.colors.Code(c.Theme()),
	}
	for _, name := range []string{"code", "refresh", "copy", "settings", "close", "search", "up", "down"} {
		color := paint.Control(name)
		f.Icons = append(f.Icons, logview.Icon{Name: name, Image: appIcons[name], Color: color})
	}
	if m, err := a.readerMount(cmdexec.Args{Scope: "diagnostic", Target: "source"}); err == nil {
		fields := readerBinding{args: m.args}
		f.Reader = logs.Reader{Token: m.identity, Source: m.args.Source, FindKey: fields.fieldKey("find"), GoToKey: fields.fieldKey("goto")}
		if a.readerFocus.Token == m.identity {
			f.Reader.FocusSerial, f.Reader.FocusKind = a.readerFocus.Serial, a.readerFocus.Kind
		}
	}
	return a.logs.Panel(a.logsHost(), f)
}

func (a *App) consumeLogs(p logs.Panel, report logui.Report, record bool) error {
	h, detail := a.logsHost(), p.Model.Detail()
	if err := a.logs.Check(h, p, record); err != nil {
		return err
	}
	for _, input := range report.Inputs {
		if input.Key != "diagnostic/query" && (input.Key == "" || input.Key != detail.FindKey && input.Key != detail.GoToKey) {
			return fmt.Errorf("未知日志输入组件")
		}
		a.registerNativeInput(input.Key, input.Element)
	}
	if err := a.logs.Install(p, report, record); err != nil {
		return err
	}
	if report.FocusConsumed != 0 && report.FocusConsumed == a.readerFocus.Serial && a.readerFocus.Token == detail.ReaderToken {
		a.readerFocus.Token, a.readerFocus.Kind = "", ""
	}
	for _, action := range report.Actions {
		if !slices.Contains([]string{"button", "menu", "shortcut", "internal"}, action.Source) {
			return fmt.Errorf("未知日志事件来源")
		}
		chosen, err := a.logs.Resolve(h, p, action)
		if err != nil {
			return err
		}
		result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: chosen.Command, Arguments: chosen.Arguments, Source: action.Source})
		if result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
		if !chosen.Continues || result.Status != "completed" {
			return nil
		}
		a.logs.Next(h, &p)
	}
	return nil
}

func (a *App) mountLogs(c *ui.Context) {
	if a.logsUI == nil {
		a.logsUI = logui.New()
		a.logs.Mount(a.logsUI)
	}
	a.bindClipboard(c)
}

func (a *App) logsView(c *ui.Context) {
	if a.logs.State.Open() {
		a.mountLogs(c)
		p := a.logsPanel(c)
		report := a.logsUI.Console(c, p.Model)
		a.logs.Drawn(p)
		if err := a.consumeLogs(p, report, false); err != nil {
			a.error = err.Error()
		}
	}
	a.logRecordView(c)
}

func (a *App) logRecordView(c *ui.Context) {
	if !a.logs.State.DetailOpen() {
		return
	}
	a.mountLogs(c)
	p := a.logsPanel(c)
	if err := a.consumeLogs(p, a.logsUI.Detail(c, p.Model), true); err != nil {
		a.error = err.Error()
	}
	if shown, ok := a.logs.DrawnText(); ok && a.logs.State.DetailOpen() {
		a.registerNativeKeyboard("diagnostic/detail/"+a.logs.State.Section(), "log", p.Model.Detail().Scene, "", shown.Identity, shown.Version)
	}
}

func logColor(t *ui.Theme, kind string) ui.Color {
	light := map[string]string{"info": "#124570", "success": "#0c5028", "warn": "#653600", "error": "#81202e"}
	dark := map[string]string{"info": "#add4ff", "success": "#98e9be", "warn": "#ffdc9c", "error": "#ffb4bb"}
	colors := light
	if t.Dark {
		colors = dark
	}
	if color := colors[kind]; color != "" {
		return ui.Hex(color)
	}
	return t.TextMuted
}
