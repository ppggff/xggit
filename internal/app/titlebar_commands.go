package app

import (
	"fmt"
	"strconv"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/logs"
	"xggit/internal/titlebar"
)

var titlebarFact = cmdkernel.NewFact[titlebar.Configuration](80, "titlebar")

type toolbarUseSummary struct {
	CommandID string `json:"commandId"`
	Count     uint32 `json:"count"`
	Last      uint64 `json:"last"`
	Key       string `json:"key"`
}

var toolbarUseFact = cmdkernel.NewFact[toolbarUseSummary](90, "toolbarUse")

type titlebarSettingsIntent struct {
	id, key       string
	before, after titlebar.Configuration
	next          prefs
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
	return "titlebar:" + a.commandRun() + ":" + cmdkernel.Key(titlebarConfiguration(a.prefs))
}

func (a *App) resolveTitlebarSettings(id string, args cmdexec.Args) (*auxiliaryIntent, error) {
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
	v := &titlebarSettingsIntent{id: id, key: cmdkernel.Key(a.prefs), before: before, after: after, next: withTitlebarConfiguration(a.prefs, after)}
	return &auxiliaryIntent{titlebar: v, before: cmdkernel.Target{Facts: cmdkernel.Facts{titlebarFact.Of(&v.before)}}, after: cmdkernel.Target{Facts: cmdkernel.Facts{titlebarFact.Of(&v.after)}}}, nil
}

func (a *App) applyTitlebarSettings(e *cmdexec.Execution, v *titlebarSettingsIntent) error {
	if e == nil || e.Kernel == nil || !e.Kernel.CheckContext() || v == nil || !titlebarSettingsCommand(e.Result.CommandID) || v.id != e.Result.CommandID || v.key != cmdkernel.Key(a.prefs) || v.before != titlebarConfiguration(a.prefs) {
		return fmt.Errorf("缺少有效的正式标题栏设置合同")
	}
	e.Result.Data = v.before
	if v.before == v.after {
		return nil
	}
	if err := a.persistPrefs(v.next); err != nil {
		e.Fail("settings_save_failed", fmt.Sprintf("保存设置失败：%s", err))
		return err
	}
	return e.Kernel.CommitGuard(cmdkernel.Guard{}, cmdkernel.Guard{}, []cmdkernel.Effect{{Kind: "titlebar.settings.saved", Before: cmdkernel.Target{Facts: cmdkernel.Facts{titlebarFact.Of(&v.before)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{titlebarFact.Of(&v.after)}}}}, func() cmdkernel.StateToken { a.prefs = v.next; e.Result.Data = v.after; return a.uiStateToken() })
}

// Only an actual eligible opening/refresh publication may request learning.
// A handler call, acceptance, query, close or restoration is not a use fact.
func toolbarUseEffect(id string, effect cmdkernel.Effect) bool {
	for _, item := range toolbarPool {
		if id != item.ID {
			continue
		}
		if item.Panel == "diagnostics" {
			return (effect.Kind == "log.console.opened" || effect.Kind == "log.console.refreshed") && logs.ConsoleFact.In(effect.After) != nil && logs.ConsoleFact.In(effect.After).Open
		}
		return (effect.Kind == "panel.opened" || effect.Kind == "panel.refreshed" || effect.Kind == "catalog.panel.changed") && feature.PanelFact.In(effect.After) != nil && feature.PanelFact.In(effect.After).Panel == item.Panel && feature.PanelFact.In(effect.After).Visible
	}
	return false
}

func (a *App) coordinateToolbarUse(e *cmdexec.Execution, effect cmdkernel.Effect) {
	if e == nil || panelsOf(e) == nil || panelsOf(e).toolbarRecorded || !e.Kernel.CheckContext() || !toolbarUseEffect(e.Result.CommandID, effect) {
		return
	}
	// Arm before persistence/publication: nested companion receipts cannot learn
	// twice, and later callbacks cannot retry a failed save without user intent.
	panelsOf(e).toolbarRecorded = true
	uses, ok := titlebar.Learn(toolbarCommandIDs(), a.prefs.ToolbarUsage, e.Result.CommandID)
	if !ok {
		return
	}
	if err := e.Kernel.RequireEffects("titlebar.usage.saved"); err != nil {
		e.Fail("missing_effect_contract", err.Error())
		a.commandContentFailure(err)
		return
	}
	next := a.prefs
	next.ToolbarUsage = uses
	if err := a.persistPrefs(next); err != nil {
		e.Fail("settings_save_failed", fmt.Sprintf("保存设置失败：%s", err))
		a.commandContentFailure(err)
		return
	}
	beforeUse, afterUse := a.prefs.ToolbarUsage[e.Result.CommandID], uses[e.Result.CommandID]
	before := toolbarUseSummary{CommandID: e.Result.CommandID, Count: beforeUse.Count, Last: beforeUse.Last, Key: cmdkernel.Key(a.prefs.ToolbarUsage)}
	after := toolbarUseSummary{CommandID: e.Result.CommandID, Count: afterUse.Count, Last: afterUse.Last, Key: cmdkernel.Key(uses)}
	if err := e.Kernel.CommitGuard(cmdkernel.Guard{}, cmdkernel.Guard{}, []cmdkernel.Effect{{Kind: "titlebar.usage.saved", Before: cmdkernel.Target{Facts: cmdkernel.Facts{toolbarUseFact.Of(&before)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{toolbarUseFact.Of(&after)}}}}, func() cmdkernel.StateToken { a.prefs = next; return a.uiStateToken() }); err != nil {
		a.commandContentFailure(err)
	}
}
