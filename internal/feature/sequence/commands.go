package sequence

import (
	"fmt"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

// Host ties cancellation to the exact admitted execution. Reading a query
// never opens a cancel request or obtains a writable execution handle.
type Host interface {
	feature.Host
	SequenceResult(string) (Run, bool)
	Live(string) bool
	RequestCancel(Cancel) (feature.Intent[Host], error)
}

type target struct {
	Target string `json:"target"`
}

func Feature() feature.Feature[Host] {
	param := feature.Parameter{From: feature.FromRequest, Name: "target", Title: "组合执行 ID", Type: "string", Required: true}
	return feature.Feature[Host]{Name: "sequence",
		States: []feature.StateContract{{ID: string(feature.StateSequence), Owners: []string{"current-run", "workspace"}, Fields: []string{"commandSequences.live", "commandSequences.runs"},
			Default: "没有运行或历史", Save: "工作区只保存最近十条有界摘要，运行句柄和取消权限不落盘",
			SaveFailure: "保留旧快照和真实完成的步骤", Restore: "只读安装历史。未结束的运行与步骤标为中断，不续跑或重放"}},
		Commands: []feature.Command[Host]{
			feature.NewCommand(feature.Definition{ID: "commands.sequence.cancel", Outcomes: feature.Publishes("sequence.cancel.requested"), Target: feature.TargetPolicy{Subject: feature.SequenceRun.Fixed}, Sequence: feature.Standalone, Title: "取消组合运行", Action: "command-sequence", PageForm: true, Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateSequence, Result: feature.ResultDefinitions, Parameters: []feature.Parameter{param}}, cancel),
			feature.NewQuery(feature.Definition{ID: "commands.sequence.result", Title: "查询组合运行", Action: "command-sequence", PageForm: true, Admission: feature.AdmitForeground, Availability: feature.AvailableObservation, Parameters: []feature.Parameter{param}}, result),
		}}
}

func result(h Host, v target) (any, *cmdkernel.Error) {
	if r, ok := h.SequenceResult(v.Target); ok {
		return r, nil
	}
	return nil, &cmdkernel.Error{Code: "unknown_request", Message: "组合运行摘要已不存在"}
}

// Cancel is a request to the live task coordinator. Historical results are
// acknowledged without a new effect or a replay of their completed steps.
type Cancel struct {
	id   string
	live bool
}

func (c Cancel) ID() string { return c.id }
func (c Cancel) Effect() (cmdkernel.Target, string, bool) {
	const kind = "sequence.cancel.requested"
	if !c.live {
		return cmdkernel.Target{}, kind, false
	}
	return cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&feature.PanelSummary{Panel: "command-sequence", CommandID: c.id})}}, kind, true
}
func cancel(h Host, v target) (feature.Intent[Host], error) {
	live := h.Live(v.Target)
	if !live {
		if _, ok := h.SequenceResult(v.Target); !ok {
			return nil, fmt.Errorf("组合已结束或运行摘要已不存在")
		}
	}
	return h.RequestCancel(Cancel{id: v.Target, live: live})
}
