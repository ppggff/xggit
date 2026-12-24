package app

import (
	"encoding/json"
	"slices"
	"strings"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

// Forms receive detached value schemas, never the registry's executable route.
func (a *App) formDefinition(id string) (UICommandSpec, bool) {
	if d, ok := findCommand(id); ok {
		spec := d.UICommandSpec
		spec.Definition = commandDefinitionInfo(d)
		return spec, true
	}
	if e := a.commands.definitions.entry(id); e != nil && e.record != nil {
		return UICommandSpec{ID: id, Title: e.record.Name, Parameters: definitionParameters(e.record.Parameters), Definition: UICommandDefinitionInfo{Version: e.record.Version, Revision: e.record.Revision, Kind: e.kind, Origin: "user", Contract: contract(availableUserSequence, stateDefinitions, feature.ResultSequence).info()}}, true
	}
	return UICommandSpec{}, false
}

func (a *App) snapshotSequences() []UISequenceRun {
	out := a.sequenceState().Runs
	if len(out) > sequenceHistoryLimit {
		out = slices.Clone(out[len(out)-sequenceHistoryLimit:])
	}
	for i := range out {
		out[i] = savedSequenceSummary(out[i])
	}
	return out
}

// Historical summaries are observability, not resumable input. Preserve status
// and identities within a per-run budget; explicitly mark omitted long detail.
func savedSequenceSummary(v UISequenceRun) UISequenceRun {
	v = cloneSequenceRun(v)
	trim := func(e *cmdkernel.Error) {
		if e != nil && len(e.Message) > 128 {
			e.Message = string([]rune(e.Message)[:min(32, len([]rune(e.Message)))]) + "…"
			v.DetailsOmitted = true
		}
	}
	trim(v.Error)
	for i := range v.Steps {
		trim(v.Steps[i].Error)
	}
	if raw, _ := json.Marshal(v); len(raw) > 256<<10 {
		v.DetailsOmitted = true
		for i := range v.Steps {
			v.Steps[i].Outputs = nil
		}
	}
	return v
}
func (a *App) restoreSequences(saved []UISequenceRun) {
	a.commands.sequences = sequenceRuntime{live: map[string]*commandSequenceRun{}, history: []UISequenceRun{}}
	if len(saved) > sequenceHistoryLimit {
		saved = saved[len(saved)-sequenceHistoryLimit:]
	}
	for _, v := range saved {
		if len(a.commands.sequences.history) >= sequenceHistoryLimit {
			break
		}
		if !validSequenceSummary(v) {
			continue
		}
		x := cloneSequenceRun(v)
		x.Historical = true
		if x.Status == "accepted" {
			x.Status, x.Cause = "interrupted", "interrupted"
			x.Error = &cmdkernel.Error{Code: "interrupted", Message: a.tr("重启后未继续执行组合")}
			for i := range x.Steps {
				if x.Steps[i].Status == "accepted" {
					x.Steps[i].Status = "interrupted"
				}
			}
		}
		a.commands.sequences.history = append(a.commands.sequences.history, x)
	}
}
func validSequenceSummary(v UISequenceRun) bool {
	if !undoIdentity(v.RequestID, 80) || !userDefinitionID(v.DefinitionID) || v.Revision == 0 || len(v.Name) > 128 || v.Started.IsZero() || len(v.Steps) > sequenceSummaryStepLimit || len(v.Definitions) > 128 || v.Total < 1 || v.Total > 64 || v.Completed < 0 || v.Completed > v.Total {
		return false
	}
	if !slices.Contains([]string{"", "undo", "redo"}, v.Mode) {
		return false
	}
	if !slices.Contains([]string{"accepted", "completed", "partial", "failed", "canceled", "interrupted"}, v.Status) {
		return false
	}
	data, err := json.Marshal(v)
	if err != nil || len(data) > 256<<10 {
		return false
	}
	if v.Error != nil && (len(v.Error.Code) > 80 || len(v.Error.Message) > 4096) {
		return false
	}
	for id, revision := range v.Definitions {
		if !userDefinitionID(id) || revision == 0 {
			return false
		}
	}
	for _, step := range v.Steps {
		if len(step.StepID) > 80 || len(step.CommandID) > 128 || len(step.RequestID) > 80 || len(step.ParentID) > 80 || len(step.Outputs) > 8 {
			return false
		}
		if !slices.Contains([]string{"accepted", "completed", "partial", "failed", "canceled", "interrupted", "rejected"}, step.Status) {
			return false
		}
		for k, value := range step.Outputs {
			if !slices.Contains(definitionResultFields, k) || len(value) > 4096 {
				return false
			}
		}
	}
	return true
}

func sequenceStatusLabel(status string) string {
	return map[string]string{"accepted": "进行中", "completed": "已完成", "partial": "部分完成", "failed": "失败", "canceled": "已取消", "interrupted": "中断"}[status]
}
func sequenceCommandID(id string) bool { return strings.HasPrefix(id, "user.") }
