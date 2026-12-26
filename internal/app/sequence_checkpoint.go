// Cross-feature coordination. Bridge this owner's checkpoint to the
// original workspace schema without replaying its commands.
package app

import (
	"maps"
	"xggit/internal/cmdkernel"
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func captureSequenceProgress(a *App, v *savedPanels) {
	v.CommandSequences = a.snapshotSequences()
}

func installSequenceProgress(a *App, v *savedPanels) {
	a.restoreSequences(v.CommandSequences)
}

func encodeSequenceProgress(v *savedPanels, out *workspacesnapshot.AppSavedPanels) {
	out.CommandSequences = workspacecodec.Slice(v.CommandSequences, encodeAppUISequenceRun)
}

func decodeSequenceProgress(v *workspacesnapshot.AppSavedPanels, out *savedPanels) {
	out.CommandSequences = workspacecodec.Slice(v.CommandSequences, decodeAppUISequenceRun)
}

func encodeAppUISequenceRun(v UISequenceRun) workspacesnapshot.AppUISequenceRun {
	var out workspacesnapshot.AppUISequenceRun
	out.Mode = v.Mode
	out.DetailsOmitted = v.DetailsOmitted
	out.RequestID = v.RequestID
	out.DefinitionID = v.DefinitionID
	out.Name = v.Name
	out.Revision = v.Revision
	out.Status = v.Status
	out.Cause = v.Cause
	out.ActionID = v.ActionID
	out.Started = v.Started
	out.Finished = v.Finished
	out.Historical = v.Historical
	out.HasEffects = v.HasEffects
	out.Completed = v.Completed
	out.Total = v.Total
	out.Error = workspacecodec.Pointer(v.Error, encodeAppUICommandError)
	out.Definitions = workspacecodec.Map(v.Definitions, func(v0 uint64) uint64 { return v0 })
	out.Steps = workspacecodec.Slice(v.Steps, encodeAppUISequenceStep)
	return out
}

func decodeAppUISequenceRun(v workspacesnapshot.AppUISequenceRun) UISequenceRun {
	var out UISequenceRun
	out.Mode = v.Mode
	out.DetailsOmitted = v.DetailsOmitted
	out.RequestID = v.RequestID
	out.DefinitionID = v.DefinitionID
	out.Name = v.Name
	out.Revision = v.Revision
	out.Status = v.Status
	out.Cause = v.Cause
	out.ActionID = v.ActionID
	out.Started = v.Started
	out.Finished = v.Finished
	out.Historical = v.Historical
	out.HasEffects = v.HasEffects
	out.Completed = v.Completed
	out.Total = v.Total
	out.Error = workspacecodec.Pointer(v.Error, decodeAppUICommandError)
	out.Definitions = workspacecodec.Map(v.Definitions, func(v0 uint64) uint64 { return v0 })
	out.Steps = workspacecodec.Slice(v.Steps, decodeAppUISequenceStep)
	return out
}

func encodeAppUICommandError(v cmdkernel.Error) workspacesnapshot.AppUICommandError {
	var out workspacesnapshot.AppUICommandError
	out.Code = v.Code
	out.Message = v.Message
	return out
}

func decodeAppUICommandError(v workspacesnapshot.AppUICommandError) cmdkernel.Error {
	var out cmdkernel.Error
	out.Code = v.Code
	out.Message = v.Message
	return out
}

func encodeAppUISequenceStep(v UISequenceStep) workspacesnapshot.AppUISequenceStep {
	var out workspacesnapshot.AppUISequenceStep
	out.RequestID = v.RequestID
	out.ParentID = v.ParentID
	out.StepID = v.StepID
	out.CommandID = v.CommandID
	out.Status = v.Status
	out.Revision = v.Revision
	out.Effect = v.Effect
	out.Error = workspacecodec.Pointer(v.Error, encodeAppUICommandError)
	out.Outputs = maps.Clone(v.Outputs)
	return out
}

func decodeAppUISequenceStep(v workspacesnapshot.AppUISequenceStep) UISequenceStep {
	var out UISequenceStep
	out.RequestID = v.RequestID
	out.ParentID = v.ParentID
	out.StepID = v.StepID
	out.CommandID = v.CommandID
	out.Status = v.Status
	out.Revision = v.Revision
	out.Effect = v.Effect
	out.Error = workspacecodec.Pointer(v.Error, decodeAppUICommandError)
	out.Outputs = maps.Clone(v.Outputs)
	return out
}

func encodeAppUIStateToken(v cmdkernel.StateToken) workspacesnapshot.AppUIStateToken {
	var out workspacesnapshot.AppUIStateToken
	out.Run = v.Run
	out.Revision = v.Revision
	return out
}

func decodeAppUIStateToken(v workspacesnapshot.AppUIStateToken) cmdkernel.StateToken {
	var out cmdkernel.StateToken
	out.Run = v.Run
	out.Revision = v.Revision
	return out
}
