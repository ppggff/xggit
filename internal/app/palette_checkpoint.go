// Cross-feature coordination. Bridge this owner's checkpoint to the
// original workspace schema without replaying its commands.
package app

import (
	"maps"
	"strings"
	"xggit/internal/feature/palette"
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func captureCommandWindow(a *App, v *savedPanels) {
	v.Commands = a.snapshotCommandPanel()
}

func installCommandWindow(a *App, v *savedPanels) {
	a.restoreCommandPanel(v.Commands)
}

func encodeCommandWindow(v *savedPanels, out *workspacesnapshot.AppSavedPanels) {
	out.Commands = encodeAppSavedCommandPanel(v.Commands)
}

func decodeCommandWindow(v *workspacesnapshot.AppSavedPanels, out *savedPanels) {
	out.Commands = decodeAppSavedCommandPanel(v.Commands)
}

func captureLibraryWindow(a *App, v *savedPanels) {
	v.CommandLibrary = a.commands.library.Save()
}

func installLibraryWindow(a *App, v *savedPanels) {
	a.commands.library = a.commands.library.Restore(v.CommandLibrary)
}

func encodeLibraryWindow(v *savedPanels, out *workspacesnapshot.AppSavedPanels) {
	out.CommandLibrary = encodeAppSavedCommandLibrary(v.CommandLibrary)
}

func decodeLibraryWindow(v *workspacesnapshot.AppSavedPanels, out *savedPanels) {
	out.CommandLibrary = decodeAppSavedCommandLibrary(v.CommandLibrary)
}

func captureDefinitionDrafts(a *App, v *savedPanels) {
	v.CommandDefinitions = a.commands.definitions.snapshotDrafts()
}

func installDefinitionDrafts(a *App, v *savedPanels) {
	a.commands.definitions.restoreDrafts(v.CommandDefinitions)
}

func encodeDefinitionDrafts(v *savedPanels, out *workspacesnapshot.AppSavedPanels) {
	out.CommandDefinitions = encodeAppSavedDefinitionDrafts(v.CommandDefinitions)
}

func decodeDefinitionDrafts(v *workspacesnapshot.AppSavedPanels, out *savedPanels) {
	out.CommandDefinitions = decodeAppSavedDefinitionDrafts(v.CommandDefinitions)
}

func installLegacyDefinitionFocus(a *App, v *savedPanels) {
	if old := a.resume.restoreFocus; strings.HasPrefix(old, "definition/") {
		parts := strings.Split(old, "/")
		if len(parts) >= 3 && a.commands.definitions.HasDraft(parts[1]) {
			// Former per-field form positions cannot map into the generated JSON;
			// transfer focus, while the new editor restores its own ReadingState.
			a.resume.restoreFocus = palette.EditorKey(parts[1])
		}
	}
}

func encodeAppSavedDefinitionDrafts(v savedDefinitionDrafts) workspacesnapshot.AppSavedDefinitionDrafts {
	var out workspacesnapshot.AppSavedDefinitionDrafts
	out.Editing = v.Editing
	out.Drafts = workspacecodec.Map(v.Drafts, func(v0 *definitionDraft) *workspacesnapshot.AppDefinitionDraft {
		return workspacecodec.Pointer(v0, func(v1 definitionDraft) workspacesnapshot.AppDefinitionDraft { return encodeAppDefinitionDraft(v1) })
	})
	return out
}

func decodeAppSavedDefinitionDrafts(v workspacesnapshot.AppSavedDefinitionDrafts) savedDefinitionDrafts {
	var out savedDefinitionDrafts
	out.Editing = v.Editing
	out.Drafts = workspacecodec.Map(v.Drafts, func(v0 *workspacesnapshot.AppDefinitionDraft) *definitionDraft {
		return workspacecodec.Pointer(v0, func(v1 workspacesnapshot.AppDefinitionDraft) definitionDraft { return decodeAppDefinitionDraft(v1) })
	})
	return out
}

func encodeAppSavedCommandLibrary(v savedCommandLibrary) workspacesnapshot.AppSavedCommandLibrary {
	var out workspacesnapshot.AppSavedCommandLibrary
	out.Open = v.Open
	out.Query = v.Query
	out.Kind = v.Kind
	out.Selected = v.Selected
	out.Source = v.Source
	out.ListY = v.ListY
	out.DetailsY = v.DetailsY
	return out
}

func decodeAppSavedCommandLibrary(v workspacesnapshot.AppSavedCommandLibrary) savedCommandLibrary {
	var out savedCommandLibrary
	out.Open = v.Open
	out.Query = v.Query
	out.Kind = v.Kind
	out.Selected = v.Selected
	out.Source = v.Source
	out.ListY = v.ListY
	out.DetailsY = v.DetailsY
	return out
}

func encodeAppSavedCommandPanel(v savedCommandPanel) workspacesnapshot.AppSavedCommandPanel {
	var out workspacesnapshot.AppSavedCommandPanel
	out.OutputExpanded = v.OutputExpanded
	out.Open = v.Open
	out.ID = v.ID
	out.Values = maps.Clone(v.Values)
	out.Reading = workspacecodec.Pointer(v.Reading, workspacecodec.EncodeReadingState)
	out.ScrollY = v.ScrollY
	return out
}

func decodeAppSavedCommandPanel(v workspacesnapshot.AppSavedCommandPanel) savedCommandPanel {
	var out savedCommandPanel
	out.OutputExpanded = v.OutputExpanded
	out.Open = v.Open
	out.ID = v.ID
	out.Values = maps.Clone(v.Values)
	out.Reading = workspacecodec.Pointer(v.Reading, workspacecodec.DecodeReadingState)
	out.ScrollY = v.ScrollY
	return out
}

func encodeAppDefinitionDraft(v definitionDraft) workspacesnapshot.AppDefinitionDraft {
	var out workspacesnapshot.AppDefinitionDraft
	out.ID = v.ID
	out.Name = v.Name
	out.Kind = v.Kind
	out.BaseKey = v.BaseKey
	out.SelectedStep = v.SelectedStep
	out.BaseRevision = v.BaseRevision
	out.Inputs = workspacecodec.Slice(v.Inputs, encodeAppDefinitionInputDraft)
	out.Steps = workspacecodec.Slice(v.Steps, encodeAppDefinitionStepDraft)
	out.Source = workspacecodec.Copy(v.Source)
	out.Reading = workspacecodec.Pointer(v.Reading, workspacecodec.EncodeReadingState)
	return out
}

func decodeAppDefinitionDraft(v workspacesnapshot.AppDefinitionDraft) definitionDraft {
	var out definitionDraft
	out.ID = v.ID
	out.Name = v.Name
	out.Kind = v.Kind
	out.BaseKey = v.BaseKey
	out.SelectedStep = v.SelectedStep
	out.BaseRevision = v.BaseRevision
	out.Inputs = workspacecodec.Slice(v.Inputs, decodeAppDefinitionInputDraft)
	out.Steps = workspacecodec.Slice(v.Steps, decodeAppDefinitionStepDraft)
	out.Source = workspacecodec.Copy(v.Source)
	out.Reading = workspacecodec.Pointer(v.Reading, workspacecodec.DecodeReadingState)
	return out
}

func encodeAppDefinitionInputDraft(v definitionInputDraft) workspacesnapshot.AppDefinitionInputDraft {
	var out workspacesnapshot.AppDefinitionInputDraft
	out.ID = v.ID
	out.Name = v.Name
	out.Type = v.Type
	out.Options = v.Options
	out.Required = v.Required
	return out
}

func decodeAppDefinitionInputDraft(v workspacesnapshot.AppDefinitionInputDraft) definitionInputDraft {
	var out definitionInputDraft
	out.ID = v.ID
	out.Name = v.Name
	out.Type = v.Type
	out.Options = v.Options
	out.Required = v.Required
	return out
}

func encodeAppDefinitionStepDraft(v definitionStepDraft) workspacesnapshot.AppDefinitionStepDraft {
	var out workspacesnapshot.AppDefinitionStepDraft
	out.Raw = v.Raw
	out.ID = v.ID
	out.Command = v.Command
	out.Version = v.Version
	out.Arguments = v.Arguments
	out.Bindings = workspacecodec.Slice(v.Bindings, encodeAppDefinitionBindingDraft)
	return out
}

func decodeAppDefinitionStepDraft(v workspacesnapshot.AppDefinitionStepDraft) definitionStepDraft {
	var out definitionStepDraft
	out.Raw = v.Raw
	out.ID = v.ID
	out.Command = v.Command
	out.Version = v.Version
	out.Arguments = v.Arguments
	out.Bindings = workspacecodec.Slice(v.Bindings, decodeAppDefinitionBindingDraft)
	return out
}

func encodeAppDefinitionBindingDraft(v definitionBindingDraft) workspacesnapshot.AppDefinitionBindingDraft {
	var out workspacesnapshot.AppDefinitionBindingDraft
	out.ID = v.ID
	out.Argument = v.Argument
	out.Source = v.Source
	out.Input = v.Input
	out.Step = v.Step
	out.Field = v.Field
	return out
}

func decodeAppDefinitionBindingDraft(v workspacesnapshot.AppDefinitionBindingDraft) definitionBindingDraft {
	var out definitionBindingDraft
	out.ID = v.ID
	out.Argument = v.Argument
	out.Source = v.Source
	out.Input = v.Input
	out.Step = v.Step
	out.Field = v.Field
	return out
}

func captureActiveCommandLayout(a *App, v *workspaceRecord) {
	a.captureCommandLayout()
}
