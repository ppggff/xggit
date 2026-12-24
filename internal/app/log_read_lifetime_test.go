package app

import (
	"context"
	"reflect"
	"testing"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/diagnostic"
)

func diagnosticLifetimeFixture(t *testing.T) (*App, *diagnostic.Store, chan func()) {
	t.Helper()
	prior := diagnostic.Default
	store := diagnostic.New()
	diagnostic.Default = store
	a := diagnosticCommandFixture(t)
	q := fileSelectionQueue(a)
	t.Cleanup(func() {
		a.releaseDiagnosticLifetime()
		a.diagnostic.job.Stop()
		a.diagnostic.liveJob.Stop()
		store.Close(context.Background())
		diagnostic.Default = prior
	})
	return a, store, q
}

func awaitDiagnosticOwner(t *testing.T, q chan func()) func() {
	t.Helper()
	select {
	case fn := <-q:
		return fn
	case <-time.After(5 * time.Second):
		t.Fatal("diagnostic owner callback did not arrive")
		return nil
	}
}

func TestDiagnosticSceneReadInstallsSavedIdentityWithoutUserExecution(t *testing.T) {
	a, store, q := diagnosticLifetimeFixture(t)
	store.StartDisk(t.TempDir())
	_, finish := store.Begin(context.Background(), "", "git", "log")
	finish("ok", 0)
	entries, err := store.Archive(context.Background())
	if err != nil || len(entries) != 1 {
		t.Fatal("fixture", err, len(entries))
	}
	a.restoreLogView(savedLogView{Present: true, DetailOpen: true, DetailRun: entries[0].Run, DetailID: entries[0].ID, Query: "unsubmitted read filter", Section: "stderr", Wrap: true})
	before := a.diagnosticConsoleState()
	roots, records, memory := len(a.commands.executions), a.actions.Snapshot(), store.Snapshot()
	a.startDiagnosticSceneRead()
	if !a.diagnostic.job.Busy || a.diagnostic.job.Command != nil || a.diagnostic.job.Binding != nil || a.diagnostic.lifetime == nil {
		t.Fatal("scene read borrowed a user execution or failed to own lifecycle")
	}
	awaitDiagnosticOwner(t, q)()
	if !a.diagnostic.detailLoaded || a.diagnosticConsoleState().Detail.Key != before.Detail.Key || a.diagnostic.query != before.Query || !a.diagnostic.detailWrap || a.diagnostic.detailSection != "stderr" || !a.diagnostic.snapshotComplete || len(a.commands.executions) != roots || !reflect.DeepEqual(records, a.actions.Snapshot()) || !reflect.DeepEqual(memory, store.Snapshot()) {
		t.Fatal("restoration replayed a user action or lost saved reading")
	}
	// A state query is never the trigger for IO or another user root.
	a.UIState()
	if a.diagnostic.job.Busy || a.diagnostic.liveJob.Busy || len(a.commands.executions) != roots {
		t.Fatal("query restarted reading")
	}
}

func TestDiagnosticDerivedPulseLateResultsCannotCrossScopeOrStore(t *testing.T) {
	for _, mode := range []string{"close", "new-console", "store", "configuration", "exit"} {
		t.Run(mode, func(t *testing.T) {
			a, store, q := diagnosticLifetimeFixture(t)
			_, finish := store.Begin(context.Background(), "", "git", "log")
			finish("ok", 0)
			life := a.ownDiagnosticLifetime(store, a.diagnostic.consoleEpoch)
			before, roots := diagnosticSliceIdentity(a.diagnostic.entries), len(a.commands.executions)
			a.pulseDiagnosticLifetime(life, time.Now())
			if a.diagnostic.liveJob.Command != nil || a.diagnostic.liveJob.Binding != nil {
				t.Fatal("derived resource created a command or borrowed Git")
			}
			late := awaitDiagnosticOwner(t, q)
			switch mode {
			case "close":
				diagnosticExecute(t, a, "close", `{}`)
			case "new-console":
				a.diagnostic.consoleEpoch++
				a.ownDiagnosticLifetime(store, a.diagnostic.consoleEpoch)
			case "store":
				diagnostic.Default = diagnostic.New()
			case "configuration":
				config := store.Config()
				config.Days++
				store.Configure(config)
			case "exit":
				a.cancelUICommands()
				a.diagnostic.liveJob.Stop()
				a.closing = true
			}
			late()
			if diagnosticSliceIdentity(a.diagnostic.entries) != before || a.diagnostic.snapshotEpoch != 0 || len(a.commands.executions) != roots+map[bool]int{true: 1}[mode == "close"] {
				t.Fatal("late pulse installed a replaced console or created another root")
			}
			// The same lifetime fence also rejects a queued old timer callback.
			a.pulseDiagnosticLifetime(life, time.Now().Add(time.Minute))
			if mode != "configuration" && a.diagnostic.liveJob.Busy {
				t.Fatal("obsolete lifetime started another read")
			}
			if mode == "close" || mode == "new-console" || mode == "exit" {
				if life.ctx.Err() == nil || life.store != nil || life.timer != nil {
					t.Fatal("retired lifecycle retained timer, context or Store")
				}
			}
		})
	}
}

