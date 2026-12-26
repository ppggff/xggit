// Cross-feature coordination. Bind the prepared cancellation to its live task before publication.
package app

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/sequence"
)

type sequenceHost struct{ featureHost }

func (h sequenceHost) SequenceResult(id string) (sequence.Run, bool) { return h.a.sequenceResult(id) }
func (h sequenceHost) Live(id string) bool                           { return h.a.commands.sequences.live[id] != nil }
func (h sequenceHost) RequestCancel(c sequence.Cancel) (feature.Intent[sequence.Host], error) {
	a := h.a
	after, kind, changed := c.Effect()
	v := &auxiliaryIntent{kind: kind, changed: changed, after: after, swap: func() {}}
	if changed {
		r := a.commands.sequences.live[c.ID()]
		v.swap = func() {
			a.stopSequence(r, "canceled", &cmdkernel.Error{Code: "canceled", Message: a.tr("用户取消了组合")})
		}
	}
	return &linkedCommand[sequence.Host, auxiliaryIntent]{value: v, start: a.beginAuxiliary, apply: a.applyAuxiliary}, nil
}
