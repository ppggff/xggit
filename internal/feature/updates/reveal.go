package updates

import (
	"context"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/updatecontrol"
)

var RevealFact = cmdkernel.NewFact[updatecontrol.RevealFact](50, "recovery")

func revealTarget(fact updatecontrol.RevealFact) cmdkernel.Target {
	return cmdkernel.Target{Facts: cmdkernel.Facts{RevealFact.Of(&fact)}}
}

// reveal is one command that shows the tool which brings the last version back.
type reveal struct {
	h   Host
	run *updatecontrol.Reveal
}

func prepareReveal(h Host, args Request) (feature.Intent[Host], error) {
	if err := admit(h, RevealCommand, args.ProjectionToken); err != nil {
		return nil, err
	}
	u := h.Updates()
	run, err := u.reveals.PrepareReveal(facts{h, &u.reveal})
	if err != nil {
		return nil, err
	}
	return &reveal{h, run}, nil
}

func (v *reveal) Start(h Host) (feature.Start, error) {
	return feature.Start{Target: revealTarget(v.run.Fact()), Release: func() {
		h.Updates().reveals.ReleaseReveal(v.run)
		v.run = nil
	}}, nil
}

func revealStages() feature.EffectPlan {
	return feature.Publishes("update.recovery.reveal.accepted", "update.recovery.reveal.started").Transaction()
}

func (v *reveal) Apply(h Host, e *cmdexec.Execution) error {
	if err := revealStages().BeforeWrite(e); err != nil {
		return err
	}
	u := h.Updates()
	return u.reveals.ApplyReveal(revealHost{facts{h, &u.reveal}, h.CommandWork().Worker(e, &u.reveal)}, v.run)
}

func (v *reveal) TaskGuard(generation uint64) cmdkernel.Guard {
	u := v.h.Updates()
	if !u.reveals.ValidReveal(facts{v.h, &u.reveal}, v.run) || !v.run.Owns(generation) {
		return feature.Gone()
	}
	manager := v.run.Scope().Metadata()
	return cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: "update-recovery:" + v.run.TransactionID(), Generation: generation}, {Lane: "update-manager:" + manager.Target, Generation: manager.Generation}}}
}

// revealHost runs one admitted reveal. The system may already have the request
// when its task is canceled, so the returned outcome settles it.
type revealHost struct {
	facts
	start func(feature.Work)
}

func (r revealHost) Start(do func(context.Context) (func(updatecontrol.Run[updatecontrol.RevealFact, updatecontrol.RevealFact]), error)) {
	r.start(work("reveal-recovery", true, revealTarget, do))
}
