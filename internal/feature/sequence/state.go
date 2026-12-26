// Package sequence validates and freezes user commands and owns their historical results.
package sequence

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"xggit/internal/cmdkernel"
)

const historyLimit = 10

const LiveLimit = 4

const summaryStepLimit = 320

type Step struct {
	RequestID string            `json:"requestId,omitempty"`
	ParentID  string            `json:"parentRequestId,omitempty"`
	StepID    string            `json:"stepId"`
	CommandID string            `json:"commandId"`
	Status    string            `json:"status"`
	Revision  uint64            `json:"revision,omitempty"`
	Effect    bool              `json:"effect"`
	Error     *cmdkernel.Error  `json:"error,omitempty"`
	Outputs   map[string]string `json:"outputs,omitempty"`
}

type Run struct {
	Mode           string            `json:"mode,omitempty"`
	DetailsOmitted bool              `json:"detailsOmitted,omitempty"`
	RequestID      string            `json:"requestId"`
	DefinitionID   string            `json:"definitionId"`
	Name           string            `json:"name"`
	Revision       uint64            `json:"revision"`
	Status         string            `json:"status"`
	Cause          string            `json:"cause,omitempty"`
	ActionID       string            `json:"actionId,omitempty"`
	Started        time.Time         `json:"started"`
	Finished       time.Time         `json:"finished,omitempty"`
	Historical     bool              `json:"historical"`
	HasEffects     bool              `json:"hasEffects"`
	Completed      int               `json:"completed"`
	Total          int               `json:"total"`
	Error          *cmdkernel.Error  `json:"error,omitempty"`
	Definitions    map[string]uint64 `json:"definitions"`
	Steps          []Step            `json:"steps"`
}

type Summary struct {
	Runs []Run `json:"runs"`
	Live int   `json:"live"`
}

func Clone(v Run) Run {
	v.Error = cmdkernel.CloneError(v.Error)
	v.Definitions = maps.Clone(v.Definitions)
	v.Steps = slices.Clone(v.Steps)
	for i := range v.Steps {
		v.Steps[i].Error = cmdkernel.CloneError(v.Steps[i].Error)
		v.Steps[i].Outputs = maps.Clone(v.Steps[i].Outputs)
	}
	return v
}

func StatusLabel(status string) string {
	return map[string]string{"accepted": "进行中", "completed": "已完成", "partial": "部分完成", "failed": "失败", "canceled": "已取消", "interrupted": "中断"}[status]
}

func UserCommand(id string) bool { return strings.HasPrefix(id, "user.") }

// State keeps completed and interrupted runs. Live execution handles, tasks
// and the undo stack stay with the coordinator and never enter a snapshot.
type State struct{ history []Run }

func (s State) WithCompleted(run Run) State {
	keep := s.history
	if len(keep) >= historyLimit {
		keep = keep[len(keep)-historyLimit+1:]
	}
	return State{history: append(slices.Clip(keep), Clone(run))}
}

func (s State) Result(id string) (Run, bool) {
	for _, v := range s.history {
		if v.RequestID == id {
			return Clone(v), true
		}
	}
	return Run{}, false
}

// Report owns all nested slices and maps, including those from live steps.
func Report[T any](s State, live map[string]T, read func(T) Run) Summary {
	out := Summary{Runs: []Run{}}
	for _, v := range s.history {
		out.Runs = append(out.Runs, Clone(v))
	}
	for _, id := range slices.Sorted(maps.Keys(live)) {
		out.Live++
		out.Runs = append(out.Runs, Clone(read(live[id])))
	}
	return out
}

func (run Run) CurrentStep(lookup func(string) (string, bool), tr func(string) string) string {
	if run.Status == "completed" {
		return ""
	}
	for i := len(run.Steps) - 1; i >= 0; i-- {
		step := run.Steps[i]
		title, ok := lookup(step.CommandID)
		if !ok {
			continue
		}
		label := "当前步骤：%s"
		if step.Status == "failed" || step.Status == "rejected" {
			label = "失败步骤：%s"
		}
		return fmt.Sprintf(tr(label), tr(title))
	}
	return ""
}
