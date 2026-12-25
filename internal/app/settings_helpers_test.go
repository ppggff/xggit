package app

import (
	"encoding/json"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/settings"
	"xggit/internal/preferences"
)

// settingsForm is what the settings window edits.
func settingsForm(a *App) preferences.Form { return a.settings.State.Form() }

// changeSettings writes to the window without a command, as if it had been like
// that before.
func changeSettings(a *App, change func(*settings.SavedSettings)) {
	saved := a.settings.State.Save()
	saved.SettingsDraft = saved.SettingsDraft.Clone()
	change(&saved)
	a.settings.State = settings.Restore(saved).WithWindow(saved.Settings, a.settings.State.Session())
}

func editForm(a *App, edit func(*preferences.Form)) {
	changeSettings(a, func(v *settings.SavedSettings) { edit(&v.SettingsDraft) })
}

func showSettings(a *App, open bool) {
	a.settings.State = a.settings.State.WithWindow(open, a.settings.State.Session())
}

func submitSettings(a *App, args settings.Edit) cmdexec.Result {
	raw, _ := json.Marshal(args)
	return a.invokeRawCommand("settings.edit", "test", raw)
}

func editSetting(a *App, name, value string) cmdexec.Result {
	return submitSettings(a, settings.Edit{Fields: []settings.Field{{Name: name, Value: value}}})
}
