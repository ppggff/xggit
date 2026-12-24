package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"xggit/internal/buildinfo"
	"xggit/internal/cmdexec"
	"xggit/internal/selfupdate"
	"xggit/internal/updatecontrol"
	"xggit/internal/updateexec"
)

type updateCheckFixtureClient struct {
	localRejected bool
	target        string
	check         func(context.Context) (updateexec.Candidate, error)
}

func (c *updateCheckFixtureClient) Target() string { return c.target }
func (c *updateCheckFixtureClient) Check(ctx context.Context) (updateexec.Candidate, updateexec.CheckInfo, error) {
	offer, err := c.check(ctx)
	return offer, updateexec.CheckInfo{LocalRejected: c.localRejected}, err
}

type updateCheckFixtureCandidate struct{ info updateexec.Summary }

func (c *updateCheckFixtureCandidate) Summary() updateexec.Summary { return c.info }
func (c *updateCheckFixtureCandidate) Install(context.Context, string, func(int64, int64), selfupdate.InstallTransaction) error {
	return errors.New("check fixture cannot install")
}

// updateOfferHost publishes one real controller check without an App task.
type updateOfferHost struct {
	manager *selfupdate.Manager
	info    updateexec.Summary
	seq     uint64
	err     error
}

func (h *updateOfferHost) Closing() bool                         { return false }
func (h *updateOfferHost) ProjectionToken() string               { return "seed" }
func (h *updateOfferHost) Manager() *selfupdate.Manager          { return h.manager }
func (h *updateOfferHost) Backend() updatecontrol.Backend        { return h }
func (h *updateOfferHost) UpdateChecker() updateexec.Checker     { return h }
func (h *updateOfferHost) RecoveryRevealer() updateexec.Revealer { return nil }
func (h *updateOfferHost) Target() string                        { return h.manager.Metadata().Target }
func (h *updateOfferHost) Job() (uint64, bool)                   { return h.seq, false }
func (h *updateOfferHost) Recorded(string, string, bool)         {}
func (h *updateOfferHost) Failed(bool)                           {}
func (h *updateOfferHost) Live() bool                            { return true }
func (h *updateOfferHost) Report(updatecontrol.Result)           {}
func (h *updateOfferHost) Fail(_, message string)                { h.err = errors.New(message) }
func (h *updateOfferHost) Check(context.Context) (updateexec.Candidate, updateexec.CheckInfo, error) {
	return &updateCheckFixtureCandidate{info: h.info}, updateexec.CheckInfo{}, nil
}
func (h *updateOfferHost) Commit(_ string, _, _ updatecontrol.Fact, apply func()) error {
	apply()
	return nil
}
func (h *updateOfferHost) Start(work func(context.Context) (func(updatecontrol.Run[updatecontrol.Fact, updatecontrol.Result]), error)) {
	h.seq++
	publish, err := work(context.Background())
	if h.err = err; publish != nil {
		publish(h)
	}
}

