// Cross-feature coordination. Bridge this owner's checkpoint to the
// original workspace schema without replaying its commands.
package app

import (
	"xggit/internal/viewstate"
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func captureSettingsWindow(a *App, v *savedPanels) {
	v.SavedSettings = a.settings.Saved(a.settingsHost())
}

func installSettingsWindow(a *App, v *savedPanels) {
	a.settings.Restore(a.settingsHost(), v.SavedSettings, v.ThemeEditor.ReturnSettings)
}

func encodeSettingsWindow(v *savedPanels, out *workspacesnapshot.AppSavedPanels) {
	out.Numbers = workspacecodec.Map(v.Numbers, func(v0 *viewstate.NumberInput) *workspacesnapshot.ViewstateNumberInput {
		return workspacecodec.Pointer(v0, func(v1 viewstate.NumberInput) workspacesnapshot.ViewstateNumberInput {
			return workspacecodec.EncodeNumberInput(v1)
		})
	})
	out.SettingsCategory = v.SettingsCategory
	out.SettingsX = v.SettingsX
	out.SettingsY = v.SettingsY
	out.Settings = v.Settings
	out.SettingsDraft = workspacecodec.EncodeReadingPreferences(v.SettingsDraft)
	out.AutoLimitText = v.AutoLimitText
}

func decodeSettingsWindow(v *workspacesnapshot.AppSavedPanels, out *savedPanels) {
	out.Numbers = workspacecodec.Map(v.Numbers, func(v0 *workspacesnapshot.ViewstateNumberInput) *viewstate.NumberInput {
		return workspacecodec.Pointer(v0, func(v1 workspacesnapshot.ViewstateNumberInput) viewstate.NumberInput {
			return workspacecodec.DecodeNumberInput(v1)
		})
	})
	out.SettingsCategory = v.SettingsCategory
	out.SettingsX = v.SettingsX
	out.SettingsY = v.SettingsY
	out.Settings = v.Settings
	out.SettingsDraft = workspacecodec.DecodeReadingPreferences(v.SettingsDraft)
	out.AutoLimitText = v.AutoLimitText
}
