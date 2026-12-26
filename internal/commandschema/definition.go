package commandschema

import (
	"encoding/json"
	"slices"
	"strings"
)

const Version = 1

const Steps = 32

const Inputs = 16

const Bindings = 16

const Depth = 8

const expandedSteps = 64

const LiteralBytes = 4096

// Version is the definition contract; Revision changes on each explicit save.
// A running sequence freezes revisions and dependencies before the first step.
type Definition struct {
	Version    int     `json:"version"`
	ID         string  `json:"id"`
	Revision   uint64  `json:"revision"`
	Name       string  `json:"name"`
	Kind       string  `json:"kind"`
	Undo       string  `json:"undo,omitempty"`
	Shortcut   string  `json:"shortcut,omitempty"`
	Archived   bool    `json:"archived,omitempty"`
	Parameters []Input `json:"parameters,omitempty"`
	Steps      []Step  `json:"steps"`
}

type Input struct {
	Name     string   `json:"name"`
	Type     string   `json:"type"`
	Required bool     `json:"required,omitempty"`
	Enum     []string `json:"enum,omitempty"`
}

type Step struct {
	ID        string          `json:"id"`
	Command   string          `json:"command"`
	Version   int             `json:"version"`
	Arguments json.RawMessage `json:"arguments"`
	Bindings  []Binding       `json:"bindings,omitempty"`
}

type Binding struct {
	Argument string `json:"argument"`
	Source   string `json:"source"` // input or step; never interpolation/eval/JSONPath.
	Input    string `json:"input,omitempty"`
	Step     string `json:"step,omitempty"`
	Field    string `json:"field,omitempty"`
}

type Issue struct {
	Location string `json:"location"`
	Message  string `json:"message"`
}

func UserID(s string) bool { return strings.HasPrefix(s, "user.") && Identity(s, 80) }

func Clone(d *Definition) *Definition {
	if d == nil {
		return nil
	}
	b, _ := json.Marshal(d)
	var x Definition
	_ = json.Unmarshal(b, &x)
	return &x
}

func Parameters(parameters []Input) []Parameter {
	out := make([]Parameter, len(parameters))
	for i, p := range parameters {
		out[i] = Parameter{Name: p.Name, Title: p.Name, Type: p.Type, Required: p.Required, Enum: slices.Clone(p.Enum)}
	}
	return out
}

// Copy detaches a decoded definition without normalizing raw arguments or
// the nilness of optional slices. Clone applies the original JSON round trip.
func Copy(d *Definition) *Definition {
	if d == nil {
		return nil
	}
	x := *d
	x.Parameters = slices.Clone(x.Parameters)
	for i := range x.Parameters {
		x.Parameters[i].Enum = slices.Clone(x.Parameters[i].Enum)
	}
	x.Steps = slices.Clone(x.Steps)
	for i := range x.Steps {
		x.Steps[i].Arguments = slices.Clone(x.Steps[i].Arguments)
		x.Steps[i].Bindings = slices.Clone(x.Steps[i].Bindings)
	}
	return &x
}
