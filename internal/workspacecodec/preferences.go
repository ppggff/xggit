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
	out.LegacyAutomation = Copy(v.LegacyAutomation)
	out.AutomationEnabled = Copy(v.AutomationEnabled)
	out.CLIFeedback = Copy(v.CLIFeedback)
	out.CLIUsageRecording = Copy(v.CLIUsageRecording)
	out.AutomationContentRead = Copy(v.AutomationContentRead)
	out.ActivityMotion = Copy(v.ActivityMotion)
	out.AutoUpdateChecks = Copy(v.AutoUpdateChecks)
	out.AutoUpdateCheckIntervalHours = v.AutoUpdateCheckIntervalHours
	out.Typefaces = maps.Clone(v.Typefaces)
	out.ToolbarSlots = Copy(v.ToolbarSlots)
	out.GitExecutable = v.GitExecutable
	out.RecordOperations = v.RecordOperations
	out.Diagnostics = EncodeDiagnosticConfig(v.Diagnostics)
	out.Font = v.Font
	out.FontSize = v.FontSize
	out.TabSize = v.TabSize
	out.DiffContext = v.DiffContext
	out.ShowWhitespace = v.ShowWhitespace
	out.Wrap = v.Wrap
	out.SourceWrap = Copy(v.SourceWrap)
	out.BlameWrap = v.BlameWrap
	out.SearchContextWrap = v.SearchContextWrap
	out.MarkdownCodeWrap = v.MarkdownCodeWrap
	out.CommandOutputWrap = v.CommandOutputWrap
	out.Layout = v.Layout
	out.Theme = v.Theme
	out.HoverModifier = v.HoverModifier
	out.AvatarSource, out.AvatarDirectory, out.AvatarShape = v.AvatarSource, v.AvatarDirectory, v.AvatarShape
	out.DiffMarkerPosition = v.DiffMarkerPosition
	if v.ListHoverDisabled != nil {
		disabled := slices.Clone(v.ListHoverDisabled)
		out.ListHoverDisabled = &disabled
	}
	out.HashLength = v.HashLength
	out.Language = v.Language
	out.HistoryBatch = v.HistoryBatch
	out.AutoHistoryLimit = v.AutoHistoryLimit
	out.GraphLaneSpacing = v.GraphLaneSpacing
	return out
}

func DecodeReadingPreferences(v workspacesnapshot.AppReadingPrefs) preferences.Form {
	var out preferences.Form
	out.LegacyAutomation = Copy(v.LegacyAutomation)
	out.AutomationEnabled = Copy(v.AutomationEnabled)
	out.CLIFeedback = Copy(v.CLIFeedback)
	out.CLIUsageRecording = Copy(v.CLIUsageRecording)
	out.AutomationContentRead = Copy(v.AutomationContentRead)
	out.ActivityMotion = Copy(v.ActivityMotion)
	out.AutoUpdateChecks = Copy(v.AutoUpdateChecks)
	out.AutoUpdateCheckIntervalHours = v.AutoUpdateCheckIntervalHours
	out.Typefaces = maps.Clone(v.Typefaces)
	out.ToolbarSlots = Copy(v.ToolbarSlots)
	out.GitExecutable = v.GitExecutable
	out.RecordOperations = v.RecordOperations
	out.Diagnostics = DecodeDiagnosticConfig(v.Diagnostics)
	out.Font = v.Font
	out.FontSize = v.FontSize
	out.TabSize = v.TabSize
	out.DiffContext = v.DiffContext
	out.ShowWhitespace = v.ShowWhitespace
	out.Wrap = v.Wrap
	out.SourceWrap = Copy(v.SourceWrap)
	out.BlameWrap = v.BlameWrap
	out.SearchContextWrap = v.SearchContextWrap
	out.MarkdownCodeWrap = v.MarkdownCodeWrap
	out.CommandOutputWrap = v.CommandOutputWrap
	out.Layout = v.Layout
	out.Theme = v.Theme
	out.HoverModifier = v.HoverModifier
	out.AvatarSource, out.AvatarDirectory, out.AvatarShape = v.AvatarSource, v.AvatarDirectory, v.AvatarShape
	out.DiffMarkerPosition = v.DiffMarkerPosition
	if v.ListHoverDisabled != nil {
		out.ListHoverDisabled = slices.Clone(*v.ListHoverDisabled)
	}
	out.HashLength = v.HashLength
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
