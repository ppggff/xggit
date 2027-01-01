package app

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
	"xggit/internal/feature/logs"
	"xggit/internal/stdreader"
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
	watchLogs(t, a, q)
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
	setLogs(a, func(v *logs.Saved) {
		v.DiagnosticSource, v.DiagnosticKind, v.DiagnosticOperation = "全部运行", "Git 调用", "log"
		v.DiagnosticRepository, v.DiagnosticAction = "repo-old", "old-action"
		v.Logs.Query, v.Logs.TaskRun, v.Logs.TaskID = "needle", s.Run(), 1
		v.Logs.DetailOpen, v.Logs.DetailRun, v.Logs.DetailID, v.Logs.Wrap, v.Logs.Section = true, s.Run(), 2, true, "stdout"
		v.Logs.Reading = map[string]stdreader.ReadingState{"stdout": {FindOpen: true, Find: "draft"}}
	})
	watchLogs(t, a, q)
	detailEpoch := a.logs.Console().Detail.Epoch
	prefs, _ := json.Marshal(a.prefs)
	r := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.clean", `{"mode":"all"}`))
	if r.Status != "accepted" || logTask(a).Binding != nil {
		t.Fatal(r.Status, r.Error)
	}
	callback := awaitDiagnosticOwner(t, q)
	if len(s.Snapshot()) == 0 || !a.logs.State.DetailOpen() {
		t.Fatal("worker applied maintenance before owner admission")
	}
	callback()
	if len(presentationFacts(mustUICommandResult(t, a, r.RequestID), "log.memory.cleared")) != 1 || len(s.Snapshot()) != 0 {
		t.Fatal("actual commit not published before required read")
	}
	got := settleDiagnosticMaintenance(t, a, q, r.RequestID)
	result, ok := got.Data.(logs.CleanResult)
	if !ok || got.Status != "completed" || !result.MemoryCleared || !result.Complete || !result.Refreshed || !result.SnapshotComplete || result.Records != 0 || result.Files == 0 {
		t.Fatal(got.Status, got.Error, got.Data)
	}
	facts := presentationFacts(got, "log.file.removed")
	if len(facts) != result.Files || len(presentationFacts(got, "log.snapshot.loaded")) != 1 || got.Target.Owner != (cmdkernel.Owner{}) {
		t.Fatal("missing actual file/snapshot facts")
	}
	for _, fact := range facts {
		if logs.CleaningFact.In(fact.After).StoreRun != s.Run() || logs.CleaningFact.In(fact.After).BeforeBytes <= 0 || logs.CleaningFact.In(fact.After).AfterBytes != 0 {
			t.Fatal("wrong maintenance fact", fact)
		}
		if _, err := os.Stat(filepath.Join(dir, logs.CleaningFact.In(fact.After).File)); !os.IsNotExist(err) {
			t.Fatal("claimed deletion did not occur", err)
		}
	}
	if a.logs.State.Query() != "needle" || logState(a).Source != "all" || logState(a).Kind != "git" || !a.logs.Console().Detail.Wrap || a.logs.State.Section() != "stdout" || a.logs.State.DetailOpen() || a.logs.Console().Detail.Loaded || len(a.logs.Save().Logs.Reading) != 0 || a.logs.Console().Detail.Epoch != detailEpoch+1 || a.logs.Console().Action != "" || a.logs.Console().Task != "" || a.logs.Console().Repository != "" {
		t.Fatal("clear lost preferences or retained stale detail/association")
	}
	after, _ := json.Marshal(a.prefs)
	if !bytes.Equal(prefs, after) || len(a.actions.Snapshot()) == 0 {
		t.Fatal("maintenance changed settings/history")
	}
	logs.CleaningFact.In(*got.Target).StoreRun = "mutated"
	logs.CleaningFact.In(facts[0].After).File = "mutated"
	cached := mustUICommandResult(t, a, r.RequestID)
	if logs.CleaningFact.In(*cached.Target).StoreRun != s.Run() || logs.CleaningFact.In(presentationFacts(cached, "log.file.removed")[0].After).File == "mutated" {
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
	diagnosticExecute(t, a, "select", `{"target":"`+s.Run()+`/2"}`)
	detail := a.logs.Console().Detail.Key
	for attempt := 0; attempt < 2; attempt++ {
		r := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.clean", `{"mode":"expired"}`))
		got := settleDiagnosticMaintenance(t, a, q, r.RequestID)
		result := got.Data.(logs.CleanResult)
		if got.Status != "completed" || !result.Complete || !result.Refreshed || result.MemoryCleared || len(presentationFacts(got, "log.memory.cleared")) != 0 || a.logs.Console().Detail.Key != detail || !a.logs.State.DetailOpen() {
			t.Fatal(got.Status, got.Error, got.Data)
		}
		facts := presentationFacts(got, "log.file.rewritten")
		if attempt == 0 {
			if len(facts) != 1 || logs.CleaningFact.In(facts[0].After).File != "read-1.jsonl" || logs.CleaningFact.In(facts[0].After).BeforeBytes != int64(len(raw)) || logs.CleaningFact.In(facts[0].After).AfterBytes != int64(len(recentRaw)+1) {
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
	denied := withoutCommandEffect(t, a, "diagnostics.clean", `{"mode":"all"}`, "log.memory.cleared")
	if denied.Status != "failed" || len(denied.Tasks) != 0 || len(denied.Receipts) != 0 {
		t.Fatal("incomplete maintenance contract started", denied.Status, denied.Error)
	}
	for _, path := range []string{first, blocked} {
		if b, err := os.ReadFile(path); err != nil || string(b) != "owned-fixture\n" {
			t.Fatal("denied maintenance touched file", err)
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
	result := got.Data.(logs.CleanResult)
	files := presentationFacts(got, "log.file.removed")
	if got.Status != "failed" || got.Error.Code != "log_maintenance_failed" || result.Complete || !result.MemoryCleared || result.Files != 1 || len(files) != 1 || logs.CleaningFact.In(files[0].After).File != "read-2.jsonl" || len(presentationFacts(got, "log.memory.cleared")) != 1 || !result.Refreshed || result.SnapshotComplete || logState(a).Error != "clear-failed" || len(s.Snapshot()) != 0 {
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
				replaceLogConsole(t, a)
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
			if got.Status != "canceled" || len(presentationFacts(got, "log.memory.cleared")) != 0 || len(presentationFacts(got, "log.file.removed")) != 0 {
				t.Fatal("stale preparation committed", got.Status, got.Error)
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
				replaceLogConsole(t, a)
			}
			before := logState(a).Snapshot
			late()
			got := mustUICommandResult(t, a, r.RequestID)
			if got.Status != "canceled" || len(presentationFacts(got, "log.memory.cleared")) != 1 || len(presentationFacts(got, "log.file.removed")) == 0 || len(presentationFacts(got, "log.snapshot.loaded")) != 0 || before != logState(a).Snapshot {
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
	before := logState(a).Snapshot
	diagnosticExecute(t, a, "cancel", `{"target":"read"}`)
	_, finish := s.Begin(t.Context(), "", "git", "show")
	finish("ok", 0)
	late()
	got := mustUICommandResult(t, a, r.RequestID)
	if got.Status != "canceled" || len(presentationFacts(got, "log.memory.cleared")) != 1 || len(presentationFacts(got, "log.file.removed")) == 0 || len(presentationFacts(got, "log.snapshot.loaded")) != 0 || !reflect.DeepEqual(before, logState(a).Snapshot) || len(s.Snapshot()) != 1 {
		t.Fatal("cancel lost completed maintenance or applied its late snapshot", got.Status, got.Error)
	}
}

func TestDiagnosticMaintenanceStaleProjectionFails(t *testing.T) {
	a, _, _, _ := diagnosticMaintenanceFixture(t)
	if got := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.clean", `{"mode":"all","projectionToken":"old-console"}`)); got.Status != "rejected" || logTask(a).Busy {
		t.Fatal("stale console admitted IO")
	}
}
