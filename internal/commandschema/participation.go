package commandschema

import (
	"encoding/json"
	"fmt"
)

// Participation describes composition, independently of the ability to undo
// one standalone operation. Queries may join a group without an inverse.
type Participation uint8

const (
	Ordinary Participation = iota
	Standalone
	Grouped
)

// GroupCondition restricts a reversible action to a subset of the declared
// selector. Its one predicate is used for fixed, forwarded and live inputs.
type GroupCondition struct {
	Argument string
	Check    func(string) error `json:"-"`
}

func (g GroupCondition) Resolved(values map[string]json.RawMessage) error {
	if g.Check == nil {
		return nil
	}
	var text string
	_ = json.Unmarshal(values[g.Argument], &text)
	return g.Check(text)
}

type requirement struct {
	input string
	check func(string) error
}

// CheckInputs runs before the first effect, after input values are available.
func (p Compiled) CheckInputs(values map[string]json.RawMessage) error {
	for _, rule := range p.required {
		var text string
		_ = json.Unmarshal(values[rule.input], &text)
		if err := rule.check(text); err != nil {
			return err
		}
	}
	return nil
}

func (c *inspection) checkSelectors(d *Definition, depth int) []Issue {
	for _, op := range d.Operands(c.Definitions) {
		rule := c.schemas[op.Command].Group
		if rule.Check == nil {
			continue
		}
		v := op.fields[rule.Argument]
		if v.input {
			for _, p := range d.Parameters {
				if p.Name != v.text || len(p.Enum) == 0 {
					continue
				}
				valid := false
				for _, value := range p.Enum {
					if rule.Check(value) == nil {
						valid = true
						break
					}
				}
				if !valid {
					return []Issue{{"parameters", fmt.Sprintf("输入 %s 不支持此步骤的组撤销", v.text)}}
				}
			}
			if depth == 0 {
				c.required = append(c.required, requirement{input: v.text, check: rule.Check})
			}
			continue
		}
		if err := rule.Check(v.text); err != nil {
			return []Issue{{fmt.Sprintf("steps[%d]", op.step), err.Error()}}
		}
	}
	return nil
}
