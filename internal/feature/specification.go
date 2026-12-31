package feature

import (
	"slices"
	"xggit/internal/cmdkernel"
	"xggit/internal/commandschema"
)

type CommandContract struct {
	Ancillary    []StateContract          `json:"ancillary,omitempty"`
	Availability string                   `json:"availability"`
	State        StateContract            `json:"state"`
	Result       cmdkernel.ResultContract `json:"result"`
}

// Definition metadata describes a registered action, not its implementation
// granularity or an authorization to replay/undo a particular execution.
type CommandDefinitionInfo struct {
	Contract CommandContract     `json:"contract"`
	Shortcut string              `json:"shortcut,omitempty"`
	Version  int                 `json:"version"`
	Revision uint64              `json:"revision,omitempty"`
	Kind     string              `json:"kind"`
	Origin   string              `json:"origin"`
	Context  CommandRequirements `json:"context"`
	Undo     CommandUndoPolicy   `json:"undo"`
}

type CommandRequirements struct {
	Repository bool   `json:"repository"`
	Page       bool   `json:"page"`
	Target     string `json:"target,omitempty"`
}

type CommandUndoPolicy struct {
	Mode      string   `json:"mode"`
	Kinds     []string `json:"kinds,omitempty"`
	Condition string   `json:"condition,omitempty"`
}

type CommandSpec struct {
	Participation Participation         `json:"-"`
	StepOutputs   commandschema.Outputs `json:"-"`
	Definition    CommandDefinitionInfo `json:"definition"`
	ID            string                `json:"id"`
	Title         string                `json:"title"`
	Parameters    []Parameter           `json:"parameters,omitempty"`
	Disabled      string                `json:"disabledReason,omitempty"`
	Undoable      bool                  `json:"undoable"`
}

func (v CommandContract) Clone() CommandContract {
	v.State.Owners, v.State.Fields = slices.Clone(v.State.Owners), slices.Clone(v.State.Fields)
	v.Ancillary = slices.Clone(v.Ancillary)
	for i := range v.Ancillary {
		v.Ancillary[i].Owners = slices.Clone(v.Ancillary[i].Owners)
		v.Ancillary[i].Fields = slices.Clone(v.Ancillary[i].Fields)
	}
	v.Result.Effects, v.Result.TaskPolicies = slices.Clone(v.Result.Effects), slices.Clone(v.Result.TaskPolicies)
	return v
}
