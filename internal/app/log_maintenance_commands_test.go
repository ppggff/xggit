package app

import "xggit/internal/stdreader"

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/diagnostic"
)

// Test setup explicitly uses the domain lease, never a production clear/reset
// shortcut or a UI command root that could pollute the feature under test.
func clearDiagnosticStoreFixture(t *testing.T) {
	t.Helper()
	scope, err := diagnostic.Default.CaptureMaintenance("all")
	if err != nil {
		t.Fatal(err)
	}
	lease, err := scope.Prepare(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Discard()
	if _, err := lease.Commit(); err != nil {
		t.Fatal(err)
	}
}

func diagnosticMaintenanceFixture(t *testing.T) (*App, *diagnostic.Store, chan func(), string) {
	t.Helper()
	a, s, q := diagnosticLifetimeFixture(t)
	dir := t.TempDir()
	s.StartDisk(dir)
	_, finish := s.Begin(t.Context(), "", "git", "log")
	finish("ok", 0)
	if _, err := s.Archive(t.Context()); err != nil {
		t.Fatal(err)
	}
	a.ownDiagnosticLifetime(s, a.diagnostic.consoleEpoch)
	return a, s, q, dir
}

func settleDiagnosticMaintenance(t *testing.T, a *App, q chan func(), request string) cmdexec.Result {
	t.Helper()
	for i := 0; i < 3; i++ {
		r, found := a.UICommandResult(request)
		if !found {
			t.Fatal("missing execution")
		}
		if r.Status != "accepted" {
			return r
		}
		awaitDiagnosticOwner(t, q)()
	}
	t.Fatal("maintenance did not settle")
	return cmdexec.Result{}
}

func TestDiagnosticMaintenanceAllCommitsRealEffectsAndKeepsOtherState(t *testing.T) {
	a, s, q, dir := diagnosticMaintenanceFixture(t)
	a.diagnostic.query, a.diagnostic.source, a.diagnostic.kind = "needle", "全部运行", "Git 调用"
	a.diagnostic.detailOpen, a.diagnostic.detailLoaded, a.diagnostic.detailWrap = true, true, true
	a.diagnostic.detailSection, a.diagnostic.repository, a.diagnostic.actionID = "stdout", "repo-old", "old-action"
	a.diagnostic.operation, a.diagnostic.taskRun, a.diagnostic.taskID = "log", s.Run(), 1
	a.diagnostic.detailReading = map[string]stdreader.ReadingState{"stdout": {FindOpen: true, Find: "draft"}}
	detailEpoch := a.diagnostic.detailEpoch
	prefs, _ := json.Marshal(a.prefs)
	r := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.clean", `{"mode":"all"}`))
	if r.Status != "accepted" || a.diagnostic.job.Binding != nil {
		t.Fatal(r.Status, r.Error)
	}
	callback := awaitDiagnosticOwner(t, q)
	if len(s.Snapshot()) == 0 || !a.diagnostic.detailOpen {
		t.Fatal("worker applied maintenance before owner admission")
	}
	callback()
	if len(presentationFacts(mustUICommandResult(t, a, r.RequestID), "log.memory.cleared")) != 1 || len(s.Snapshot()) != 0 {
		t.Fatal("actual commit not published before required read")
	}
	got := settleDiagnosticMaintenance(t, a, q, r.RequestID)
	result, ok := got.Data.(diagnosticMaintenanceResult)
	if !ok || got.Status != "completed" || !result.MemoryCleared || !result.Complete || !result.Refreshed || !result.SnapshotComplete || result.Records != 0 || result.Files == 0 {
		t.Fatal(got.Status, got.Error, got.Data)
	}
	facts := presentationFacts(got, "log.file.removed")
	if len(facts) != result.Files || len(presentationFacts(got, "log.snapshot.loaded")) != 1 || got.Target.Owner != (cmdkernel.Owner{}) {
		t.Fatal("missing actual file/snapshot facts")
	}
	for _, fact := range facts {
		if logMaintenanceFact.In(fact.After).StoreRun != s.Run() || logMaintenanceFact.In(fact.After).BeforeBytes <= 0 || logMaintenanceFact.In(fact.After).AfterBytes != 0 {
			t.Fatal("wrong maintenance fact", fact)
		}
		if _, err := os.Stat(filepath.Join(dir, logMaintenanceFact.In(fact.After).File)); !os.IsNotExist(err) {
			t.Fatal("claimed deletion did not occur", err)
		}
	}
	if a.diagnostic.query != "needle" || a.diagnostic.source != "全部运行" || a.diagnostic.kind != "Git 调用" || !a.diagnostic.detailWrap || a.diagnostic.detailSection != "stdout" || a.diagnostic.detailOpen || a.diagnostic.detailLoaded || a.diagnostic.detailReading != nil || a.diagnostic.detailEpoch != detailEpoch+1 || a.diagnostic.actionID != "" || a.diagnostic.taskID != 0 || a.diagnostic.repository != "" {
		t.Fatal("clear lost preferences or retained stale detail/association")
	}
	after, _ := json.Marshal(a.prefs)
	if !bytes.Equal(prefs, after) || len(a.actions.Snapshot()) == 0 || auxiliaryOf(a.commands.executions[r.RequestID]).logMaintenance != nil {
		t.Fatal("maintenance changed settings/history or retained authority")
	}
	logMaintenanceFact.In(*got.Target).StoreRun = "mutated"
	logMaintenanceFact.In(facts[0].After).File = "mutated"
	cached := mustUICommandResult(t, a, r.RequestID)
	if logMaintenanceFact.In(*cached.Target).StoreRun != s.Run() || logMaintenanceFact.In(presentationFacts(cached, "log.file.removed")[0].After).File == "mutated" {
		t.Fatal("maintenance result aliases writable facts")
	}
	_, finish := s.Begin(t.Context(), "", "git", "show")
	finish("ok", 0)
	entries, err := s.Archive(t.Context())
	if err != nil || len(entries) != 1 || entries[0].Operation != "show" {
		t.Fatal("writer replayed deletion or stale records", entries, err)
	}
}

func mustUICommandResult(t *testing.T, a *App, id string) cmdexec.Result {
	t.Helper()
	r, ok := a.UICommandResult(id)
	if !ok {
		t.Fatal("missing command result", id)
	}
	return r
}

func TestDiagnosticMaintenanceExpiredUsesActualRewriteAndNoopHasNoFakeFileFact(t *testing.T) {
	a, s, q, dir := diagnosticMaintenanceFixture(t)
	old := diagnostic.Entry{Run: s.Run(), ID: 100, Repository: "app", Kind: "git", Operation: "show", Started: time.Now().AddDate(0, 0, -30), Result: "ok"}
	recent := old
	recent.ID, recent.Started = 101, time.Now()
	oldRaw, _ := json.Marshal(old)
	recentRaw, _ := json.Marshal(recent)
	raw := append(append(append(oldRaw, '\n'), recentRaw...), '\n')
	path := filepath.Join(dir, "read-1.jsonl")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	a.diagnostic.detailOpen, a.diagnostic.detailLoaded = true, true
	detail := a.diagnostic.detail
	for attempt := 0; attempt < 2; attempt++ {
		r := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.clean", `{"mode":"expired"}`))
		got := settleDiagnosticMaintenance(t, a, q, r.RequestID)
		result := got.Data.(diagnosticMaintenanceResult)
		if got.Status != "completed" || !result.Complete || !result.Refreshed || result.MemoryCleared || len(presentationFacts(got, "log.memory.cleared")) != 0 || a.diagnostic.detail.ID != detail.ID || !a.diagnostic.detailOpen {
			t.Fatal(got.Status, got.Error, got.Data)
		}
		facts := presentationFacts(got, "log.file.rewritten")
		if attempt == 0 {
			if len(facts) != 1 || logMaintenanceFact.In(facts[0].After).File != "read-1.jsonl" || logMaintenanceFact.In(facts[0].After).BeforeBytes != int64(len(raw)) || logMaintenanceFact.In(facts[0].After).AfterBytes != int64(len(recentRaw)+1) {
				t.Fatal("rewrite did not describe actual bytes", facts)
			}
		} else if result.Files != 0 || len(facts) != 0 || len(presentationFacts(got, "log.file.removed")) != 0 {
			t.Fatal("no-op fabricated IO")
		}
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(after, append(recentRaw, '\n')) {
		t.Fatal("retention did not install actual candidate", err)
	}
}

func TestDiagnosticMaintenancePartialCommitKeepsActualPrefix(t *testing.T) {
	a, s, q, dir := diagnosticMaintenanceFixture(t)
	first, blocked := filepath.Join(dir, "read-2.jsonl"), filepath.Join(dir, "read-1.jsonl")
	for _, path := range []string{first, blocked} {
		if err := os.WriteFile(path, []byte("owned-fixture\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	r := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.clean", `{"mode":"all"}`))
	commit := awaitDiagnosticOwner(t, q)
	if err := os.Remove(blocked); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(blocked, 0700); err != nil {
		t.Fatal(err)
	}
	child := filepath.Join(blocked, "keep")
	if err := os.WriteFile(child, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	commit()
	got := settleDiagnosticMaintenance(t, a, q, r.RequestID)
	result := got.Data.(diagnosticMaintenanceResult)
	files := presentationFacts(got, "log.file.removed")
	if got.Status != "failed" || got.Error.Code != "log_maintenance_failed" || result.Complete || !result.MemoryCleared || result.Files != 1 || len(files) != 1 || logMaintenanceFact.In(files[0].After).File != "read-2.jsonl" || len(presentationFacts(got, "log.memory.cleared")) != 1 || !result.Refreshed || result.SnapshotComplete || a.diagnostic.failure != "clear-failed" || len(s.Snapshot()) != 0 {
		t.Fatal("partial maintenance reported false success or lost prefix", got.Status, got.Error, result)
	}
	if _, err := os.Stat(first); !os.IsNotExist(err) {
		t.Fatal("first deletion did not occur", err)
	}
	if body, err := os.ReadFile(child); err != nil || string(body) != "keep" {
		t.Fatal("later failure deleted unrelated child", err)
	}
	// A following archive must not resume the failed deletion chain.
	if _, err := s.Archive(t.Context()); err == nil {
		t.Fatal("read hid maintenance failure")
	}
	if _, err := os.Stat(filepath.Join(dir, "read-current.jsonl")); err != nil {
		t.Fatal("writer replayed all-clear after partial failure", err)
	}
}

func TestDiagnosticMaintenancePreparedCancellationAndChangedTargetsNeverCommit(t *testing.T) {
	for _, mode := range []string{"early", "cancel", "close", "console", "policy", "store", "same-store-sink", "exit"} {
		t.Run(mode, func(t *testing.T) {
			a, s, q, dir := diagnosticMaintenanceFixture(t)
			retained := filepath.Join(dir, "read-2.jsonl")
			canary, err := json.Marshal(diagnostic.Entry{Run: s.Run(), ID: 999, Repository: "app", Kind: "app", Operation: "load-file", Started: time.Now(), Result: "ok"})
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(retained, append(canary, '\n'), 0600); err != nil {
				t.Fatal(err)
			}
			r := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.clean", `{"mode":"all"}`))
			if mode == "early" {
				diagnosticExecute(t, a, "cancel", `{"target":"read"}`)
			}
			late := awaitDiagnosticOwner(t, q)
			before, err := os.ReadFile(retained)
			if err != nil {
				t.Fatal(err)
			}
			switch mode {
			case "cancel":
				diagnosticExecute(t, a, "cancel", `{"target":"read"}`)
			case "close":
				diagnosticExecute(t, a, "close", `{}`)
			case "console":
				a.diagnostic.consoleEpoch++
			case "policy":
				cfg := s.Config()
				cfg.Level = "warn"
				s.Configure(cfg)
			case "store":
				diagnostic.Default = diagnostic.New()
			case "same-store-sink":
				if !s.Close(t.Context()) {
					t.Fatal("claimed writer did not release on close")
				}
				s.StartDisk(t.TempDir())
			case "exit":
				a.cancelUICommands()
			}
			late()
			got := mustUICommandResult(t, a, r.RequestID)
			if got.Status != "canceled" || len(presentationFacts(got, "log.memory.cleared")) != 0 || len(presentationFacts(got, "log.file.removed")) != 0 || auxiliaryOf(a.commands.executions[r.RequestID]).logMaintenance != nil {
				t.Fatal("stale preparation committed or retained lease", got.Status, got.Error)
			}
			after, err := os.ReadFile(retained)
			if err != nil || !bytes.Equal(before, after) {
				t.Fatal("unadmitted preparation altered retained records", err)
			}
			found := false
			for _, entry := range s.Snapshot() {
				if entry.ID == 1 && entry.Operation == "log" {
					found = true
				}
			}
			if !found {
				t.Fatal("unadmitted preparation removed original memory record")
			}
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			if _, err := s.Archive(ctx); err != nil {
				t.Fatal("discarded lease left writer paused", err)
			}
		})
	}
}

func TestDiagnosticMaintenanceReadReplacementKeepsCommittedPrefix(t *testing.T) {
	for _, mode := range []string{"policy", "store", "sink", "console"} {
		t.Run(mode, func(t *testing.T) {
			a, s, q, _ := diagnosticMaintenanceFixture(t)
			r := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.clean", `{"mode":"all"}`))
			awaitDiagnosticOwner(t, q)()
			late := awaitDiagnosticOwner(t, q)
			if len(presentationFacts(mustUICommandResult(t, a, r.RequestID), "log.memory.cleared")) != 1 {
				t.Fatal("fixture never committed")
			}
			switch mode {
			case "policy":
				cfg := s.Config()
				cfg.Days++
				s.Configure(cfg)
			case "store":
				diagnostic.Default = diagnostic.New()
			case "sink":
				if !s.Close(t.Context()) {
					t.Fatal("close")
				}
				s.StartDisk(t.TempDir())
			case "console":
				a.diagnostic.consoleEpoch++
			}
			before := a.diagnosticSnapshotFact("replacement")
			late()
			got := mustUICommandResult(t, a, r.RequestID)
			if got.Status != "canceled" || len(presentationFacts(got, "log.memory.cleared")) != 1 || len(presentationFacts(got, "log.file.removed")) == 0 || len(presentationFacts(got, "log.snapshot.loaded")) != 0 || before != a.diagnosticSnapshotFact("replacement") {
				t.Fatal("late read lost original effects or installed replacement", got.Status, got.Error)
			}
		})
	}
}

func TestDiagnosticMaintenanceCancellationAfterCommitKeepsFactsAndRejectsLateRead(t *testing.T) {
	a, s, q, _ := diagnosticMaintenanceFixture(t)
	r := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.clean", `{"mode":"all"}`))
	awaitDiagnosticOwner(t, q)()
	late := awaitDiagnosticOwner(t, q)
	before := a.diagnosticSnapshotFact("before-cancel")
	diagnosticExecute(t, a, "cancel", `{"target":"read"}`)
	_, finish := s.Begin(t.Context(), "", "git", "show")
	finish("ok", 0)
	late()
	got := mustUICommandResult(t, a, r.RequestID)
	if got.Status != "canceled" || len(presentationFacts(got, "log.memory.cleared")) != 1 || len(presentationFacts(got, "log.file.removed")) == 0 || len(presentationFacts(got, "log.snapshot.loaded")) != 0 || !reflect.DeepEqual(before, a.diagnosticSnapshotFact("before-cancel")) || len(s.Snapshot()) != 1 {
		t.Fatal("cancel lost completed maintenance or applied its late snapshot", got.Status, got.Error)
	}
}

func TestDiagnosticMaintenanceMissingContractAndStaleProjectionFail(t *testing.T) {
	a, _, _, _ := diagnosticMaintenanceFixture(t)
	if err := a.applyAuxiliary(&cmdexec.Execution{Result: cmdexec.Result{CommandID: "diagnostics.clean"}}); err == nil {
		t.Fatal("missing formal maintenance accepted")
	}

	if got := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.clean", `{"mode":"all","projectionToken":"old-console"}`)); got.Status != "rejected" || a.diagnostic.job.Busy {
		t.Fatal("stale console admitted IO")
	}
}
