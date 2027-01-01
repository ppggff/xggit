package app

// Cross-feature coordination. Record toolbar use with the command that committed its visible
// effect.

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/settings"
)

// The opener registry is also the authority for persistent toolbar usage.
func toolbarEffects(id string, outcomes feature.EffectPlan) feature.EffectPlan {
	if settings.OpenerOf(id) != nil {
		return outcomes.After("toolbar", "titlebar.usage.saved")
	}
	return outcomes
}

func (a *App) coordinateToolbarUse(e *cmdexec.Execution, effect cmdkernel.Effect, consoleOpen bool) {
	if e == nil || panelsOf(e) == nil || panelsOf(e).toolbarRecorded || !e.Kernel.CheckContext() || !settings.UseEffect(e.Result.CommandID, effect, consoleOpen) {
		return
	}
	// Arm before persistence/publication: nested companion receipts cannot learn
	// twice, and later callbacks cannot retry a failed save without user intent.
	panelsOf(e).toolbarRecorded = true
	values, used, ok := settings.Learn(a.prefs.Values(), e.Result.CommandID)
	if !ok {
		return
	}
	if err := e.Kernel.RequireRelated("toolbar", used.Kind); err != nil {
		e.Fail("missing_effect_contract", err.Error())
		a.commandContentFailure(err)
		return
	}
	next := a.prefs.WithValues(values)
	if err := a.persistPrefs(next); err != nil {
		e.Fail("settings_save_failed", fmt.Sprintf("保存设置失败：%s", err))
		a.commandContentFailure(err)
		return
	}
	if err := e.Kernel.CommitRelated("toolbar", cmdkernel.Guard{}, cmdkernel.Guard{}, []cmdkernel.Effect{used}, func() cmdkernel.StateToken { a.installPreferences(next); return a.uiStateToken() }); err != nil {
		a.commandContentFailure(err)
	}
}
