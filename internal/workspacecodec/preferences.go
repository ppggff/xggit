package workspacecodec

import (
	"maps"
	"slices"
	"xggit/internal/connectionform"
	"xggit/internal/diagnostic"
	"xggit/internal/preferences"
	"xggit/internal/themeedit"
	"xggit/internal/workspacesnapshot"
)

func EncodeThemeState(v themeedit.State) workspacesnapshot.ThemeeditState {
	var out workspacesnapshot.ThemeeditState
	out.Query = v.Query
	out.ModifiedOnly = v.ModifiedOnly
	out.ReturnSettings = v.ReturnSettings
	out.Open = v.Open
	out.Preview = v.Preview
	out.Draft = EncodeThemeDefinition(v.Draft)
	out.Role = v.Role
	out.Hex = v.Hex
	out.Group = v.Group
	out.Error = v.Error
	return out
}

func DecodeThemeState(v workspacesnapshot.ThemeeditState) themeedit.State {
	var out themeedit.State
	out.Query = v.Query
	out.ModifiedOnly = v.ModifiedOnly
	out.ReturnSettings = v.ReturnSettings
	out.Open = v.Open
	out.Preview = v.Preview
	out.Draft = DecodeThemeDefinition(v.Draft)
	out.Role = v.Role
	out.Hex = v.Hex
	out.Group = v.Group
	out.Error = v.Error
	return out
}

func EncodeReadingPreferences(v preferences.Form) workspacesnapshot.AppReadingPrefs {
	var out workspacesnapshot.AppReadingPrefs
	out.AutoUpdateCheckIntervalHours = v.AutoUpdateCheckIntervalHours
	out.Typefaces = maps.Clone(v.Typefaces)
	out.GitExecutable = v.GitExecutable
	out.RecordOperations = v.RecordOperations
	out.Diagnostics = EncodeDiagnosticConfig(v.Diagnostics)
	out.AppTextSettings = v.TextSettings
	out.AppDisplaySettings = v.DisplaySettings
	out.AppDraftControls, out.SourceWrap = preferences.CloneChoices(v.DraftControls, v.SourceWrap)
	if v.ListHoverDisabled != nil {
		disabled := slices.Clone(v.ListHoverDisabled)
		out.ListHoverDisabled = &disabled
	}
	out.Language = v.Language
	out.HistoryBatch = v.HistoryBatch
	out.AutoHistoryLimit = v.AutoHistoryLimit
	out.GraphLaneSpacing = v.GraphLaneSpacing
	return out
}

func DecodeReadingPreferences(v workspacesnapshot.AppReadingPrefs) preferences.Form {
	var out preferences.Form
	out.AutoUpdateCheckIntervalHours = v.AutoUpdateCheckIntervalHours
	out.Typefaces = maps.Clone(v.Typefaces)
	out.GitExecutable = v.GitExecutable
	out.RecordOperations = v.RecordOperations
	out.Diagnostics = DecodeDiagnosticConfig(v.Diagnostics)
	out.TextSettings = v.AppTextSettings
	out.DisplaySettings = v.AppDisplaySettings
	out.DraftControls, out.SourceWrap = preferences.CloneChoices(v.AppDraftControls, v.SourceWrap)
	if v.ListHoverDisabled != nil {
		out.ListHoverDisabled = slices.Clone(*v.ListHoverDisabled)
	}
	out.Language = v.Language
	out.HistoryBatch = v.HistoryBatch
	out.AutoHistoryLimit = v.AutoHistoryLimit
	out.GraphLaneSpacing = v.GraphLaneSpacing
	return out
}

func EncodeProfileDraft(v connectionform.Draft) workspacesnapshot.AppProfileDraft {
	var out workspacesnapshot.AppProfileDraft
	out.Name = v.Name
	out.Backend = v.Backend
	out.Host = v.Host
	out.User = v.User
	out.Port = v.Port
	out.Git = v.Git
	out.Python = v.Python
	out.Adapter = v.Adapter
	out.Connection = v.Connection
	return out
}

func DecodeProfileDraft(v workspacesnapshot.AppProfileDraft) connectionform.Draft {
	var out connectionform.Draft
	out.Name = v.Name
	out.Backend = v.Backend
	out.Host = v.Host
	out.User = v.User
	out.Port = v.Port
	out.Git = v.Git
	out.Python = v.Python
	out.Adapter = v.Adapter
	out.Connection = v.Connection
	return out
}

func EncodeThemeDefinition(v themeedit.Definition) workspacesnapshot.ThemeeditDefinition {
	var out workspacesnapshot.ThemeeditDefinition
	out.Version = v.Version
	out.ID = v.ID
	out.Name = v.Name
	out.Base = v.Base
	out.Colors = maps.Clone(v.Colors)
	return out
}

func DecodeThemeDefinition(v workspacesnapshot.ThemeeditDefinition) themeedit.Definition {
	var out themeedit.Definition
	out.Version = v.Version
	out.ID = v.ID
	out.Name = v.Name
	out.Base = v.Base
	out.Colors = maps.Clone(v.Colors)
	return out
}

func EncodeDiagnosticConfig(v diagnostic.Config) workspacesnapshot.DiagnosticConfig {
	var out workspacesnapshot.DiagnosticConfig
	out.Level = v.Level
	out.Save = v.Save
	out.CaptureGit = v.CaptureGit
	out.FileMiB = v.FileMiB
	out.Files = v.Files
	out.Days = v.Days
	out.OutputKiB = v.OutputKiB
	return out
}

func DecodeDiagnosticConfig(v workspacesnapshot.DiagnosticConfig) diagnostic.Config {
	var out diagnostic.Config
	out.Level = v.Level
	out.Save = v.Save
	out.CaptureGit = v.CaptureGit
	out.FileMiB = v.FileMiB
	out.Files = v.Files
	out.Days = v.Days
	out.OutputKiB = v.OutputKiB
	return out
}
