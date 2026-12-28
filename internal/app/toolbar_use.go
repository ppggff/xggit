package app

// Cross-feature coordination. Record toolbar use with the command that committed its visible
// effect.

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/settings"
)

func (a *App) coordinateToolbarUse(e *cmdexec.Execution, effect cmdkernel.Effect, consoleOpen bool) {
	if e == nil || panelsOf(e) == nil || panelsOf(e).toolbarRecorded || !e.Kernel.CheckContext() || !settings.UseEffect(e.Result.CommandID, effect, consoleOpen) {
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
