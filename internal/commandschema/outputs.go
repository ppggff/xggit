package commandschema

import "encoding/json"

// BindingRule narrows an overloaded input by the available literal selectors.
// A selector supplied later is checked again after resolving input bindings.
type BindingRule func(parameter string, args map[string]json.RawMessage, allowed Outputs) Outputs

func (s Spec) Sources(p Parameter, args map[string]json.RawMessage) Outputs {
	allowed := p.Sources()
	if s.Refine != nil {
		allowed &= s.Refine(p.Name, args, allowed)
	}
	return allowed
}

// Outputs describes possible values, not promises of presence. In particular
// a successful operation need not create an undo action, move a page or find
// a commit. The first three fields always identify the completed invocation.
type Outputs uint16

const (
	RequestID Outputs = 1 << iota
	CommandID
	Status
	ActionID
	Repository
	Page
	Commit
	Path
	Envelope   = RequestID | CommandID | Status
	Location   = Repository | Page
	AllOutputs = Envelope | ActionID | Location | Commit | Path
)

func outputNames() [8]string {
	return [8]string{"requestId", "commandId", "status", "actionId", "repository", "page", "commit", "path"}
}

func Output(name string) Outputs {
	for i, key := range outputNames() {
		if name == key {
			return 1 << i
		}
	}
	return 0
}

// Historical summaries keep the same vocabulary. New bindings additionally
// check the producing command, the receiver, and actual presence at run time.
func IsResultField(name string) bool { return Output(name) != 0 }

func (o Outputs) Names() []string {
	var names []string
	for i, key := range outputNames() {
		if o&(1<<i) != 0 {
			names = append(names, key)
		}
	}
	return names
}

// Sources is intentionally closed for opaque IDs, selectors, versions and
// string-encoded numbers. Overloaded arguments are annotated by their owner.
func (p Parameter) Sources() Outputs {
	if p.Type != "string" || len(p.Enum) != 0 {
		return 0
	}
	if p.From != 0 {
		return p.From
	}
	switch p.Name {
	case "page":
		return Page
	case "repository":
		return Repository
	case "requestId":
		return RequestID
	case "oid":
		return Commit
	case "action":
		return ActionID
	case "query", "name", "title", "body":
		return AllOutputs
	}
	return 0
}

// Each user parameter can feed several consumers. A typed result may only
// flow through it if every use accepts that kind of value. Follow input wires
// through nested definitions without inspecting a live command or window.
func (r Registry) inputSources(d *Definition, input string, catalog map[string]*Definition, budget *int, depth int) Outputs {
	if depth > Depth || *budget <= 0 {
		return 0
	}
	*budget--
	sources := AllOutputs
	for _, step := range d.Steps {
		for _, binding := range step.Bindings {
			if binding.Source != "input" || binding.Input != input {
				continue
			}
			if child := catalog[step.Command]; child != nil {
				sources &= r.inputSources(child, binding.Argument, catalog, budget, depth+1)
			} else {
				spec, _ := r.Lookup(step.Command)
				var allowed Outputs
				for _, p := range spec.Parameters {
					if p.Name == binding.Argument {
						var values map[string]json.RawMessage
						if spec.Refine != nil {
							_ = json.Unmarshal(step.Arguments, &values)
						}
						allowed = spec.Sources(p, values)
						break
					}
				}
				sources &= allowed
			}
			if sources == 0 {
				return 0
			}
		}
	}
	return sources
}

// A nested invocation owns its envelope and exports only its final leaf's
// business fields. Empty, missing and cyclic definitions export no content.
func (r Registry) finalOutputs(d *Definition, catalog map[string]*Definition) Outputs {
	const own = Envelope | ActionID
	for depth := 1; d != nil && depth <= Depth && !d.Archived && len(d.Steps) > 0; depth++ {
		id := d.Steps[len(d.Steps)-1].Command
		if s, ok := r.Lookup(id); ok {
			return own | s.Outputs
		}
		d = catalog[id]
	}
	return own
}