func TestDiagnosticSceneReadRejectsLateRestoreResultAndPreservesPartialTruth(t *testing.T) {
	for _, mode := range []string{"close", "replacement", "configuration"} {
		t.Run(mode, func(t *testing.T) {
			a, store, q := diagnosticLifetimeFixture(t)
			a.startDiagnosticSceneRead()
			late := awaitDiagnosticOwner(t, q)
			before := diagnosticSliceIdentity(a.diagnostic.entries)
			if mode == "close" {
				diagnosticExecute(t, a, "close", `{}`)
			} else if mode == "replacement" {
				a.diagnostic.consoleEpoch++
				a.ownDiagnosticLifetime(store, a.diagnostic.consoleEpoch)
			} else {
				config := store.Config()
				config.Files++
				store.Configure(config)
			}
			late()
			if diagnosticSliceIdentity(a.diagnostic.entries) != before || a.diagnostic.snapshotEpoch != 0 {
				t.Fatal("late restore read replaced current snapshot")
			}
		})
	}
	a, store, q := diagnosticLifetimeFixture(t)
	life := a.ownDiagnosticLifetime(store, a.diagnostic.consoleEpoch)
	a.diagnostic.failure = "archive-read-failed"
	a.diagnostic.snapshotRun = store.Run()
	a.diagnostic.snapshotComplete = false
	a.pulseDiagnosticLifetime(life, time.Now())
	awaitDiagnosticOwner(t, q)()
	if a.diagnostic.snapshotComplete || a.diagnostic.failure != "archive-read-failed" {
		t.Fatal("idle memory poll fabricated complete archive recovery")
	}
}

func TestDiagnosticPublicReadUsesFormalContractAndOptionalFence(t *testing.T) {
	a, store, q := diagnosticLifetimeFixture(t)
	_, finish := store.Begin(context.Background(), "", "git", "log")
	finish("ok", 0)
	a.diagnostic.open = false
	definition, _ := findCommand("diagnostics.open")
	if commandNeedsForm(definition) || !definition.async || definition.page || definition.repository {
		t.Fatal("optional fence changed argument-free application launch")
	}
	a.executeNavigator(navCandidate{Kind: "command", Command: definition.ID})
	if a.commands.panel.open || !a.diagnostic.open || !a.diagnostic.job.Busy {
		t.Fatal("navigator did not share formal application command")
	}
	awaitDiagnosticOwner(t, q)()
	var request string
	for id, execution := range a.commands.executions {
		if execution.Result.CommandID == "diagnostics.open" {
			request = id
		}
	}
	result, _ := a.UICommandResult(request)
	if result.Status != "completed" || len(presentationFacts(result, "log.snapshot.loaded")) != 1 || auxiliaryOf(a.commands.executions[request]).logRead != nil {
		t.Fatal("public read lacked actual snapshot fact or retained authority", result.Status, result.Error)
	}
	before := a.diagnosticConsoleState()
	if rejected := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.refresh", `{"projectionToken":"stale"}`)); rejected.Status != "rejected" || a.diagnosticConsoleState() != before || a.diagnostic.job.Busy {
		t.Fatal("stale refresh started IO")
	}

	if err := a.applyAuxiliary(&cmdexec.Execution{Result: cmdexec.Result{CommandID: "operations.diagnostics"}}); err == nil {
		t.Fatal("missing operation-linked read contract accepted")
	}
}
