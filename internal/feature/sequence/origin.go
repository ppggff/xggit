package sequence

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/commandschema"
)

// Origin lives only on the current stack. It must not be serialized into the
// run summary, reconstructed from text, or recovered from a previous run.
type Origin struct {
	Owner    cmdkernel.Owner
	Instance uint64
	Field    commandschema.Outputs
}

type Published struct {
	Outputs map[string]string
	Origin  Origin
}

func (f *frame) remember(step string, source Origin) {
	if source.Owner == (cmdkernel.Owner{}) {
		return
	}
	if f.origins == nil {
		f.origins = map[string]Origin{}
	}
	f.origins[step] = source
}

// Follow the same wire as the value, even when an outer result has become a
// parameter of a child. Literals and caller inputs don't claim provenance.
func (f *frame) sources(step commandschema.Step) map[string]Origin {
	var out map[string]Origin
	for _, b := range step.Bindings {
		var src Origin
		if b.Source == "step" {
			src = f.origins[b.Step]
			src.Field = commandschema.Output(b.Field)
		} else {
			src = f.inputOrigins[b.Input]
		}
		if src.Field == 0 {
			continue
		}
		if out == nil {
			out = map[string]Origin{}
		}
		out[b.Argument] = src
	}
	return out
}
