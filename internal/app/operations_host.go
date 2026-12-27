package app

// Native mount. Present operations and undo feedback and consume actions from the displayed
// panel.

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"

	"xggit/internal/feature/operations"
	"xggit/internal/operationsui"
	"xggit/internal/operationsview"
)

// operationsFrame is the history as one frame offers it, with the repository
// that its undo and redo belong to.
type operationsFrame struct {
	operations.Panel
	owner *session
	epoch uint64
}

func (a *App) operationsPanel(c *ui.Context) operationsFrame {
	paint, theme := a.paint(c), c.Theme()
	t := func(key string) string { return localize(c.Locale(), key) }
	f := operations.Frame{
		Text: t, NoRowHover: a.prefs.NoListHover("operations"), QueryLifetime: a.textLifetime("operations/filter"),
		Style: operations.Style{
			MenuDecorated: paint.Decorated("action.border"), MenuBorder: paint.Widget("action.border"),
			InputDecorated: paint.Decorated("input.border"), InputBorder: paint.Widget("input.border"),
		},
		Colors: operations.Colors{Running: logColor(theme, "info"), Failed: logColor(theme, "error"), Partial: logColor(theme, "warn"), Succeeded: logColor(theme, "success"), Other: theme.TextMuted},
	}
	for _, name := range []string{"close", "copy"} {
		color := paint.Control(name)
		f.Icons = append(f.Icons, operationsview.Icon{Name: name, Image: appIcons[name], Color: color})
	}
	owner := a.current()
	frame := operationsFrame{owner: owner}
	if owner != nil {
		frame.epoch = owner.commandEpoch
	}
	f.Undo, f.Redo = a.operationsInverse(owner, false, t), a.operationsInverse(owner, true, t)
	if owner != nil && owner.repo != nil {
		f.Owner = t("当前仓库") + " · " + repositoryLabels(a.sessions)[owner]
		f.Notice = t(a.undoNotice(owner))
	}
	frame.Panel = a.operations.Panel(a.operationsHost(), f)
	return frame
}

// operationsInverse is a step back or forward as the history offers it.
func (a *App) operationsInverse(owner *session, redo bool, text operations.Text) operationsview.Inverse {
	cmd, reason := a.undoReady(owner, redo)
	name, kind := "撤销", "undo"
	if redo {
		name, kind = "重做", "redo"
	}
	label, epoch := text(name), uint64(0)
	switch {
	case cmd.group != nil:
		label = fmt.Sprintf("%s · %s · %d/%d", label, cmd.group.Name, owner.undo.GroupRemaining(redo), cmd.group.Count)
	case cmd.kind == "favorite":
		done := "favorite-add"
		if cmd.wasStarred {
			done = "favorite-remove"
		}
		label += " · " + operations.Kind(done, text) + " · " + operations.Favorite(cmd.bookmark).Name()
	case cmd.kind != "":
		label += " · " + operations.Kind(cmd.kind, text)
	}
	v := operationsview.Inverse{Label: label, Reason: text(reason), Enabled: reason == ""}
	if owner != nil {
		epoch = owner.commandEpoch
		if owner.repo != nil {
			v.Token = a.undoState(owner).Token
		}
	}
	v.Identity = fmt.Sprintf("%p:%d:%s", owner, epoch, kind)
	return v
}

// undoNotice says why the repository cannot step back or forward.
func (a *App) undoNotice(owner *session) string {
	if owner.undoRun.notice != "" {
		return owner.undoRun.notice
	}
	for _, redo := range []bool{false, true} {
		if cmd, why := a.undoReady(owner, redo); cmd.kind != "" && why != "" {
			return why
		}
	}
	return ""
}

func (a *App) consumeOperations(f operationsFrame, report operationsui.Report) error {
	h, p := a.operationsHost(), f.Panel
	if err := a.operations.Check(h, p); err != nil {
		return err
	}
	for _, input := range report.Inputs {
		if input.Key != "operations/filter" {
			return fmt.Errorf("未知操作历史输入")
		}
		a.registerNativeInput(input.Key, input.Element)
	}
	if err := a.operations.Install(report.Reading); err != nil {
		return err
	}
	for _, action := range report.Actions {
		if !slices.Contains([]string{"button", "menu", "internal"}, action.Source) {
			return fmt.Errorf("未知操作历史事件来源")
		}
		if action.Inverse != "" && (f.owner == nil || a.current() != f.owner || f.owner.commandEpoch != f.epoch || a.undoState(f.owner).Token != action.Inverse) {
			return fmt.Errorf("原逆向仓库已变化")
		}
		chosen, err := a.operations.Resolve(h, p, action)
		if err != nil {
			return err
		}
		result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: chosen.Command, Arguments: chosen.Arguments, Source: action.Source})
		if result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
		if result.Status != "completed" {
			return nil
		}
		if chosen.Step != "" {
			a.operations.Undone(h, chosen.Step)
		}
		if !chosen.Continues {
			return nil
		}
		a.operations.Next(h, &p)
	}
	return nil
}

func (a *App) operationsView(c *ui.Context) {
	if !a.operations.State.Open() {
		return
	}
	if a.operationsUI == nil {
		a.operationsUI = operationsui.New()
		a.operations.Mount(a.operationsUI)
	}
	a.bindClipboard(c)
	f := a.operationsPanel(c)
	report := a.operationsUI.Render(c, f.Model)
	a.operations.Drawn(f.Panel)
	if err := a.consumeOperations(f, report); err != nil {
		a.reportError(err.Error())
	}
}
