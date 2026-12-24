package feature

import (
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
)

// Step is what one feature does for a command of another, or of the
// application itself.
type Step struct {
	Start
	apply func(*cmdexec.Execution) error
	guard func(generation uint64) cmdkernel.Guard
}

func NewStep[H Host](h H, intent Intent[H]) (*Step, error) {
	start, err := intent.Start(h)
	if err != nil {
		return nil, err
	}
	v := &Step{Start: start, apply: func(e *cmdexec.Execution) error { return intent.Apply(h, e) }}
	if reader, ok := intent.(Reader); ok {
		v.guard = reader.TaskGuard
	}
	return v, nil
}

func (v *Step) Apply(e *cmdexec.Execution) error { return v.apply(e) }

// TaskGuard describes what the results still belong to. A step that ends with
// Apply has none.
func (v *Step) TaskGuard(generation uint64) cmdkernel.Guard {
	if v.guard == nil {
		return Gone()
	}
	return v.guard(generation)
}
