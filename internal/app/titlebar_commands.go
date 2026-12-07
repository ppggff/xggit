package app

import (
	"fmt"
	"strconv"

	"xggit/internal/titlebar"
)

type titlebarSettingsIntent struct {
	id, key       string
	before, after titlebar.Configuration
	next          prefs
}
type commandKernelToolbarUse struct {
	CommandID string `json:"commandId"`
	Count     uint32 `json:"count"`
	Last      uint64 `json:"last"`
	Key       string `json:"key"`
}

func titlebarSettingsCommand(id string) bool {
	return id == "activity.configure" || id == "toolbar.configure"
}
func titlebarConfiguration(p prefs) titlebar.Configuration {
	return titlebar.Configuration{Slots: titlebar.SlotCount(p.ToolbarSlots), Motion: !p.ActivityMotionDisabled}
}
func withTitlebarConfiguration(p prefs, v titlebar.Configuration) prefs {
	p.ToolbarSlots = v.Slots
	p.ActivityMotionDisabled = !v.Motion
	return p
}
func (a *App) titlebarSettingsToken() string {
	return "titlebar:" + a.commandRun() + ":" + preferenceKey(titlebarConfiguration(a.prefs))
}

func (a *App) resolveTitlebarSettings(id string, args uiCommandArgs) (*auxiliaryIntent, error) {
	if a.closing || !titlebarSettingsCommand(id) {
		return nil, fmt.Errorf("标题栏设置命令不可用")
	}
	if args.ProjectionToken != "" && args.ProjectionToken != a.titlebarSettingsToken() {
		return nil, fmt.Errorf("标题栏设置已变化，请重新查询")
	}
	change := titlebar.Change{}
	if id == "activity.configure" {
		if args.Enabled == nil {
			return nil, fmt.Errorf("请提供动画开关")
		}
		change.SetMotion, change.Motion = true, *args.Enabled
	} else {
		n, err := strconv.Atoi(args.Count)
		if err != nil {
			return nil, fmt.Errorf("快捷入口数必须在 0 到 5 之间")
		}
		change.SetSlots, change.Slots = true, n
	}
	before := titlebarConfiguration(a.prefs)
	after, err := titlebar.Configure(before, change)
	if err != nil {
		return nil, err
	}
	v := &titlebarSettingsIntent{id: id, key: preferenceKey(a.prefs), before: before, after: after, next: withTitlebarConfiguration(a.prefs, after)}
	return &auxiliaryIntent{titlebar: v, before: commandKernelTarget{Titlebar: &v.before}, after: commandKernelTarget{Titlebar: &v.after}}, nil
}

func (a *App) applyTitlebarSettings(e *uiCommandExecution, v *titlebarSettingsIntent) error {
	if e == nil || e.kernel == nil || !e.kernel.checkContext() || v == nil || !titlebarSettingsCommand(e.result.CommandID) || v.id != e.result.CommandID || v.key != preferenceKey(a.prefs) || v.before != titlebarConfiguration(a.prefs) {
		return fmt.Errorf("缺少有效的正式标题栏设置合同")
	}
	e.result.Data = v.before
	if v.before == v.after {
		return nil
	}
	if err := a.persistPrefs(v.next); err != nil {
		e.fail("settings_save_failed", fmt.Sprintf("保存设置失败：%s", err))
		return err
	}
	return e.kernel.commitGuard(commandKernelGuard{}, commandKernelGuard{}, []commandKernelEffect{{Kind: "titlebar.settings.saved", Before: commandKernelTarget{Titlebar: &v.before}, After: commandKernelTarget{Titlebar: &v.after}}}, func() UIStateToken { a.prefs = v.next; e.result.Data = v.after; return a.uiStateToken() })
}

// Only an actual eligible opening/refresh publication may request learning.
// A handler call, acceptance, query, close or restoration is not a use fact.
func toolbarUseEffect(id string, effect commandKernelEffect) bool {
	for _, item := range toolbarPool {
		if id != item.ID {
			continue
		}
		if item.Panel == "diagnostics" {
			return (effect.Kind == "log.console.opened" || effect.Kind == "log.console.refreshed") && effect.After.LogConsole != nil && effect.After.LogConsole.Open
		}
		return (effect.Kind == "panel.opened" || effect.Kind == "panel.refreshed" || effect.Kind == "catalog.panel.changed") && effect.After.Auxiliary != nil && effect.After.Auxiliary.Panel == item.Panel && effect.After.Auxiliary.Visible
	}
	return false
}

func (a *App) coordinateToolbarUse(e *uiCommandExecution, effect commandKernelEffect) {
	if e == nil || e.panels == nil || e.panels.toolbarRecorded || !e.kernel.checkContext() || !toolbarUseEffect(e.result.CommandID, effect) {
		return
	}
	// Arm before persistence/publication: nested companion receipts cannot learn
	// twice, and later callbacks cannot retry a failed save without user intent.
	e.panels.toolbarRecorded = true
	uses, ok := titlebar.Learn(toolbarCommandIDs(), a.prefs.ToolbarUsage, e.result.CommandID)
	if !ok {
		return
	}
	if err := e.kernel.requireEffects("titlebar.usage.saved"); err != nil {
		e.fail("missing_effect_contract", err.Error())
		a.commandContentFailure(err)
		return
	}
	next := a.prefs
	next.ToolbarUsage = uses
	if err := a.persistPrefs(next); err != nil {
		e.fail("settings_save_failed", fmt.Sprintf("保存设置失败：%s", err))
		a.commandContentFailure(err)
		return
	}
	beforeUse, afterUse := a.prefs.ToolbarUsage[e.result.CommandID], uses[e.result.CommandID]
	before := commandKernelToolbarUse{CommandID: e.result.CommandID, Count: beforeUse.Count, Last: beforeUse.Last, Key: preferenceKey(a.prefs.ToolbarUsage)}
	after := commandKernelToolbarUse{CommandID: e.result.CommandID, Count: afterUse.Count, Last: afterUse.Last, Key: preferenceKey(uses)}
	if err := e.kernel.commitGuard(commandKernelGuard{}, commandKernelGuard{}, []commandKernelEffect{{Kind: "titlebar.usage.saved", Before: commandKernelTarget{ToolbarUse: &before}, After: commandKernelTarget{ToolbarUse: &after}}}, func() UIStateToken { a.prefs = next; return a.uiStateToken() }); err != nil {
		a.commandContentFailure(err)
	}
}
