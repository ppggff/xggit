package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/diagnostic"
	"xggit/internal/logconsole"
)

// Preparation captures a value plan and the exact Store before starting work.
func TestDiagnosticReadPreparationOwnsStoreLifetimeAndDoesNotStartWork(t *testing.T) {
	a := diagnosticCommandFixture(t)
	fileSelectionQueue(a)
	a.diagnostic.open = false
	a.diagnostic.query = "retain ordinary log query"
	before, roots := a.diagnosticConsoleState(), len(a.commands.executions)
	v, err := a.resolveDiagnosticRead("diagnostics.open", cmdexec.Args{}, logconsole.OpenContext{})
	if err != nil || v.store != diagnostic.Default || !a.diagnosticReadValid(v) || v.plan.After.Query != before.Query || v.plan.After.Epoch != before.Epoch+1 || !v.plan.After.Open || a.diagnosticConsoleState() != before || len(a.commands.executions) != roots || a.diagnostic.job.Busy || a.diagnostic.liveJob.Busy {
		t.Fatal("read preparation borrowed or executed state", err)
	}
	a.diagnostic.consoleEpoch++
	if a.diagnosticReadValid(v) {
		t.Fatal("replaced console retained original read contract")
	}
}

func startDiagnosticReadCore(t *testing.T, a *App, id string) (*cmdexec.Execution, *diagnosticReadIntent, chan func()) {
	t.Helper()
	q := fileSelectionQueue(a)
	v, err := a.resolveDiagnosticRead(id, cmdexec.Args{}, logconsole.OpenContext{})
	if err != nil {
		t.Fatal(err)
	}
	e, err := a.newAuxiliaryExecution(cmdexec.Result{RequestID: "owned-read-core", CommandID: id}, diagnosticReadAuxiliary(v))
	if err != nil {
		t.Fatal(err)
	}
	a.commands.executions = map[string]*cmdexec.Execution{e.Result.RequestID: e}
	a.commands.active = e
	err = a.applyAuxiliary(e)
	e.Kernel.FinishBody(err)
	a.commands.active = nil
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		a.diagnostic.job.Stop()
		a.diagnostic.liveJob.Stop()
		a.releaseDiagnosticLifetime()
		e.Kernel.Cancel("fixture_done", "done")
	})
	return e, v, q
}

func TestDiagnosticReadCorePublishesActualOwnedStoreSnapshotAndReleases(t *testing.T) {
	prior := diagnostic.Default
	store := diagnostic.New()
	diagnostic.Default = store
	t.Cleanup(func() { store.Close(context.Background()); diagnostic.Default = prior })
	store.StartDisk(t.TempDir())
	_, done := store.Begin(context.Background(), "", "git", "log")
	done("ok", 0)
	a := diagnosticCommandFixture(t)
	a.diagnostic.open = false
	e, v, q := startDiagnosticReadCore(t, a, "diagnostics.open")
	r := waitReadLifecycle(t, a, q, executionResult(e))
	if r.Status != "completed" || len(a.diagnostic.entries) == 0 || a.diagnostic.snapshotRun != store.Run() || !a.diagnostic.snapshotComplete || len(presentationFacts(r, "log.console.opened")) != 1 || len(presentationFacts(r, "log.snapshot.loaded")) != 1 || !r.Data.(diagnosticReadResult).Complete || v.store != nil || auxiliaryOf(e).logRead != nil {
		t.Fatal("read core did not own and publish actual Store snapshot", r.Status, r.Error, r.Data)
	}
	for _, task := range r.Tasks {
		if task.Binding != nil || task.SourceID != "" {
			t.Fatal("log IO borrowed a Git binding")
		}
	}
}

func TestDiagnosticReadCoreArchiveFailurePublishesPartialMemoryAndFails(t *testing.T) {
	prior := diagnostic.Default
	store := diagnostic.New()
	diagnostic.Default = store
	t.Cleanup(func() { store.Close(context.Background()); diagnostic.Default = prior })
	dir := t.TempDir()
	store.StartDisk(dir)
	if _, err := store.Archive(context.Background()); err != nil {
		t.Fatal(err)
	}
	_, done := store.Begin(context.Background(), "", "git", "log")
	done("ok", 0)
	if err := os.Mkdir(filepath.Join(dir, "read-1.jsonl"), 0700); err != nil {
		t.Fatal(err)
	}
	a := diagnosticCommandFixture(t)
	e, _, q := startDiagnosticReadCore(t, a, "diagnostics.refresh")
	r := waitReadLifecycle(t, a, q, executionResult(e))
	data := r.Data.(diagnosticReadResult)
	if r.Status != "failed" || r.Error.Code != "log_read_failed" || !data.Refreshed || data.Complete || data.Records == 0 || len(presentationFacts(r, "log.snapshot.partial")) != 1 || len(presentationFacts(r, "log.snapshot.loaded")) != 0 || a.diagnostic.failure == "" {
		t.Fatal("partial archive read invented full success or discarded actual memory", r.Status, r.Error, data)
	}
}

func TestDiagnosticReadCoreLateResultCannotInstallNewConsoleOrStore(t *testing.T) {
	for _, change := range []string{"close", "new-console", "store", "config"} {
		t.Run(change, func(t *testing.T) {
			a := diagnosticCommandFixture(t)
			before := diagnosticSliceIdentity(a.diagnostic.entries)
			e, _, q := startDiagnosticReadCore(t, a, "diagnostics.refresh")
			late := receiveProfileCallback(t, q)
			switch change {
			case "close":
				diagnosticExecute(t, a, "close", `{}`)
			case "new-console":
				a.diagnostic.consoleEpoch++
			case "store":
				prior := diagnostic.Default
				diagnostic.Default = diagnostic.New()
				defer func() { diagnostic.Default = prior }()
			case "config":
				store := diagnostic.Default
				prior := store.Config()
				next := prior
				next.Days++
				store.Configure(next)
				defer store.Configure(prior)
			}
			late()
			r := executionResult(e)
			if r.Status == "completed" || r.Status == "accepted" || len(presentationFacts(r, "log.snapshot.loaded")) != 0 || diagnosticSliceIdentity(a.diagnostic.entries) != before {
				t.Fatal("late read installed into a replaced owner", r.Status, r.Error)
			}
		})
	}
}

func TestDiagnosticReadPreparationRejectsStoreReplacementAndInvalidRefreshContext(t *testing.T) {
	a := diagnosticCommandFixture(t)
	fileSelectionQueue(a)
	v, err := a.resolveDiagnosticRead("diagnostics.refresh", cmdexec.Args{}, logconsole.OpenContext{})
	if err != nil {
		t.Fatal(err)
	}
	prior := diagnostic.Default
	diagnostic.Default = diagnostic.New()
	defer func() { diagnostic.Default = prior }()
	if a.diagnosticReadValid(v) {
		t.Fatal("new Store inherited old read authority")
	}
	if _, err = a.resolveDiagnosticRead("diagnostics.refresh", cmdexec.Args{}, logconsole.OpenContext{FromOperations: true, Operation: "other"}); err == nil {
		t.Fatal("refresh retargeted operation scope")
	}
}
