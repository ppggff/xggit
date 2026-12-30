package updatecontrol

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"xggit/internal/selfupdate"
	"xggit/internal/updateexec"
)

type installCandidate struct {
	summary updateexec.Summary
	install func(context.Context) error
	enter   bool
}

func (c installCandidate) Summary() updateexec.Summary { return c.summary }
func (c installCandidate) Install(ctx context.Context, _ string, report func(int64, int64), transact selfupdate.InstallTransaction) error {
	report(2, 10)
	if c.enter {
		return transact(c.install)
	}
	return c.install(ctx)
}

// installHost is both the application and the command's run.
type installHost struct {
	*host
	transaction   selfupdate.Transaction
	workspace     any
	blocked       bool
	checkpointErr error
	snapshotErr   error
	publish       func(Run[InstallFact, InstallFact])
	settled       *Settlement
	result        InstallFact
	ctx           context.Context
	refuse        string
	last          InstallFact
	facts         []InstallFact
}

func (h *installHost) Transaction() selfupdate.Transaction { return h.transaction }
func (h *installHost) Workspace() (any, bool)              { return h.workspace, !h.blocked }
func (h *installHost) Checkpoint() error                   { return h.checkpointErr }
func (h *installHost) Snapshot() ([]selfupdate.StateFile, string, error) {
	return []selfupdate.StateFile{{Path: "settings.json"}}, "key", h.snapshotErr
}
func (h *installHost) Start(work func(context.Context) (func(Run[InstallFact, InstallFact]), error)) {
	h.seq++
	h.busy = true
	h.publish, h.workErr = work(h.ctx)
}
func (h *installHost) Settled(s Settlement) { h.settled = &s; h.calls = append(h.calls, "settled") }
func (h *installHost) Commit(kind string, before, after InstallFact, apply func()) error {
	h.calls = append(h.calls, kind)
	if before != h.last {
		h.calls = append(h.calls, "before does not follow the last commit")
	}
	if h.commitErr != nil {
		return h.commitErr
	}
	if kind == h.refuse {
		return errors.New("refused")
	}
	h.last, h.facts = after, append(h.facts, after)
	apply()
	return nil
}
func (h *installHost) Report(r InstallFact) { h.result = r }

func installFixture(t *testing.T, summary updateexec.Summary, install func(context.Context) error) (*Controller, *installHost) {
	t.Helper()
	base, client := fixture(t)
	client.offer = installCandidate{summary: summary, install: install}
	c := &Controller{}
	check(t, c, base)
	base.calls = nil
	return c, &installHost{host: base, workspace: "original", ctx: context.Background()}
}

func installing(c *Controller, v *Install) bool {
	_, current := c.Running()
	return v != nil && current == v
}

func startInstall(t *testing.T, c *Controller, h *installHost) *Install {
	t.Helper()
	v, err := c.PrepareInstall(h, h.manager.Metadata().StateDir, "6")
	if err != nil {
		t.Fatal(err)
	}
	h.last = v.Fact()
	if err := c.ApplyInstall(h, h, v); err != nil {
		t.Fatal(err)
	}
	return v
}

var admitted = []string{"update.checkpoint.saved", "update.snapshot.captured"}

func TestInstallSavesStateBeforeItsTask(t *testing.T) {
	failed := errors.New("disk full")
	for name, tc := range map[string]struct {
		change func(*installHost)
		want   []string
	}{
		"checkpoint": {func(h *installHost) { h.checkpointErr = failed }, []string{"update_snapshot_failed"}},
		"snapshot":   {func(h *installHost) { h.snapshotErr = failed }, []string{admitted[0], "update_snapshot_failed"}},
		"refused":    {func(h *installHost) { h.commitErr = failed }, admitted[:1]},
		"unrecorded": {func(h *installHost) { h.refuse = admitted[1] }, admitted},
		"blocked":    {func(h *installHost) { h.blocked = true }, nil},
		"workspace":  {func(h *installHost) { h.workspace = "other" }, nil},
		"dead":       {func(h *installHost) { h.dead = true }, nil},
	} {
		c, h := installFixture(t, updateexec.Summary{Version: "1.1.0"}, func(context.Context) error { t.Error("install ran"); return nil })
		v, err := c.PrepareInstall(h, h.manager.Metadata().StateDir, "6")
		if err != nil {
			t.Fatal(err)
		}
		h.last = v.Fact()
		tc.change(h)
		if c.ApplyInstall(h, h, v) == nil || h.publish != nil || installing(c, v) {
			t.Fatal("installation started without saved state", name)
		}
		wantCalls(t, h.host, tc.want...)
	}
}

