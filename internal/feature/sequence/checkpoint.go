package sequence

import (
	"maps"
	"xggit/internal/cmdkernel"
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func EncodeSequenceProgress(v *[]Run, out *workspacesnapshot.AppSavedPanels) {
	out.CommandSequences = workspacecodec.Slice(*v, encodeRun)
}

func DecodeSequenceProgress(v *workspacesnapshot.AppSavedPanels, out *[]Run) {
	*out = workspacecodec.Slice(v.CommandSequences, decodeRun)
}

func encodeRun(v Run) workspacesnapshot.AppUISequenceRun {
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
	out.Error = workspacecodec.Pointer(v.Error, encodeCommandError)
	out.Definitions = workspacecodec.Map(v.Definitions, func(v0 uint64) uint64 { return v0 })
	out.Steps = workspacecodec.Slice(v.Steps, encodeStep)
	return out
}

func decodeRun(v workspacesnapshot.AppUISequenceRun) Run {
	var out Run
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
	out.Error = workspacecodec.Pointer(v.Error, decodeCommandError)
	out.Definitions = workspacecodec.Map(v.Definitions, func(v0 uint64) uint64 { return v0 })
	out.Steps = workspacecodec.Slice(v.Steps, decodeStep)
	return out
}

func encodeStep(v Step) workspacesnapshot.AppUISequenceStep {
	var out workspacesnapshot.AppUISequenceStep
	out.RequestID = v.RequestID
	out.ParentID = v.ParentID
	out.StepID = v.StepID
	out.CommandID = v.CommandID
	out.Status = v.Status
	out.Revision = v.Revision
	out.Effect = v.Effect
	out.Error = workspacecodec.Pointer(v.Error, encodeCommandError)
	out.Outputs = maps.Clone(v.Outputs)
	return out
}

func decodeStep(v workspacesnapshot.AppUISequenceStep) Step {
	var out Step
	out.RequestID = v.RequestID
	out.ParentID = v.ParentID
	out.StepID = v.StepID
	out.CommandID = v.CommandID
	out.Status = v.Status
	out.Revision = v.Revision
	out.Effect = v.Effect
	out.Error = workspacecodec.Pointer(v.Error, decodeCommandError)
	out.Outputs = maps.Clone(v.Outputs)
	return out
}

func encodeCommandError(v cmdkernel.Error) workspacesnapshot.AppUICommandError {
	var out workspacesnapshot.AppUICommandError
	out.Code = v.Code
	out.Message = v.Message
	return out
}

func decodeCommandError(v workspacesnapshot.AppUICommandError) cmdkernel.Error {
	var out cmdkernel.Error
	out.Code = v.Code
	out.Message = v.Message
	return out
}