// seedUpdateOffer installs an offer through the controller's own check, so
// tests cannot build a state that a check could not produce.
func seedUpdateOffer(t *testing.T, a *App, info updateexec.Summary) {
	t.Helper()
	root := t.TempDir()
	target := filepath.Join(root, "seed.app")
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	m, err := selfupdate.Open(target, root, "test.xggit.seed", "1.0.0", "darwin-test")
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	h, control := &updateOfferHost{manager: m, info: info}, &a.updates.checkControl
	v, err := control.PrepareCheck(h, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := control.ApplyCheck(h, v); err != nil || h.err != nil {
		t.Fatal(err, h.err)
	}
	control.ReleaseCheck(v)
	if got, ok := control.Available(); !ok || got != info {
		t.Fatal("offer was not seeded", got, ok)
	}
}

func updateInstallable(a *App) bool {
	_, err := a.updates.checkControl.PrepareInstall(updateHost{a, &a.updates.job}, filepath.Clean(filepath.Dir(prefPath())), "")
	return err == nil
}

func updateCandidateVersion(a *App) string {
	offer, _ := a.updates.checkControl.Available()
	return offer.Version
}

func updateCommandFixture(t *testing.T) (*App, *selfupdate.Manager, chan func(), *updateCheckFixtureClient) {
	t.Helper()
	a, _, _ := operationFixture(t)
	q := fileSelectionQueue(a)
	target := filepath.Join(t.TempDir(), "owned.app")
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	m, err := selfupdate.Open(target, filepath.Dir(prefPath()), "test.xggit", "1.0.0", "darwin-test")
	if err != nil {
		t.Fatal(err)
	}
	feed, key := buildinfo.Feed, buildinfo.PublicKey
	buildinfo.Feed, buildinfo.PublicKey = "http://127.0.0.1/owned-fixture", "owned-fixture"
	client := &updateCheckFixtureClient{target: m.Metadata().Target, check: func(context.Context) (updateexec.Candidate, error) { return nil, nil }}
	a.updates.manager = m
	a.updates.backend = &updateBackend{checker: client}
	t.Cleanup(func() { a.updates.job.Stop(); m.Close(); buildinfo.Feed, buildinfo.PublicKey = feed, key })
	return a, m, q, client
}

func TestUpdateCheckPublishesOriginalApplicationAndOfferWithoutGit(t *testing.T) {
	a, m, q, client := updateCommandFixture(t)
	client.check = func(context.Context) (updateexec.Candidate, error) {
		return &updateCheckFixtureCandidate{info: updateexec.Summary{Version: "1.1.0", Notes: "owned note"}}, nil
	}
	r := a.ExecuteUICommand(a.pageCommandRequest("updates.check", `{}`))
	if r.Status != "accepted" || a.updates.job.Binding != nil || !a.updates.job.Busy {
		t.Fatal(r.Status, r.Error)
	}
	check := auxiliaryOf(a.commands.executions[r.RequestID]).updateCheck
	if !a.updates.checkControl.CurrentCheck(check) {
		t.Fatal("admitted check is not current")
	}
	awaitDiagnosticOwner(t, q)()
	got := mustUICommandResult(t, a, r.RequestID)
	facts := presentationFacts(got, "update.checked")
	installable := updateInstallable(a)
	data, ok := got.Data.(updatecontrol.Result)
	if got.Status != "completed" || len(facts) != 1 || !ok || !data.Checked || !data.Available || data.Version != "1.1.0" || a.updateUIState().Candidate != "1.1.0" || updateFact.In(facts[0].After).Target != m.Metadata().Target || updateFact.In(facts[0].After).Identity != "test.xggit" || !installable {
		t.Fatal(got.Status, got.Error, got.Data)
	}
	if auxiliaryOf(a.commands.executions[r.RequestID]).updateCheck != nil || a.updates.checkControl.CurrentCheck(check) {
		t.Fatal("terminal retained execution authority")
	}
	updateFact.In(facts[0].After).Version = "mutated"
	if updateFact.In(presentationFacts(mustUICommandResult(t, a, r.RequestID), "update.checked")[0].After).Version != "1.1.0" {
		t.Fatal("returned receipt aliases cached offer")
	}
}

func TestUpdateCheckReplacesOldOfferOnlyAfterSuccess(t *testing.T) {
	for _, mode := range []string{"failure", "no-update", "invalid"} {
		t.Run(mode, func(t *testing.T) {
			a, _, q, client := updateCommandFixture(t)
			for range 3 {
				seedUpdateOffer(t, a, updateexec.Summary{Version: "1.0.9"})
			}
			client.check = func(context.Context) (updateexec.Candidate, error) {
				switch mode {
				case "failure":
					return nil, errors.New("owned check failure")
				case "invalid":
					return &updateCheckFixtureCandidate{info: updateexec.Summary{Version: "invalid"}}, nil
				}
				return nil, nil
			}
			r := a.ExecuteUICommand(a.pageCommandRequest("updates.check", `{}`))
			if updateCandidateVersion(a) == "" || a.updates.checkControl.OfferVersion() != 3 {
				t.Fatal("starting a recheck retired the existing offer", r.Status, r.Error)
			}
			awaitDiagnosticOwner(t, q)()
			got := mustUICommandResult(t, a, r.RequestID)
			if mode == "no-update" {
				if got.Status != "completed" || !a.updates.checkControl.Checked() || updateCandidateVersion(a) != "" ||
					a.updates.checkControl.OfferVersion() != 4 || len(presentationFacts(got, "update.checked")) != 1 {
					t.Fatal(got.Status, got.Error)
				}
			} else {
				if got.Status != "failed" || got.Error.Code != "update_check_failed" || !a.updates.checkControl.Checked() ||
					updateCandidateVersion(a) != "1.0.9" ||
					a.updates.checkControl.OfferVersion() != 3 || len(presentationFacts(got, "update.checked")) != 0 {
					t.Fatal("failed read became business success", got.Status, got.Error)
				}
			}
		})
	}
}

func TestUpdateCheckLateResultCannotCrossManagerBackendOrTask(t *testing.T) {
	for _, mode := range []string{"manager", "backend", "generation", "close", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			a, m, q, client := updateCommandFixture(t)
			client.check = func(context.Context) (updateexec.Candidate, error) {
				return &updateCheckFixtureCandidate{info: updateexec.Summary{Version: "1.1.0"}}, nil
			}
			r := a.ExecuteUICommand(a.pageCommandRequest("updates.check", `{}`))
			late := awaitDiagnosticOwner(t, q)
			switch mode {
			case "manager":
				a.updates.manager = &selfupdate.Manager{}
			case "backend":
				a.updates.backend = &updateBackend{checker: client}
			case "generation":
				a.updates.job.Stop()
			case "close":
				m.Close()
			case "cancel":
				a.updates.job.Stop()
			}
			late()
			got := mustUICommandResult(t, a, r.RequestID)
			if got.Status != "canceled" || updateCandidateVersion(a) != "" || len(presentationFacts(got, "update.checked")) != 0 {
				t.Fatal("late result installed into replacement", mode, got.Status, got.Error)
			}
		})
	}
}