func TestInstallStartsOnceForItsOwnState(t *testing.T) {
	c, h := installFixture(t, updateexec.Summary{Version: "1.1.0"}, func(context.Context) error { return nil })
	if _, err := c.PrepareInstall(h, "other", "6"); err == nil {
		t.Fatal("manager of another state directory accepted")
	}
	v := startInstall(t, c, h)
	if f := v.Fact(); !f.Checkpointed || f.SnapshotFiles != 1 || f.SnapshotKey != "key" || f != h.result {
		t.Fatal("receipt lost the saved state", f)
	}
	h.calls = nil
	if c.ApplyInstall(h, h, v) == nil || len(h.calls) != 0 || h.seq != 2 {
		t.Fatal("installation started twice", h.calls, h.seq)
	}
}

func TestInstallStopsAtARefusedStage(t *testing.T) {
	tx := selfupdate.Transaction{ID: "tx", Phase: "failed"}
	o := installOutcome{prepared: tx, preparedSaved: true, observed: tx, observedRead: true, err: errors.New("replace failed"),
		outcome: selfupdate.InstallOutcome{Started: true, CandidateVerified: true, PreviousVerified: true, Phase: "failed", TerminalSaved: true, LastSaved: tx}}
	stages := []string{"update.transaction.prepared", "update.transaction.started", "update.application.verified", "update.previous.verified", "update.transaction.settled"}
	invalid := installOutcome{localInvalid: true, err: errors.New("bad build")}
	refuse := func(o installOutcome, kind string, want []string) {
		t.Helper()
		c, h := installFixture(t, updateexec.Summary{Version: "1.1.0"}, func(context.Context) error { return nil })
		v := startInstall(t, c, h)
		h.calls, h.refuse = nil, kind
		c.publishInstall(h, h, v, o)
		wantCalls(t, h.host, want...)
		if _, kept := c.Available(); !kept || h.settled != nil || v.Fact() != h.last {
			t.Fatal("refused stage was applied", kind, v.Fact())
		}
	}
	for i, kind := range stages {
		refuse(o, kind, stages[:i+1])
	}
	refuse(invalid, "update.offer.invalidated", []string{"update.offer.invalidated"})
}

func TestSafeCancellationNeedsAnUntouchedOrRestoredApplication(t *testing.T) {
	safe := installOutcome{err: context.Canceled, outcome: selfupdate.InstallOutcome{Started: true, Phase: "failed", TerminalSaved: true, PreviousVerified: true}}
	for name, tc := range map[string]struct {
		change func(*installOutcome)
		want   bool
	}{
		"verified":    {func(*installOutcome) {}, true},
		"restored":    {func(o *installOutcome) { o.outcome.PreviousVerified, o.outcome.Restored = false, true }, true},
		"not started": {func(o *installOutcome) { o.outcome = selfupdate.InstallOutcome{} }, true},
		"other error": {func(o *installOutcome) { o.err = errors.New("disk full") }, false},
		"unread":      {func(o *installOutcome) { o.loadErr = errors.New("unreadable") }, false},
		"unsaved":     {func(o *installOutcome) { o.outcome.TerminalSaved = false }, false},
		"unverified":  {func(o *installOutcome) { o.outcome.PreviousVerified = false }, false},
		"installed":   {func(o *installOutcome) { o.outcome.Phase = "installed" }, false},
	} {
		o := safe
		tc.change(&o)
		if o.safelyCanceled() != tc.want {
			t.Fatal(name, o)
		}
	}
}

func TestInstallCanceledBeforeBinding(t *testing.T) {
	c, h := installFixture(t, updateexec.Summary{Version: "1.1.0"}, func(context.Context) error {
		t.Fatal("an already canceled task started the download")
		return nil
	})
	ctx, cancel := context.WithCancel(h.ctx)
	cancel()
	h.ctx = ctx
	startInstall(t, c, h)
	if !errors.Is(h.workErr, context.Canceled) {
		t.Fatal("lost cancellation before binding", h.workErr)
	}
	h.calls = nil
	h.publish(h)
	wantCalls(t, h.host, "settled")
	if _, kept := c.Available(); !kept || h.settled == nil || !h.settled.Canceled() {
		t.Fatal("cancellation retired an unstarted offer", h.settled)
	}
}

func TestUnsettledCancellationIsAFailure(t *testing.T) {
	c, h := installFixture(t, updateexec.Summary{Version: "1.1.0"}, func(context.Context) error { return context.Canceled })
	blockJournal(t, h)
	startInstall(t, c, h)
	if h.workErr == nil || errors.Is(h.workErr, context.Canceled) {
		t.Fatal("unreadable journal was reported as a cancellation", h.workErr)
	}
	h.calls = nil
	h.publish(h)
	wantCalls(t, h.host, "settled", "update_install_failed")
	if _, known := h.settled.Transaction(); known || h.settled.Canceled() || h.settled.Completed() {
		t.Fatal("settlement invented a transaction", h.settled)
	}
}

