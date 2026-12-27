package updates

import (
	"context"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/updatecontrol"
)

var CheckFact = cmdkernel.NewFact[updatecontrol.Fact](70, "update")

func checkTarget(fact updatecontrol.Fact) cmdkernel.Target {
	return cmdkernel.Target{Facts: cmdkernel.Facts{CheckFact.Of(&fact)}}
}

// check is one command that looks for a new version.
type check struct {
	h   Host
	run *updatecontrol.Check
}

func prepareCheck(h Host, args Request) (feature.Intent[Host], error) {
	if err := admit(h, CheckCommand, args.ProjectionToken); err != nil {
		return nil, err
	}
	u := h.Updates()
	run, err := u.control.PrepareCheck(facts{h, &u.task}, u.automatic)
	if err != nil {
		return nil, err
	}
	return &check{h, run}, nil
}

func (v *check) Start(h Host) (feature.Start, error) {
	control := &h.Updates().control
	return feature.Start{Target: checkTarget(control.Fact(v.run.Scope().Metadata())), Release: func() {
		control.ReleaseCheck(v.run)
		v.run = nil
	}}, nil
}

func (v *check) Apply(h Host, e *cmdexec.Execution) error {
	u := h.Updates()
	return u.control.ApplyCheck(checkHost{facts{h, &u.task}, h.CommandWork().Answer(e), h.CommandWork().Worker(e, &u.task)}, v.run)
}

func (v *check) TaskGuard(generation uint64) cmdkernel.Guard {
	u := v.h.Updates()
	if !u.control.ValidCheck(facts{v.h, &u.task}, v.run) || !v.run.Owns(generation) {
		return feature.Gone()
	}
	return cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: "update-check:" + v.run.Scope().Metadata().Target, Generation: generation}}}
}

// checkHost runs one admitted check.
type checkHost struct {
	facts
	answer feature.Answer
	start  func(feature.Work)
}

func (c checkHost) Start(do func(context.Context) (func(updatecontrol.Run[updatecontrol.Fact, updatecontrol.Result]), error)) {
	u := c.h.Updates()
	u.State = u.State.WithInstalling(false)
	c.answer.Report(updatecontrol.Result{})
	c.start(work("check-update", false, checkTarget, do))
}

func (c checkHost) Recorded(version, build string, automatic bool) {
	c.h.Updates().record(c.h, time.Now(), version, build, !automatic || c.h.Environment().Automatic)
}

func (c checkHost) Failed(automatic bool) {
	if automatic {
		c.slot.ReportError("")
	}
	c.h.Updates().checks.RecordFailure(time.Now())
}

// work hands the results of a controller's work to the answer of its command.
func work[F, R any](name string, settles bool, target func(F) cmdkernel.Target, do func(context.Context) (func(updatecontrol.Run[F, R]), error)) feature.Work {
	return feature.Work{Name: name, Settles: settles, Do: func(ctx context.Context) (func(feature.Answer), error) {
		publish, err := do(ctx)
		if publish == nil {
			return nil, err
		}
		return func(answer feature.Answer) { publish(outlet[F, R]{answer, target}) }, err
	}}
}
