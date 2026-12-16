package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"xggit/internal/buildinfo"
	"xggit/internal/selfupdate"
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
	t.Cleanup(func() { a.updates.job.stop(); m.Close(); buildinfo.Feed, buildinfo.PublicKey = feed, key })
	return a, m, q, client
}

func TestUpdateCheckPublishesOriginalApplicationAndOfferWithoutGit(t *testing.T) {
	a, m, q, client := updateCommandFixture(t)
	client.check = func(context.Context) (updateexec.Candidate, error) {
		return &updateCheckFixtureCandidate{info: updateexec.Summary{Version: "1.1.0", Notes: "owned note"}}, nil
	}
	r := a.ExecuteUICommand(a.pageCommandRequest("updates.check", `{}`))
	if r.Status != "accepted" || a.updates.job.binding != nil || !a.updates.job.busy {
		t.Fatal(r.Status, r.Error)
	}
	awaitDiagnosticOwner(t, q)()
	got := mustUICommandResult(t, a, r.RequestID)
	facts := presentationFacts(got, "update.checked")
	data, ok := got.Data.(updateCheckResult)
	if got.Status != "completed" || len(facts) != 1 || !ok || !data.Checked || !data.Available || data.Version != "1.1.0" || a.updateUIState().Candidate != "1.1.0" || facts[0].After.Update.Target != m.Metadata().Target || facts[0].After.Update.Identity != "test.xggit" || a.updates.candidate.capability == nil {
		t.Fatal(got.Status, got.Error, got.Data)
	}
	if a.commands.executions[r.RequestID].auxiliary.updateCheck != nil || a.updates.currentCheck != nil {
		t.Fatal("terminal retained execution authority")
	}
	facts[0].After.Update.Version = "mutated"
	if presentationFacts(mustUICommandResult(t, a, r.RequestID), "update.checked")[0].After.Update.Version != "1.1.0" {
		t.Fatal("returned receipt aliases cached offer")
	}
}

func TestUpdateCheckReplacesOldOfferOnlyAfterSuccess(t *testing.T) {
	for _, mode := range []string{"failure", "no-update", "invalid"} {
		t.Run(mode, func(t *testing.T) {
			a, _, q, client := updateCommandFixture(t)
			a.updates.candidate = &updateOffer{Summary: updateexec.Summary{Version: "1.0.9"}, version: 3}
			a.updates.offerVersion = 3
			a.updates.checked = true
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
			if a.updates.candidate == nil || a.updates.offerVersion != 3 {
				t.Fatal("starting a recheck retired the existing offer", r.Status, r.Error)
			}
			awaitDiagnosticOwner(t, q)()
			got := mustUICommandResult(t, a, r.RequestID)
			if mode == "no-update" {
				if got.Status != "completed" || !a.updates.checked || a.updates.candidate != nil ||
					a.updates.offerVersion != 4 || len(presentationFacts(got, "update.checked")) != 1 {
					t.Fatal(got.Status, got.Error)
				}
			} else {
				if got.Status != "failed" || got.Error.Code != "update_check_failed" || !a.updates.checked ||
					a.updates.candidate == nil || a.updates.candidate.Version != "1.0.9" ||
					a.updates.offerVersion != 3 || len(presentationFacts(got, "update.checked")) != 0 {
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
				a.updates.job.stop()
			case "close":
				m.Close()
			case "cancel":
				a.updates.job.stop()
			}
			late()
			got := mustUICommandResult(t, a, r.RequestID)
			if got.Status != "canceled" || a.updates.candidate != nil || len(presentationFacts(got, "update.checked")) != 0 {
				t.Fatal("late result installed into replacement", mode, got.Status, got.Error)
			}
		})
	}
}

func TestUpdateCheckRejectsMissingBackendContractAndOldToken(t *testing.T) {
	a, _, _, _ := updateCommandFixture(t)
	if got := a.ExecuteUICommand(a.pageCommandRequest("updates.check", `{"projectionToken":"old"}`)); got.Status != "rejected" || a.updates.job.busy {
		t.Fatal("old token started IO")
	}
	a.updates.backend = nil
	if got := a.ExecuteUICommand(a.pageCommandRequest("updates.check", `{}`)); got.Status != "rejected" || a.updates.job.busy {
		t.Fatal("missing execution backend accepted")
	}
	if err := a.applyAuxiliary(&uiCommandExecution{result: UICommandResult{CommandID: "updates.check"}}); err == nil {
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
	if got.Status != "failed" || got.Error.Code != "update_check_failed" || a.updates.checked || a.updates.candidate != nil || len(presentationFacts(got, "update.checked")) != 0 {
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
	if calls != 0 || a.updates.job.busy || a.updates.checked || a.updates.candidate != nil || first.Token == "" {
		t.Fatal("query/restore executed update")
	}
}