// blockJournal makes the transaction journal unreadable and unwritable.
func blockJournal(t *testing.T, h *installHost) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(h.manager.Metadata().StateDir, "updates/transaction.json"), 0o700); err != nil {
		t.Fatal(err)
	}
}

func TestSettlementShowsTheLastKnownTransaction(t *testing.T) {
	prepared, saved := selfupdate.Transaction{ID: "tx", Phase: "preparing"}, selfupdate.Transaction{ID: "tx", Phase: "installing"}
	other := selfupdate.Transaction{ID: "other"}
	failed := errors.New("failed")
	for name, tc := range map[string]struct {
		o     installOutcome
		want  selfupdate.Transaction
		known bool
	}{
		"journal":        {installOutcome{prepared: prepared, preparedSaved: true, observed: saved, observedRead: true}, saved, true},
		"last saved":     {installOutcome{prepared: prepared, preparedSaved: true, observedRead: true, loadErr: failed, outcome: selfupdate.InstallOutcome{LastSaved: saved}}, saved, true},
		"another's save": {installOutcome{prepared: prepared, preparedSaved: true, observedRead: true, loadErr: failed, outcome: selfupdate.InstallOutcome{LastSaved: other}}, prepared, true},
		"prepared":       {installOutcome{prepared: prepared, preparedSaved: true, observedRead: true, loadErr: failed}, prepared, true},
		"never read":     {installOutcome{err: failed}, selfupdate.Transaction{}, false},
	} {
		c, h := installFixture(t, updateexec.Summary{Version: "1.1.0"}, func(context.Context) error { return nil })
		v := startInstall(t, c, h)
		c.settle(h, v, tc.o)
		if got, known := h.settled.Transaction(); got != tc.want || known != tc.known {
			t.Fatal(name, got, known)
		}
	}
}

func TestInstallPublishesOnlyActualStages(t *testing.T) {
	prepared := selfupdate.Transaction{ID: "tx", Phase: "preparing"}
	saved := func(phase string) selfupdate.Transaction { return selfupdate.Transaction{ID: "tx", Phase: phase} }
	failed := errors.New("replace failed")
	for name, tc := range map[string]struct {
		o         installOutcome
		want      []string
		offerKept bool
		canceled  bool
		phase     string
	}{
		"installed": {
			installOutcome{prepared: prepared, preparedSaved: true, observed: saved("installed"), observedRead: true,
				outcome: selfupdate.InstallOutcome{Started: true, CandidateVerified: true, Phase: "installed", TerminalSaved: true, LastSaved: saved("installed")}},
			[]string{"update.transaction.prepared", "update.transaction.started", "update.application.verified", "update.transaction.settled", "settled"}, false, false, "installed"},
		"unsaved": {
			installOutcome{prepared: prepared, preparedSaved: true, observedRead: true, loadErr: failed, err: failed,
				outcome: selfupdate.InstallOutcome{Started: true, Phase: "installed", LastSaved: saved("installing")}},
			[]string{"update.transaction.prepared", "update.transaction.started", "update.transaction.unsaved", "settled", "update_install_failed"}, true, false, "installing"},
		"restored": {
			installOutcome{prepared: prepared, preparedSaved: true, observed: saved("failed"), observedRead: true, err: failed,
				outcome: selfupdate.InstallOutcome{Started: true, Restored: true, Phase: "failed", TerminalSaved: true, LastSaved: saved("failed")}},
			[]string{"update.transaction.prepared", "update.transaction.started", "update.application.restored", "update.transaction.settled", "settled", "update_install_failed"}, true, false, "failed"},
		"canceled": {
			installOutcome{prepared: prepared, preparedSaved: true, observed: saved("failed"), observedRead: true, err: context.Canceled,
				outcome: selfupdate.InstallOutcome{Started: true, PreviousVerified: true, Phase: "failed", TerminalSaved: true, LastSaved: saved("failed")}},
			[]string{"update.transaction.prepared", "update.transaction.started", "update.previous.verified", "update.transaction.settled", "settled"}, true, true, "failed"},
	} {
		c, h := installFixture(t, updateexec.Summary{Version: "1.1.0"}, func(context.Context) error { return nil })
		v := startInstall(t, c, h)
		h.calls, h.facts = nil, nil
		c.publishInstall(h, h, v, tc.o)
		wantCalls(t, h.host, tc.want...)
		if first := h.facts[0]; !first.Prepared || first.Started || first.LastSavedPhase != "preparing" || h.facts[1].LastSavedPhase != "installing" {
			t.Fatal("stage reported another stage's state", name, h.facts)
		}
		_, kept := c.Available()
		actual, known := h.settled.Transaction()
		if kept != tc.offerKept || h.settled.Canceled() != tc.canceled || !known || actual.Phase != tc.phase || h.result != v.Fact() || h.result.TransactionID != "tx" {
			t.Fatal(name, kept, h.settled, h.result)
		}
		if done, total := c.Progress(); done != 2 || total != 10 {
			t.Fatal("progress was lost", done, total)
		}
	}
}

