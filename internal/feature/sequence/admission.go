package sequence

import (
	"encoding/json"
	"fmt"

	"xggit/internal/cmdkernel"
	"xggit/internal/commandschema"
)

// Admission describes the exact command catalog observed by this request.
// The live catalog is consulted only while freezing the definition graph.
type Admission struct {
	Closing        bool
	Live, Capacity int
	Registry       func() commandschema.Registry
	Lookup         func(string) *commandschema.Definition
	Problem        func(string) string
}
type Prepared struct {
	plan   *Plan
	root   *commandschema.Definition
	inputs map[string]json.RawMessage
	replay Replay
}

func (a Admission) blocked() string {
	if a.Closing {
		return "应用正在关闭"
	}
	if a.Live >= LiveLimit {
		return "同时运行的组合已达 4 项"
	}
	return ""
}
func (a Admission) freeze(id string) (*Plan, error) {
	return Freeze(id, a.Registry(), a.Lookup, a.Capacity)
}
func (a Admission) Disabled(id string, text, issue func(string) string) string {
	if reason := a.blocked(); reason != "" {
		return text(reason)
	}
	// Installed entries were checked together against this catalog revision.
	// Listing a form should not copy or recompile its entire dependency tree.
	if a.Problem != nil {
		if problem := a.Problem(id); problem != "" {
			return issue(problem)
		}
		return ""
	}
	if _, err := a.freeze(id); err != nil {
		return issue(err.Error())
	}
	return ""
}
func (a Admission) Prepare(id string, raw json.RawMessage) (Prepared, *cmdkernel.Error) {
	if reason := a.blocked(); reason != "" {
		return Prepared{}, &cmdkernel.Error{Code: "unavailable", Message: reason}
	}
	if a.Problem != nil {
		if problem := a.Problem(id); problem != "" {
			return Prepared{}, &cmdkernel.Error{Code: "unavailable", Message: problem}
		}
	}
	plan, err := a.freeze(id)
	if err != nil {
		return Prepared{}, &cmdkernel.Error{Code: "unavailable", Message: err.Error()}
	}
	// Freeze checks every leaf of a reversible plan before any input is used.
	root := plan.Definition(id)
	inputs, err := Inputs(root, raw)
	if err == nil {
		err = plan.compiled.CheckInputs(inputs)
	}
	if err != nil {
		return Prepared{}, &cmdkernel.Error{Code: "invalid_arguments", Message: err.Error()}
	}
	return Prepared{plan: plan, root: root, inputs: inputs}, nil
}

func (p Prepared) Grouped() bool { return p.root.Undo == "group" }
func (p Prepared) ID() string    { return p.root.ID }

func InverseSteps(id, name string, revision uint64, count int, redo bool) Prepared {
	cmd, mode := "history.undo", Undo
	if redo {
		cmd, mode = "history.redo", Redo
	}
	d := &commandschema.Definition{ID: id, Version: 1, Revision: revision, Name: name, Kind: "composite"}
	for i := range count {
		d.Steps = append(d.Steps, commandschema.Step{ID: fmt.Sprintf("inverse-%d", i+1), Command: cmd, Version: 1, Arguments: json.RawMessage("{}")})
	}
	return Prepared{plan: Inverse(d), root: d, replay: mode}
}

// CheckInverse rejects an intervening change before dispatch. Only the host
// can inspect the original payload on its live undo or redo stack.
func CheckInverse(available bool, index, count int, matches func() bool) error {
	if !available {
		return fmt.Errorf("组合撤销目标已变化")
	}
	if index < 0 || index >= count || !matches() {
		return fmt.Errorf("组合撤销栈已变化")
	}
	return nil
}

// InverseBusy only fences undo/redo in the workspace that owns the
// running inverse. Other workspaces remain independently editable.
func InverseBusy[R any, S comparable](runs map[string]R, current S, describe func(R) (S, bool)) bool {
	for _, run := range runs {
		if owner, inverse := describe(run); inverse && owner == current {
			return true
		}
	}
	return false
}