func TestUpdateCheckRejectsMissingBackendContractAndOldToken(t *testing.T) {
	a, _, _, _ := updateCommandFixture(t)
	if got := a.ExecuteUICommand(a.pageCommandRequest("updates.check", `{"projectionToken":"old"}`)); got.Status != "rejected" || a.updates.job.Busy {
		t.Fatal("old token started IO")
	}
	a.updates.backend = nil
	if got := a.ExecuteUICommand(a.pageCommandRequest("updates.check", `{}`)); got.Status != "rejected" || a.updates.job.Busy {
		t.Fatal("missing execution backend accepted")
	}
	if err := a.applyAuxiliary(&cmdexec.Execution{Result: cmdexec.Result{CommandID: "updates.check"}}); err == nil {
		t.Fatal("missing formal read contract accepted")
	}

}

// The service can complete without returning its context error. Only the
// retained check deadline decides whether that result may be published.
func TestUpdateCheckExpiredServiceCannotPublishOffer(t *testing.T) {
	a, _, q, client := updateCommandFixture(t)
	client.check = func(ctx context.Context) (updateexec.Candidate, error) {
		<-ctx.Done()
		return &updateCheckFixtureCandidate{info: updateexec.Summary{Version: "1.1.0"}}, nil
	}
	r := a.ExecuteUICommand(a.pageCommandRequest("updates.check", `{}`))
	select {
	case done := <-q:
		done()
	case <-time.After(25 * time.Second):
		t.Fatal("expired check never settled")
	}
	got := mustUICommandResult(t, a, r.RequestID)
	if got.Status != "failed" || got.Error.Code != "update_check_failed" || a.updates.checkControl.Checked() || updateCandidateVersion(a) != "" || len(presentationFacts(got, "update.checked")) != 0 {
		t.Fatal("expired service became success", got.Status, got.Error)
	}
}

func TestUpdateCheckProjectionAndRestorationNeverExecuteService(t *testing.T) {
	a, _, _, client := updateCommandFixture(t)
	calls := 0
	client.check = func(context.Context) (updateexec.Candidate, error) { calls++; return nil, nil }
	d, ok := findCommand("updates.check")
	if !ok || commandNeedsForm(d) {
		t.Fatal("optional version forced parameter form")
	}
	first := a.updateUIState()
	for i := 0; i < 3; i++ {
		a.UIState()
		a.updateUIState()
	}
	a.resume = &workspaceRuntime{panels: &savedPanels{Updates: true}}
	a.restorePanels()
	if calls != 0 || a.updates.job.Busy || a.updates.checkControl.Checked() || updateCandidateVersion(a) != "" || first.Token == "" {
		t.Fatal("query/restore executed update")
	}
}
