package updates

import (
	"context"
	"fmt"

	"xggit/internal/buildinfo"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/selfupdate"
	"xggit/internal/updatecontrol"
)

var InstallFact = cmdkernel.NewFact[updatecontrol.InstallFact](60, "installation")

func installTarget(fact updatecontrol.InstallFact) cmdkernel.Target {
	return cmdkernel.Target{Facts: cmdkernel.Facts{InstallFact.Of(&fact)}}
}

// install is one command that installs the version found by the last check.
type install struct {
	h   Host
	run *updatecontrol.Install
}

func prepareInstall(h Host, args Request) (feature.Intent[Host], error) {
	if err := admit(h, InstallCommand, args.ProjectionToken); err != nil {
		return nil, err
	}
	u := h.Updates()
	run, err := u.control.PrepareInstall(facts{h, &u.task}, h.Environment().StateDir, buildinfo.Build)
	if err != nil {
		return nil, err
	}
	return &install{h, run}, nil
}

func (v *install) Start(h Host) (feature.Start, error) {
	return feature.Start{Target: installTarget(v.run.Fact()), Release: func() {
		if u := h.Updates(); u.control.ReleaseInstall(v.run, u.manager) {
			u.State = u.State.WithInstalling(false)
		}
		v.run = nil
	}}, nil
}

func (v *install) valid() bool {
	u := v.h.Updates()
	return u.control.ValidInstall(facts{v.h, &u.task}, v.run)
}

func installStages() feature.EffectPlan {
	return feature.Publishes("update.application.restored", "update.application.verified", "update.checkpoint.saved", "update.offer.invalidated", "update.previous.verified", "update.snapshot.captured", "update.transaction.prepared", "update.transaction.settled", "update.transaction.started", "update.transaction.unsaved").Transaction()
}

func (v *install) Apply(h Host, e *cmdexec.Execution) error {
	if err := installStages().BeforeWrite(e); err != nil {
		return err
	}
	u := h.Updates()
	admitted := admittedInstall{outlet[updatecontrol.InstallFact, updatecontrol.InstallFact]{h.CommandWork().Answer(e), installTarget}, v, &u.task}
	return u.control.ApplyInstall(installHost{facts{h, &u.task}, h.CommandWork().Worker(e, &u.task), v.run}, admitted, v.run)
}

func (v *install) TaskGuard(generation uint64) cmdkernel.Guard {
	if !v.valid() || !v.run.Owns(generation) {
		return feature.Gone()
	}
	return cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: "update-install:" + v.run.Scope().Metadata().Target, Generation: generation}}}
}

// admittedInstall publishes what is saved before the installation has a task.
type admittedInstall struct {
	outlet[updatecontrol.InstallFact, updatecontrol.InstallFact]
	install *install
	slot    *cmdexec.Slot
}

func (a admittedInstall) Commit(kind string, before, after updatecontrol.InstallFact, apply func()) error {
	if !a.install.valid() {
		return fmt.Errorf("原安装目标已变化")
	}
	return a.outlet.Commit(kind, before, after, apply)
}

func (a admittedInstall) Fail(code, message string) {
	a.slot.ReportError(message)
	a.outlet.Fail(code, message)
}

// installHost runs one admitted installation. An installed application cannot
// be taken back by a late cancellation, so the returned outcome settles it.
type installHost struct {
	facts
	start func(feature.Work)
	run   *updatecontrol.Install
}

func (i installHost) Checkpoint() error { return i.h.Checkpoint() }

func (i installHost) Snapshot() ([]selfupdate.StateFile, string, error) {
	files, err := i.h.Snapshot()
	if err != nil {
		return nil, "", err
	}
	return files, cmdkernel.Key(files), nil
}

func (i installHost) Start(do func(context.Context) (func(updatecontrol.Run[updatecontrol.InstallFact, updatecontrol.InstallFact]), error)) {
	u := i.h.Updates()
	u.State = u.State.WithInstalling(true)
	i.start(work("install-update", true, installTarget, do))
}

func (i installHost) Settled(s updatecontrol.Settlement) {
	u := i.h.Updates()
	next := u.State.WithInstalling(false)
	if transaction, ok := s.Transaction(); ok {
		next = next.WithTransaction(transaction)
	}
	if s.Staged() {
		next = next.WithStaged(i.run.Fact().TransactionID)
	}
	u.State = next
	switch {
	case s.Canceled():
		i.slot.SetOutcome("canceled", false, i.h.Text("下载已取消"))
	case s.Err() != nil:
		i.slot.SetOutcome("error", false, s.Err().Error())
	case s.Completed():
		i.slot.SetOutcome("ok", true, "")
	}
}
