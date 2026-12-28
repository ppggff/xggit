package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"xggit/internal/buildinfo"
	"xggit/internal/feature"
	"xggit/internal/feature/updates"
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
	h, control := &updateOfferHost{manager: m, info: info}, updateControl(a)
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
	_, err := updateControl(a).PrepareInstall(updateFacts{a}, filepath.Clean(filepath.Dir(prefPath())), "")
	return err == nil
}

// updateFacts are the application as the controllers see it.
type updateFacts struct{ a *App }

func (f updateFacts) Closing() bool                       { return f.a.closing }
func (f updateFacts) ProjectionToken() string             { return f.a.updates.Token(f.a.commands.run) }
func (f updateFacts) Manager() *selfupdate.Manager        { return f.a.updates.Manager() }
func (f updateFacts) Transaction() selfupdate.Transaction { return f.a.updates.State.Transaction() }
func (f updateFacts) Workspace() (any, bool)              { w := f.a.openWorkspace(); return w, w != nil }
func (f updateFacts) Job() (uint64, bool) {
	return f.a.updates.Task().Seq, f.a.updates.Task().Busy
}

func updateCandidateVersion(a *App) string {
	offer, _ := updateControl(a).Available()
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
	setUpdateManager(a, m)
	setUpdateBackend(a, updates.NewBackend(client, nil))
	t.Cleanup(func() { a.updates.Task().Stop(); m.Close(); buildinfo.Feed, buildinfo.PublicKey = feed, key })
	return a, m, q, client
}

func TestUpdateCheckPublishesOriginalApplicationAndOfferWithoutGit(t *testing.T) {
	a, m, q, client := updateCommandFixture(t)
	client.check = func(context.Context) (updateexec.Candidate, error) {
		return &updateCheckFixtureCandidate{info: updateexec.Summary{Version: "1.1.0", Notes: "owned note"}}, nil
	}
	r := a.ExecuteUICommand(a.pageCommandRequest("updates.check", `{}`))
	if r.Status != "accepted" || a.updates.Task().Binding != nil || !a.updates.Task().Busy {
		t.Fatal(r.Status, r.Error)
	}
	if check, _ := updateControl(a).Running(); check == nil {
		t.Fatal("admitted check is not current")
	}
	awaitDiagnosticOwner(t, q)()
	got := mustUICommandResult(t, a, r.RequestID)
	facts := presentationFacts(got, "update.checked")
	installable := updateInstallable(a)
	data, ok := got.Data.(updatecontrol.Result)
	if got.Status != "completed" || len(facts) != 1 || !ok || !data.Checked || !data.Available || data.Version != "1.1.0" || a.updates.Summary(a.updatesHost()).Candidate != "1.1.0" || updates.CheckFact.In(facts[0].After).Target != m.Metadata().Target || updates.CheckFact.In(facts[0].After).Identity != "test.xggit" || !installable {
		t.Fatal(got.Status, got.Error, got.Data)
	}
	if check, _ := updateControl(a).Running(); check != nil || !reflect.DeepEqual(taskGuardOf(a.commands.Execution(r.RequestID), a.updates.Task().Seq), feature.Gone()) {
		t.Fatal("terminal retained execution authority")
	}
	updates.CheckFact.In(facts[0].After).Version = "mutated"
	if updates.CheckFact.In(presentationFacts(mustUICommandResult(t, a, r.RequestID), "update.checked")[0].After).Version != "1.1.0" {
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
			if updateCandidateVersion(a) == "" || updateControl(a).OfferVersion() != 3 {
				t.Fatal("starting a recheck retired the existing offer", r.Status, r.Error)
			}
			awaitDiagnosticOwner(t, q)()
			got := mustUICommandResult(t, a, r.RequestID)
			if mode == "no-update" {
				if got.Status != "completed" || !updateControl(a).Checked() || updateCandidateVersion(a) != "" ||
					updateControl(a).OfferVersion() != 4 || len(presentationFacts(got, "update.checked")) != 1 {
					t.Fatal(got.Status, got.Error)
				}
			} else {
				if got.Status != "failed" || got.Error.Code != "update_check_failed" || !updateControl(a).Checked() ||
					updateCandidateVersion(a) != "1.0.9" ||
					updateControl(a).OfferVersion() != 3 || len(presentationFacts(got, "update.checked")) != 0 {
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
				setUpdateManager(a, &selfupdate.Manager{})
			case "backend":
				setUpdateBackend(a, updates.NewBackend(client, nil))
			case "generation":
				a.updates.Task().Stop()
			case "close":
				m.Close()
			case "cancel":
				a.updates.Task().Stop()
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
	if got := a.ExecuteUICommand(a.pageCommandRequest("updates.check", `{"projectionToken":"old"}`)); got.Status != "rejected" || a.updates.Task().Busy {
		t.Fatal("old token started IO")
	}
	setUpdateBackend(a, nil)
	if got := a.ExecuteUICommand(a.pageCommandRequest("updates.check", `{}`)); got.Status != "rejected" || a.updates.Task().Busy {
		t.Fatal("missing execution backend accepted")
	}
}

// The service can complete without returning its context error. Only the
// retained check deadline decides whether that result may be published.
func TestUpdateCheckExpiredServiceCannotPublishOffer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _, q, client := updateCommandFixture(t)
		client.check = func(ctx context.Context) (updateexec.Candidate, error) {
			<-ctx.Done()
			return &updateCheckFixtureCandidate{info: updateexec.Summary{Version: "1.1.0"}}, nil
		}
		start := time.Now()
		r := a.ExecuteUICommand(a.pageCommandRequest("updates.check", `{}`))
		if r.Status != "accepted" {
			t.Fatal(r.Status, r.Error)
		}
		select {
		case done := <-q:
			if elapsed := time.Since(start); elapsed != 20*time.Second {
				t.Fatalf("unexpected deadline after %v", elapsed)
			}
			done()
		case <-time.After(25 * time.Second):
			t.Fatal("expired check never settled")
		}
		got := mustUICommandResult(t, a, r.RequestID)
		if got.Status != "failed" || got.Error == nil || got.Error.Code != "update_check_failed" || updateControl(a).Checked() || updateCandidateVersion(a) != "" || len(presentationFacts(got, "update.checked")) != 0 {
			t.Fatal("expired service became success", got.Status, got.Error)
		}
	})
}

func TestUpdateCheckProjectionAndRestorationNeverExecuteService(t *testing.T) {
	a, _, _, client := updateCommandFixture(t)
	calls := 0
	client.check = func(context.Context) (updateexec.Candidate, error) { calls++; return nil, nil }
	d, ok := findCommand("updates.check")
	if !ok || commandNeedsForm(d) {
		t.Fatal("optional version forced parameter form")
	}
	first := a.updates.Summary(a.updatesHost())
	for i := 0; i < 3; i++ {
		a.UIState()
		a.updates.Summary(a.updatesHost())
	}
	a.resume = &workspaceRuntime{panels: &savedPanels{savedUpdates: savedUpdates{Updates: true}}}
	a.restorePanels()
	if calls != 0 || a.updates.Task().Busy || updateControl(a).Checked() || updateCandidateVersion(a) != "" || first.Token == "" {
		t.Fatal("query/restore executed update")
	}
}
