package palette

import (
	"maps"
	"strings"
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func EncodeCommandWindow(v *SavedPanel, out *workspacesnapshot.AppSavedPanels) {
	out.Commands = encodePanel(*v)
}

func DecodeCommandWindow(v *workspacesnapshot.AppSavedPanels, out *SavedPanel) {
	*out = decodePanel(v.Commands)
}

func EncodeLibraryWindow(v *SavedLibrary, out *workspacesnapshot.AppSavedPanels) {
	out.CommandLibrary = encodeLibrary(*v)
}

func DecodeLibraryWindow(v *workspacesnapshot.AppSavedPanels, out *SavedLibrary) {
	*out = decodeLibrary(v.CommandLibrary)
}

func EncodeDefinitionDrafts(v *SavedDrafts, out *workspacesnapshot.AppSavedPanels) {
	out.CommandDefinitions = encodeDrafts(*v)
}

func DecodeDefinitionDrafts(v *workspacesnapshot.AppSavedPanels, out *SavedDrafts) {
	*out = decodeDrafts(v.CommandDefinitions)
}

func encodeDrafts(v SavedDrafts) workspacesnapshot.AppSavedDefinitionDrafts {
	var out workspacesnapshot.AppSavedDefinitionDrafts
	out.Editing = v.Editing
	out.Drafts = workspacecodec.Map(v.Drafts, func(v0 *Draft) *workspacesnapshot.AppDefinitionDraft {
		return workspacecodec.Pointer(v0, func(v1 Draft) workspacesnapshot.AppDefinitionDraft { return encodeDraft(v1) })
	})
	return out
}

func decodeDrafts(v workspacesnapshot.AppSavedDefinitionDrafts) SavedDrafts {
	var out SavedDrafts
	out.Editing = v.Editing
	out.Drafts = workspacecodec.Map(v.Drafts, func(v0 *workspacesnapshot.AppDefinitionDraft) *Draft {
		return workspacecodec.Pointer(v0, func(v1 workspacesnapshot.AppDefinitionDraft) Draft { return decodeDraft(v1) })
	})
	return out
}

func encodeLibrary(v SavedLibrary) workspacesnapshot.AppSavedCommandLibrary {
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

func decodeLibrary(v workspacesnapshot.AppSavedCommandLibrary) SavedLibrary {
	var out SavedLibrary
	out.Open = v.Open
	out.Query = v.Query
	out.Kind = v.Kind
	out.Selected = v.Selected
	out.Source = v.Source
	out.ListY = v.ListY
	out.DetailsY = v.DetailsY
	return out
}

func encodePanel(v SavedPanel) workspacesnapshot.AppSavedCommandPanel {
	var out workspacesnapshot.AppSavedCommandPanel
	out.OutputExpanded = v.OutputExpanded
	out.Open = v.Open
	out.ID = v.ID
	out.Values = maps.Clone(v.Values)
	out.Reading = workspacecodec.Pointer(v.Reading, workspacecodec.EncodeReadingState)
	out.ScrollY = v.ScrollY
	return out
}

func decodePanel(v workspacesnapshot.AppSavedCommandPanel) SavedPanel {
	var out SavedPanel
	out.OutputExpanded = v.OutputExpanded
	out.Open = v.Open
	out.ID = v.ID
	out.Values = maps.Clone(v.Values)
	out.Reading = workspacecodec.Pointer(v.Reading, workspacecodec.DecodeReadingState)
	out.ScrollY = v.ScrollY
	return out
}

func encodeDraft(v Draft) workspacesnapshot.AppDefinitionDraft {
	var out workspacesnapshot.AppDefinitionDraft
	out.ID = v.ID
	out.Name = v.Name
	out.Kind = v.Kind
	out.BaseKey = v.BaseKey
	out.SelectedStep = v.SelectedStep
	out.BaseRevision = v.BaseRevision
	out.Inputs = workspacecodec.Slice(v.Inputs, encodeInput)
	out.Steps = workspacecodec.Slice(v.Steps, encodeStep)
	out.Source = workspacecodec.Copy(v.Source)
	out.Reading = workspacecodec.Pointer(v.Reading, workspacecodec.EncodeReadingState)
	return out
}

func decodeDraft(v workspacesnapshot.AppDefinitionDraft) Draft {
	var out Draft
	out.ID = v.ID
	out.Name = v.Name
	out.Kind = v.Kind
	out.BaseKey = v.BaseKey
	out.SelectedStep = v.SelectedStep
	out.BaseRevision = v.BaseRevision
	out.Inputs = workspacecodec.Slice(v.Inputs, decodeInput)
	out.Steps = workspacecodec.Slice(v.Steps, decodeStep)
	out.Source = workspacecodec.Copy(v.Source)
	out.Reading = workspacecodec.Pointer(v.Reading, workspacecodec.DecodeReadingState)
	return out
}

func encodeInput(v InputDraft) workspacesnapshot.AppDefinitionInputDraft {
	var out workspacesnapshot.AppDefinitionInputDraft
	out.ID = v.ID
	out.Name = v.Name
	out.Type = v.Type
	out.Options = v.Options
	out.Required = v.Required
	return out
}

func decodeInput(v workspacesnapshot.AppDefinitionInputDraft) InputDraft {
	var out InputDraft
	out.ID = v.ID
	out.Name = v.Name
	out.Type = v.Type
	out.Options = v.Options
	out.Required = v.Required
	return out
}

func encodeStep(v StepDraft) workspacesnapshot.AppDefinitionStepDraft {
	var out workspacesnapshot.AppDefinitionStepDraft
	out.Raw = v.Raw
	out.ID = v.ID
	out.Command = v.Command
	out.Version = v.Version
	out.Arguments = v.Arguments
	out.Bindings = workspacecodec.Slice(v.Bindings, encodeBinding)
	return out
}

func decodeStep(v workspacesnapshot.AppDefinitionStepDraft) StepDraft {
	var out StepDraft
	out.Raw = v.Raw
	out.ID = v.ID
	out.Command = v.Command
	out.Version = v.Version
	out.Arguments = v.Arguments
	out.Bindings = workspacecodec.Slice(v.Bindings, decodeBinding)
	return out
}

func encodeBinding(v BindingDraft) workspacesnapshot.AppDefinitionBindingDraft {
	var out workspacesnapshot.AppDefinitionBindingDraft
	out.ID = v.ID
	out.Argument = v.Argument
	out.Source = v.Source
	out.Input = v.Input
	out.Step = v.Step
	out.Field = v.Field
	return out
}

func decodeBinding(v workspacesnapshot.AppDefinitionBindingDraft) BindingDraft {
	var out BindingDraft
	out.ID = v.ID
	out.Argument = v.Argument
	out.Source = v.Source
	out.Input = v.Input
	out.Step = v.Step
	out.Field = v.Field
	return out
}

// LegacyDefinitionFocus maps old per-field editors only for drafts still present.
func (b Book) LegacyDefinitionFocus(old string) (string, bool) {
	if !strings.HasPrefix(old, "definition/") {
		return "", false
	}
	parts := strings.Split(old, "/")
	if len(parts) < 3 || !b.HasDraft(parts[1]) {
		return "", false
	}
	return EditorKey(parts[1]), true
}
