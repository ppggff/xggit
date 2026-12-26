package sequence

import (
	"encoding/json"
	"slices"
	"xggit/internal/cmdkernel"
	"xggit/internal/commandschema"
)

func (summary Summary) Save() []Run {
	out := slices.Clone(summary.Runs[max(0, len(summary.Runs)-historyLimit):])
	for i := range out {
		out[i] = SavedRun(out[i])
	}
	return out
}

// Historical summaries are observability, not resumable input. Preserve status
// and identities within a per-run budget; explicitly mark omitted long detail.
func SavedRun(v Run) Run {
	v = Clone(v)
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

func Restore(saved []Run, tr func(string) string) State {
	s := State{history: []Run{}}
	saved = saved[max(0, len(saved)-historyLimit):]
	for _, v := range saved {
		if !ValidRun(v) {
			continue
		}
		x := Clone(v)
		x.Historical = true
		if x.Status == "accepted" {
			x.Status, x.Cause = "interrupted", "interrupted"
			x.Error = &cmdkernel.Error{Code: "interrupted", Message: tr("重启后未继续执行组合")}
			for i := range x.Steps {
				if x.Steps[i].Status == "accepted" {
					x.Steps[i].Status = "interrupted"
				}
			}
		}
		s.history = append(s.history, x)
	}
	return s
}

func ValidRun(v Run) bool {
	if !commandschema.Identity(v.RequestID, 80) || !commandschema.UserID(v.DefinitionID) || v.Revision == 0 || len(v.Name) > 128 || v.Started.IsZero() || len(v.Steps) > summaryStepLimit || len(v.Definitions) > 128 || v.Total < 1 || v.Total > 64 || v.Completed < 0 || v.Completed > v.Total {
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
		if !commandschema.UserID(id) || revision == 0 {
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
			if !commandschema.IsResultField(k) || len(value) > 4096 {
				return false
			}
		}
	}
	return true
}
