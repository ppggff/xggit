package undo

import (
	"encoding/json"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

const (
	stateUndo     feature.StateID        = "undo"
	availableUndo feature.AvailabilityID = "undo"
	availableRedo feature.AvailabilityID = "redo"
)

type Request struct {
	ProjectionToken string `json:"projectionToken,omitempty"`
}

// Projection returns the same fence for a single step and a whole group.
// An invalid envelope is rejected before checking this fence.
func Projection(raw json.RawMessage) string {
	v, _ := feature.Decode[Request](raw)
	return v.ProjectionToken
}

type Host interface {
	feature.Host
	Blocked(redo bool) string
	Replay(redo bool, request Request) (feature.Intent[Host], error)
}

func Feature() feature.Feature[Host] {
	token := feature.Parameter{Name: "projectionToken", Title: "逆向栈版本", Type: "string"}
	return feature.Feature[Host]{
		Name:   "undo",
		States: []feature.StateContract{{ID: string(stateUndo), Owners: []string{"repository", "page", "file", "current-run"}, Fields: []string{"repositories.undo", "repositories.pages", "commandSequences"}, Default: "原真实逆向栈/端点；不从记录文字推导", Save: "原workspace/settings及paired snapshot的真实载荷和组合完成前缀", SaveFailure: "保真实已应用前缀与可恢复配对证据，明确失败，不吞入新草稿", Restore: "独立安装栈/值与只读重建，不自动执行Undo/Redo或续组合"}},
		Rules: []feature.Rule[Host]{
			{ID: availableUndo, Windowless: true, Unavailable: func(h Host, _ feature.Question) string { return h.Blocked(false) }},
			{ID: availableRedo, Windowless: true, Unavailable: func(h Host, _ feature.Question) string { return h.Blocked(true) }},
		},
		Commands: []feature.Command[Host]{
			feature.NewCommand(feature.Definition{ID: "history.undo", Outcomes: feature.Publishes("undo.applied").And(feature.RestorePage()), Sequence: feature.Standalone, Title: "撤销", Action: "undo", Parameters: []feature.Parameter{token}, Needs: feature.NeedsRepository, FrontOnly: true, Admission: feature.AdmitForeground, Availability: availableUndo, State: stateUndo, Result: feature.ResultUndo, Async: true, ApplicationControl: true}, prepareUndo),
			feature.NewCommand(feature.Definition{ID: "history.redo", Outcomes: feature.Publishes("redo.applied").And(feature.RestorePage()), Sequence: feature.Standalone, Title: "重做", Action: "redo", Parameters: []feature.Parameter{token}, Needs: feature.NeedsRepository, FrontOnly: true, Admission: feature.AdmitForeground, Availability: availableRedo, State: stateUndo, Result: feature.ResultUndo, Async: true, ApplicationControl: true}, prepareRedo),
		},
	}
}
func prepareUndo(h Host, r Request) (feature.Intent[Host], error) { return h.Replay(false, r) }
func prepareRedo(h Host, r Request) (feature.Intent[Host], error) { return h.Replay(true, r) }
func ReplayCommand(id string) bool                                { return id == "history.undo" || id == "history.redo" }

// CheckProjection verifies a submitted stack identity without materializing
// the stack for a request that did not include one.
func CheckProjection(raw json.RawMessage, current func() string) *cmdkernel.Error {
	if token := Projection(raw); token != "" && token != current() {
		return &cmdkernel.Error{Code: "invalid_target", Message: "逆向栈已变化，请重新查询"}
	}
	return nil
}