func TestInstallBeforeItsTransactionKeepsOrRejectsTheOffer(t *testing.T) {
	failed := errors.New("bad build")
	for name, tc := range map[string]struct {
		build   string
		err     error
		ended   bool
		entered bool
		want    []string
		kept    bool
	}{
		"local build":    {build: "7", err: failed, want: []string{"update.offer.invalidated", "settled", "update_install_failed"}},
		"remote":         {err: failed, want: []string{"settled", "update_install_failed"}, kept: true},
		"canceled":       {err: context.Canceled, want: []string{"settled"}, kept: true},
		"local canceled": {build: "7", err: failed, ended: true, want: []string{"settled", "update_install_failed"}, kept: true},
		"local entered":  {build: "7", err: failed, entered: true, want: []string{"settled", "update_install_failed"}, kept: true},
	} {
		c, h := installFixture(t, updateexec.Summary{Version: "1.1.0", Build: tc.build}, nil)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		h.ctx = ctx
		c.offer.capability = installCandidate{summary: c.offer.summary, install: func(context.Context) error {
			if tc.ended {
				cancel()
			}
			return tc.err
		}}
		if tc.entered {
			c.offer.capability = installCandidate{summary: c.offer.summary, enter: true, install: func(context.Context) error { t.Error("installed without a transaction"); return nil }}
			blockJournal(t, h)
		}
		startInstall(t, c, h)
		h.calls = nil
		h.publish(h)
		wantCalls(t, h.host, tc.want...)
		if _, ok := c.Available(); ok != tc.kept || c.LocalRejected() == tc.kept || h.result.OfferInvalidated == tc.kept {
			t.Fatal("wrong offer after a failed download", name)
		}
	}
}

func TestLateInstallNeedsOriginalTarget(t *testing.T) {
	for name, change := range map[string]func(*Controller, *installHost){
		"manager":     func(_ *Controller, h *installHost) { h.manager = &selfupdate.Manager{} },
		"transaction": func(_ *Controller, h *installHost) { h.transaction.ID = "other" },
		"workspace":   func(_ *Controller, h *installHost) { h.workspace = "other" },
		"generation":  func(_ *Controller, h *installHost) { h.seq++ },
		"offer":       func(c *Controller, _ *installHost) { c.rejectLocalOffer() },
		"newer":       func(c *Controller, _ *installHost) { c.install = &Install{progress: &progress{}} },
		"closing":     func(_ *Controller, h *installHost) { h.closing = true },
		"run":         func(_ *Controller, h *installHost) { h.dead = true },
	} {
		c, h := installFixture(t, updateexec.Summary{Version: "1.1.0"}, func(context.Context) error { return errors.New("late") })
		startInstall(t, c, h)
		h.calls = nil
		change(c, h)
		h.publish(h)
		if len(h.calls) != 0 || h.settled != nil {
			t.Fatal("late installation was published", name, h.calls)
		}
	}
	// Installing never calls the backend, so replacing it changes nothing.
	c, h := installFixture(t, updateexec.Summary{Version: "1.1.0"}, func(context.Context) error { return errors.New("late") })
	startInstall(t, c, h)
	h.backend = &backend{}
	h.publish(h)
	if h.settled == nil {
		t.Fatal("installation depends on the backend")
	}
}

func TestInstallCancelAndRelease(t *testing.T) {
	c, h := installFixture(t, updateexec.Summary{Version: "1.1.0"}, func(context.Context) error { return context.Canceled })
	v := startInstall(t, c, h)
	c.RequestInstallCancel(v, "request")
	if !c.CancelRequested() {
		t.Fatal("cancel request was lost")
	}
	h.publish(h)
	if h.result.CancelRequestID != "request" || h.result.Downloaded != 2 {
		t.Fatal(h.result)
	}
	h.busy = false
	next := startInstall(t, c, h)
	if c.ReleaseInstall(v, h.manager) || !installing(c, next) || v.task.manager != nil || v.offer != nil || v.progress != nil || v.workspace != nil {
		t.Fatal("releasing an old installation touched the new one or kept authority")
	}
	v.LockProgress()()
	if !c.ReleaseInstall(next, h.manager) || c.CancelRequested() || installing(c, next) {
		t.Fatal("current installation was not released")
	}
	h.busy = false
	if last := startInstall(t, c, h); c.ReleaseInstall(last, &selfupdate.Manager{}) || installing(c, last) {
		t.Fatal("installation was attributed to another manager")
	}
	if done, _ := c.Progress(); done != 0 {
		t.Fatal("unsettled installation left numbers", done)
	}
}
