package app

import (
	"context"
	"reflect"
	"testing"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/diagnostic"
	"xggit/internal/feature/logs"
)

func diagnosticLifetimeFixture(t *testing.T) (*App, *diagnostic.Store, chan func()) {
	t.Helper()
	prior := diagnostic.Default
	store := diagnostic.New()
	diagnostic.Default = store
	a := diagnosticCommandFixture(t)
	q := fileSelectionQueue(a)
	t.Cleanup(func() {
		a.logs.Release()
		logTask(a).Stop()
		logFollow(a).Stop()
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
	restoreLogs(a, logs.SavedConsole{Present: true, DetailOpen: true, DetailRun: entries[0].Run, DetailID: entries[0].ID, Query: "unsubmitted read filter", Section: "stderr", Wrap: true})
	before := a.logs.Console()
	roots, records, memory := len(a.commands.executions), a.actions.Snapshot(), store.Snapshot()
	a.logs.Resume(a.logsHost())
	if !logTask(a).Busy || logTask(a).Command != nil || logTask(a).Binding != nil || !logState(a).Watching {
		t.Fatal("scene read borrowed a user execution or failed to own lifecycle")
	}
	awaitDiagnosticOwner(t, q)()
	if !a.logs.Console().Detail.Loaded || a.logs.Console().Detail.Key != before.Detail.Key || a.logs.State.Query() != before.Query || !a.logs.Console().Detail.Wrap || a.logs.State.Section() != "stderr" || !logState(a).Snapshot.Complete || len(a.commands.executions) != roots || !reflect.DeepEqual(records, a.actions.Snapshot()) || !reflect.DeepEqual(memory, store.Snapshot()) {
		t.Fatal("restoration replayed a user action or lost saved reading")
	}
	// A state query is never the trigger for IO or another user root.
	a.UIState()
	if logTask(a).Busy || logFollow(a).Busy || len(a.commands.executions) != roots {
		t.Fatal("query restarted reading")
	}
}

func TestDiagnosticDerivedPulseLateResultsCannotCrossScopeOrStore(t *testing.T) {
	for _, mode := range []string{"close", "new-console", "store", "configuration", "exit"} {
		t.Run(mode, func(t *testing.T) {
			a, store, q := diagnosticLifetimeFixture(t)
			_, finish := store.Begin(context.Background(), "", "git", "log")
			finish("ok", 0)
			watchLogs(t, a, q)
			before, roots := logState(a).Snapshot.Version, len(a.commands.executions)
			a.logs.Pulse(a.logsHost(), time.Now().Add(time.Minute))
			if logFollow(a).Command != nil || logFollow(a).Binding != nil {
				t.Fatal("derived resource created a command or borrowed Git")
			}
			late := awaitDiagnosticOwner(t, q)
			switch mode {
			case "close":
				diagnosticExecute(t, a, "close", `{}`)
			case "new-console":
				replaceLogConsole(t, a)
			case "store":
				diagnostic.Default = diagnostic.New()
			case "configuration":
				config := store.Config()
				config.Days++
				store.Configure(config)
			case "exit":
				a.cancelUICommands()
				logFollow(a).Stop()
				a.closing = true
			}
			late()
			if logState(a).Snapshot.Version != before || len(a.commands.executions) != roots+map[bool]int{true: 1}[mode == "close"] {
				t.Fatal("late pulse installed a replaced console or created another root")
			}
			// The same lifetime fence also rejects a queued old timer callback.
			a.logs.Pulse(a.logsHost(), time.Now().Add(time.Hour))
			if mode != "configuration" && logFollow(a).Busy {
				t.Fatal("obsolete lifetime started another read")
			}
			if mode == "close" || mode == "new-console" || mode == "exit" {
				if logState(a).Watching {
					t.Fatal("retired lifecycle still follows the Store")
				}
			}
		})
	}
}

func TestDiagnosticSceneReadRejectsLateRestoreResult(t *testing.T) {
	for _, mode := range []string{"close", "replacement", "configuration"} {
		t.Run(mode, func(t *testing.T) {
			a, store, q := diagnosticLifetimeFixture(t)
			a.logs.Resume(a.logsHost())
			late := awaitDiagnosticOwner(t, q)
			before := logState(a).Snapshot.Version
			if mode == "close" {
				diagnosticExecute(t, a, "close", `{}`)
			} else if mode == "replacement" {
				replaceLogConsole(t, a)
			} else {
				config := store.Config()
				config.Files++
				store.Configure(config)
			}
			late()
			if logState(a).Snapshot.Version != before {
				t.Fatal("late restore read replaced current snapshot")
			}
		})
	}
}

func TestDiagnosticPublicReadUsesFormalContractAndOptionalFence(t *testing.T) {
	a, store, q := diagnosticLifetimeFixture(t)
	_, finish := store.Begin(context.Background(), "", "git", "log")
	finish("ok", 0)
	a.logs.Close()
	definition, _ := findCommand("diagnostics.open")
	if commandNeedsForm(definition) || !definition.async || definition.page || definition.repository {
		t.Fatal("optional fence changed argument-free application launch")
	}
	a.executeNavigator(navCandidate{Kind: "command", Command: definition.ID})
	if a.commands.panel.open || !a.logs.State.Open() || !logTask(a).Busy {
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
	if result.Status != "completed" || len(presentationFacts(result, "log.snapshot.loaded")) != 1 {
		t.Fatal("public read lacked actual snapshot fact", result.Status, result.Error)
	}
	before := a.logs.Console()
	if rejected := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.refresh", `{"projectionToken":"stale"}`)); rejected.Status != "rejected" || a.logs.Console() != before || logTask(a).Busy {
		t.Fatal("stale refresh started IO")
	}

	if err := a.applyAuxiliary(&cmdexec.Execution{Result: cmdexec.Result{CommandID: "operations.diagnostics"}}); err == nil {
		t.Fatal("missing operation-linked read contract accepted")
	}
}
