package sequence

import (
	"fmt"
	"xggit/internal/commandschema"
)

// Plan contains only revisions captured before execution. Callers receive
// detached data when a frame starts or a report is produced.
type Plan struct {
	compiled commandschema.Compiled
}

func Inverse(d *commandschema.Definition) *Plan {
	return &Plan{compiled: commandschema.Compiled{Definitions: map[string]*commandschema.Definition{d.ID: commandschema.Copy(d)}, Leaves: len(d.Steps)}}
}
func (p *Plan) Definition(id string) *commandschema.Definition {
	return commandschema.Clone(p.compiled.Definitions[id])
}
func (p *Plan) Count() int { return p.compiled.Leaves }
func (p *Plan) Revisions() map[string]uint64 {
	out := map[string]uint64{}
	for id, d := range p.compiled.Definitions {
		out[id] = d.Revision
	}
	return out
}
func (plan *Plan) Leaves(id string) int {
	n := 0
	for _, step := range plan.compiled.Definitions[id].Steps {
		if plan.compiled.Definitions[step.Command] != nil {
			n += plan.Leaves(step.Command)
		} else {
			n++
		}
	}
	return n
}

func Freeze(id string, reg commandschema.Registry, fetch func(string) *commandschema.Definition, undoCapacity int) (*Plan, error) {
	reg.GroupLimit = undoCapacity
	compiled, issues := reg.Freeze(id, fetch)
	if len(issues) > 0 {
		return nil, fmt.Errorf("%s", issues[0].Message)
	}
	return &Plan{compiled: compiled}, nil
}
