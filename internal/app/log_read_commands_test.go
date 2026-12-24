package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/diagnostic"
	"xggit/internal/feature/logs"
)

func startDiagnosticReadCore(t *testing.T, a *App, id string) (*cmdexec.Execution, chan func()) {
	t.Helper()
	q := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageCommandRequest(id, `{}`))
	if r.Status != "accepted" {
		t.Fatal(r.Status, r.Error)
	}
	e := a.commands.executions[r.RequestID]
	t.Cleanup(func() {
		a.logs.Stop()
		e.Kernel.Cancel("fixture_done", "done")
	})
	return e, q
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
	a.logs.Close()
	e, q := startDiagnosticReadCore(t, a, "diagnostics.open")
	r := waitReadLifecycle(t, a, q, executionResult(e))
	if r.Status != "completed" || logState(a).Retained == 0 || logState(a).Snapshot.StoreRun != store.Run() || !logState(a).Snapshot.Complete || len(presentationFacts(r, "log.console.opened")) != 1 || len(presentationFacts(r, "log.snapshot.loaded")) != 1 || !r.Data.(logs.ReadResult).Complete {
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
	e, q := startDiagnosticReadCore(t, a, "diagnostics.refresh")
	r := waitReadLifecycle(t, a, q, executionResult(e))
	data := r.Data.(logs.ReadResult)
	if r.Status != "failed" || r.Error.Code != "log_read_failed" || !data.Refreshed || data.Complete || data.Records == 0 || len(presentationFacts(r, "log.snapshot.partial")) != 1 || len(presentationFacts(r, "log.snapshot.loaded")) != 0 || logState(a).Error == "" || r.Tasks[0].Status != "content-error" {
		t.Fatal("partial archive read invented full success or discarded actual memory", r.Status, r.Error, data)
	}
}

func TestDiagnosticReadCoreLateResultCannotInstallNewConsoleOrStore(t *testing.T) {
	for _, change := range []string{"close", "new-console", "store", "config"} {
		t.Run(change, func(t *testing.T) {
			a := diagnosticCommandFixture(t)
			before := logState(a).Snapshot.Version
			e, q := startDiagnosticReadCore(t, a, "diagnostics.refresh")
			late := receiveProfileCallback(t, q)
			switch change {
			case "close":
				diagnosticExecute(t, a, "close", `{}`)
			case "new-console":
				replaceLogConsole(t, a)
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
			if r.Status == "completed" || r.Status == "accepted" || len(presentationFacts(r, "log.snapshot.loaded")) != 0 || logState(a).Snapshot.Version != before {
				t.Fatal("late read installed into a replaced owner", r.Status, r.Error)
			}
		})
	}
}
