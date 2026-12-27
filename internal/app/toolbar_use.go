package app

// Cross-feature coordination. Record toolbar use with the command that committed its visible
// effect.

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/logs"
	"xggit/internal/feature/settings"
)

// Only an actual eligible opening/refresh publication may request learning.
// A handler call, acceptance, query, close or restoration is not a use fact.
func toolbarUseEffect(id string, effect cmdkernel.Effect) bool {
	opener := settings.OpenerOf(id)
	if opener == nil {
		return false
	}
	if opener.Panel == "diagnostics" {
		console := logs.ConsoleFact.In(effect.After)
		return (effect.Kind == "log.console.opened" || effect.Kind == "log.console.refreshed") && console != nil && console.Open
	}
	panel := feature.PanelFact.In(effect.After)
	return (effect.Kind == "panel.opened" || effect.Kind == "panel.refreshed" || effect.Kind == "catalog.panel.changed") && panel != nil && panel.Panel == opener.Panel && panel.Visible
}

func (a *App) coordinateToolbarUse(e *cmdexec.Execution, effect cmdkernel.Effect) {
	if e == nil || panelsOf(e) == nil || panelsOf(e).toolbarRecorded || !e.Kernel.CheckContext() || !toolbarUseEffect(e.Result.CommandID, effect) {
		return
	}
	// Arm before persistence/publication: nested companion receipts cannot learn
	// twice, and later callbacks cannot retry a failed save without user intent.
	panelsOf(e).toolbarRecorded = true
	values, used, ok := settings.Learn(a.prefs.Values, e.Result.CommandID)
	if !ok {
		return
	}
	if err := e.Kernel.RequireEffects(used.Kind); err != nil {
		e.Fail("missing_effect_contract", err.Error())
		a.commandContentFailure(err)
		return
	}
	next := a.prefs
	next.Values = values
	if err := a.persistPrefs(next); err != nil {
		e.Fail("settings_save_failed", fmt.Sprintf("保存设置失败：%s", err))
		a.commandContentFailure(err)
		return
	}
	if err := e.Kernel.CommitGuard(cmdkernel.Guard{}, cmdkernel.Guard{}, []cmdkernel.Effect{used}, func() cmdkernel.StateToken { a.installPreferences(next); return a.uiStateToken() }); err != nil {
		a.commandContentFailure(err)
	}
}
