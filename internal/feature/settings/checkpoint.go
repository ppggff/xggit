package settings

import (
	"xggit/internal/viewstate"
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func EncodeSettingsWindow(v *SavedSettings, out *workspacesnapshot.AppSavedPanels) {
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

func DecodeSettingsWindow(v *workspacesnapshot.AppSavedPanels, out *SavedSettings) {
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
