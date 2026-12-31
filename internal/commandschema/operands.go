package commandschema

import "encoding/json"

// BindInputs is the common input-to-argument mapping for an invocation and
// its read-only form. Values are borrowed for the duration of the step.
// Outputs of earlier steps are known only to the running sequence.
func BindInputs[T any](step Step, inputs, arguments map[string]T) {
	for _, binding := range step.Bindings {
		if binding.Source == "input" {
			if v, ok := inputs[binding.Input]; ok {
				arguments[binding.Argument] = v
			}
		}
	}
}

// An Operand holds only fixed string selectors and names of root inputs.
// It retains neither a live value nor a pointer into the command catalog.
type Operand struct {
	Command string
	fields  map[string]selector
	step    int
}

type selector struct {
	text  string
	input bool
}

func (op Operand) Value(name string, read func(string) string) string {
	v := op.fields[name]
	if v.input {
		return read(v.text)
	}
	return v.text
}

// Operands projects a validated definition once per catalog installation.
// Resolve bindings through nested definitions, keeping user inputs symbolic
// until each observation. Repeated references retain their own arguments.
func (d *Definition) Operands(catalog map[string]*Definition) []Operand {
	inputs := make(map[string]selector, len(d.Parameters))
	for _, p := range d.Parameters {
		inputs[p.Name] = selector{text: p.Name, input: true}
	}
	var out []Operand
	rootStep := 0
	var walk func(*Definition, map[string]selector, int) bool
	walk = func(def *Definition, in map[string]selector, depth int) bool {
		if depth > Depth || len(def.Steps) == 0 {
			return false
		}
		for i, step := range def.Steps {
			if depth == 1 {
				rootStep = i + 1
			}
			var literals map[string]json.RawMessage
			if json.Unmarshal(step.Arguments, &literals) != nil || literals == nil {
				return false
			}
			fields := make(map[string]selector, len(literals)+len(step.Bindings))
			for name, raw := range literals {
				if len(raw) > 0 && raw[0] == '"' {
					var text string
					_ = json.Unmarshal(raw, &text)
					fields[name] = selector{text: text}
				}
			}
			BindInputs(step, in, fields)
			if child := catalog[step.Command]; child != nil {
				if !walk(child, fields, depth+1) {
					return false
				}
			} else {
				if len(out) >= expandedSteps || UserID(step.Command) {
					return false
				}
				out = append(out, Operand{Command: step.Command, fields: fields, step: rootStep})
			}
		}
		return true
	}
	if !walk(d, inputs, 1) {
		return nil
	}
	return out
}
