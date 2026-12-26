package sequence

import (
	"fmt"
	"xggit/internal/commandschema"
)

// Plan contains only revisions captured before execution. Callers receive
// detached data when a frame starts or a report is produced.
type Plan struct {
	definitions map[string]*commandschema.Definition
	leaves      int
}

func Inverse(d *commandschema.Definition) *Plan {
	return &Plan{definitions: map[string]*commandschema.Definition{d.ID: commandschema.Clone(d)}, leaves: len(d.Steps)}
}
func (p *Plan) Definition(id string) *commandschema.Definition {
	return commandschema.Clone(p.definitions[id])
}
func (p *Plan) Count() int { return p.leaves }
func (p *Plan) Revisions() map[string]uint64 {
	out := map[string]uint64{}
	for id, d := range p.definitions {
		out[id] = d.Revision
	}
	return out
}
func (plan *Plan) Leaves(id string) int {
	n := 0
	for _, step := range plan.definitions[id].Steps {
		if plan.definitions[step.Command] != nil {
			n += plan.Leaves(step.Command)
		} else {
			n++
		}
	}
	return n
}

func Freeze(id string, reg commandschema.Registry, fetch func(string) *commandschema.Definition, undoCapacity int) (*Plan, error) {
	if fetch(id) == nil {
		return nil, fmt.Errorf("用户定义不可运行，请先校验已保存定义")
	}
	plan := &Plan{definitions: map[string]*commandschema.Definition{}}
	var walk func(string, int) error
	walk = func(id string, depth int) error {
		if depth > commandschema.Depth {
			return fmt.Errorf("引用深度超过 8 层")
		}
		if plan.definitions[id] != nil {
			return nil
		}
		d := fetch(id)
		if d == nil {
			return fmt.Errorf("引用定义不可用")
		}
		d = commandschema.Clone(d)
		plan.definitions[id] = d
		for _, s := range d.Steps {
			if spec, ok := reg.Lookup(s.Command); ok {
				if spec.Standalone {
					return fmt.Errorf("此命令暂不支持组合执行：%s", s.Command)
				}
			} else if err := walk(s.Command, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(id, 1); err != nil {
		return nil, err
	}
	if issues := reg.Validate(plan.definitions[id], plan.definitions); len(issues) > 0 {
		return nil, fmt.Errorf("定义校验失败：%s", issues[0].Message)
	}
	var count func(string)
	count = func(id string) {
		for _, s := range plan.definitions[id].Steps {
			if plan.definitions[s.Command] != nil {
				count(s.Command)
			} else {
				plan.leaves++
			}
		}
	}
	count(id)
	if plan.definitions[id].Undo == "group" {
		if err := plan.Reversible(reg, undoCapacity); err != nil {
			return nil, err
		}
	}
	return plan, nil
}

func (plan *Plan) Reversible(reg commandschema.Registry, undoCapacity int) error {
	if plan.leaves > undoCapacity {
		return fmt.Errorf("可逆组合最多 50 个步骤")
	}
	for _, d := range plan.definitions {
		for _, step := range d.Steps {
			if plan.definitions[step.Command] != nil {
				continue
			}
			def, ok := reg.Lookup(step.Command)
			if !ok || !def.Reversible {
				return fmt.Errorf("此步骤不支持组合撤销：%s", step.Command)
			}
		}
	}
	return nil
}
