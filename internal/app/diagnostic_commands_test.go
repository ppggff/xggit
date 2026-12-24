package app

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"xggit/internal/cmdexec"
	"xggit/internal/diagnostic"
)

func diagnosticCommandFixture(t *testing.T) *App {
	t.Helper()
	a, _, _ := operationFixture(t)
	run := diagnostic.Default.Run()
	a.diagnostic.open = true
	a.diagnostic.source = "全部运行"
	a.diagnostic.filter = "全部"
	a.diagnostic.kind = "全部类型"
	now := time.Now()
	a.diagnostic.entries = []diagnostic.Entry{
		{Run: "older", ID: 1, Repository: "repo-1", Kind: "app", Operation: "load-file", Started: now.Add(-time.Hour), Result: "interrupted"},
		{Run: run, ID: 1, Repository: "repo-1", Kind: "app", Operation: "load-history", Started: now, Result: "ok", ActionID: "action-A"},
		{Run: run, ID: 2, Parent: 1, Repository: "repo-1", Kind: "git", Operation: "log", Started: now, Result: "ok", ActionID: "action-A", Detail: &diagnostic.Detail{Executable: "git", Args: []string{"log", "sensitive-argument"}, Stdout: []byte("Alpha alpha\nAlpha other\n"), Stderr: []byte{'e', 0, 255}}},
		{Run: run, ID: 3, Repository: "repo-2", Kind: "git", Operation: "show", Started: now, Result: "timeout"},
	}
	return a
}
func diagnosticExecute(t *testing.T, a *App, id, args string) cmdexec.Result {
	t.Helper()
	r := a.ExecuteUICommand(a.pageCommandRequest("diagnostics."+id, args))
	if r.Error != nil || r.Status != "completed" {
		t.Fatalf("%s: %+v", id, r)
	}
	return r
}
func TestDiagnosticCommandsFiltersIdentityAndDetachedState(t *testing.T) {
	a := diagnosticCommandFixture(t)
	run := diagnostic.Default.Run()
	state := a.UIState()
	again := a.UIState()
	if state.Token != again.Token {
		t.Fatal("query changed token")
	}
	data, _ := json.Marshal(state.Diagnostics)
	if bytes.Contains(data, []byte("sensitive-argument")) || bytes.Contains(data, []byte("Alpha other")) {
		t.Fatal("query exposed body")
	}
	state.Diagnostics.Records[0].Operation = "mutated"
	if a.UIState().Diagnostics.Records[0].Operation == "mutated" {
		t.Fatal("aliased metadata")
	}
	diagnosticExecute(t, a, "filter", `{"source":"current","kind":"git","result":"all","level":"all","query":"log","action":"action-A"}`)
	if got := a.UIState().Diagnostics; got.Visible != 1 || got.Records[0].Key != run+"/2" {
		t.Fatal(got)
	}
	// Invalid task plus a valid query must not partially mutate the query.
	old := a.UIState().Token
	r := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.filter", `{"query":"new","task":"missing/1"}`))
	if r.Status != "rejected" || a.diagnostic.query != "log" || a.UIState().Token != old {
		t.Fatal(r)
	}
	diagnosticExecute(t, a, "filter", `{"query":"","action":"","kind":"all","task":"`+run+`/1"}`)
	if v := a.UIState().Diagnostics; v.Visible != 2 || v.Task != run+"/1" {
		t.Fatal(v)
	}
	diagnosticExecute(t, a, "filters.clear", `{}`)
	if v := a.UIState().Diagnostics; v.Visible != 3 || v.Source != "current" || v.Task != "" {
		t.Fatal(v)
	}
	diagnosticExecute(t, a, "task", `{"target":"older/1"}`)
	diagnosticExecute(t, a, "filter", `{"source":"all"}`)
	if v := a.UIState().Diagnostics; v.Visible != 1 || v.Records[0].Key != "older/1" {
		t.Fatal("cross-run task collision", v)
	}
	diagnosticExecute(t, a, "select", `{"target":"`+run+`/2"}`)
	if v := a.UIState().Diagnostics.Detail; v.Key != run+"/2" || !v.Loaded {
		t.Fatal(v)
	}
}
func TestDiagnosticCommandsFindCopyAndButtonsShareReading(t *testing.T) {
	a := diagnosticCommandFixture(t)
	run := diagnostic.Default.Run()
	diagnosticExecute(t, a, "select", `{"target":"`+run+`/2"}`)
	tt := ui.NewTester(func(c *ui.Context) { a.diagnosticDetailView(c) }, 1100, 800)
	diagnosticExecute(t, a, "section", `{"section":"stdout"}`)
	diagnosticExecute(t, a, "wrap", `{"enabled":true}`)
	diagnosticExecute(t, a, "find", `{"query":"Alpha","caseSensitive":true,"wholeWord":true}`)
	f := a.UIState().Diagnostics.Detail.Find
	if f.Matches != 2 || !f.Open || !f.CaseSensitive {
		t.Fatal(f)
	}
	before := diagnosticSelectionForTest(a)
	diagnosticExecute(t, a, "find.move", `{"direction":"next"}`)
	if diagnosticSelectionForTest(a) == before {
		t.Fatal("next did not select")
	}
	diagnosticExecute(t, a, "find.move", `{"direction":"previous"}`)
	if diagnosticSelectionForTest(a) != before {
		t.Fatal("previous mismatch")
	}
	diagnosticExecute(t, a, "find", `{"query":"[","regexp":true}`)
	if f := a.UIState().Diagnostics.Detail.Find; f.Error == "" || f.Query != "[" {
		t.Fatal(f)
	}
	// Invalid regex remains an editable/restorable draft, never an execution failure.
	saved := a.snapshotLogView()
	b := diagnosticCommandFixture(t)
	b.restoreLogView(saved)
	b.resolveDiagnosticDetail()
	b.diagnosticText()
	if v := b.UIState().Diagnostics.Detail; !v.Wrap || v.Find.Query != "[" || v.Find.Error == "" {
		t.Fatal(v)
	}
	diagnosticExecute(t, a, "find.close", `{}`)
	diagnosticExecute(t, a, "copy", `{"scope":"section"}`)
	if tt.Clipboard() != "Alpha alpha\nAlpha other\n" {
		t.Fatal(tt.Clipboard())
	}
	tt.Frame()
	if err := tt.Click("stderr"); err != nil {
		t.Fatal(err)
	}
	if a.diagnostic.detailSection != "stderr" {
		t.Fatal("section button bypassed")
	}
	if err := tt.Click("复制当前分区"); err != nil {
		t.Fatal(err)
	}
	if tt.Clipboard() != diagnosticPayload([]byte{'e', 0, 255}) {
		t.Fatal("binary display copy changed")
	}
	last := a.actions.Snapshot()
	if last[len(last)-1].Command.ID != "diagnostics.copy" {
		t.Fatal("button not recorded as command")
	}
}
func TestDiagnosticCommandsExportFrozenTargetCancelAndFailures(t *testing.T) {
	a := diagnosticCommandFixture(t)
	run := diagnostic.Default.Run()
	_, wait := gitSettingQueue(t, a)
	diagnosticExecute(t, a, "select", `{"target":"`+run+`/2"}`)
	diagnosticExecute(t, a, "section", `{"section":"stderr"}`)
	path := filepath.Join(t.TempDir(), "raw.bin")
	entered, release := make(chan struct{}), make(chan struct{})
	a.exportSave = func(mygo.SaveDialogOptions) (string, error) { close(entered); <-release; return path, nil }
	r := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.export", `{"scope":"section"}`))
	if r.Status != "accepted" {
		t.Fatal(r)
	}
	<-entered
	diagnosticExecute(t, a, "section", `{"section":"stdout"}`)
	diagnosticExecute(t, a, "select", `{"target":"`+run+`/3"}`)
	close(release)
	if got := wait(r.RequestID); got.Status != "completed" {
		t.Fatal(got)
	}
	data, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(data, []byte{'e', 0, 255}) {
		t.Fatal(data, err)
	}
	a.exportSave = func(mygo.SaveDialogOptions) (string, error) { return "", nil }
	r = a.ExecuteUICommand(a.pageCommandRequest("diagnostics.export", `{"scope":"record"}`))
	if got := wait(r.RequestID); got.Status != "canceled" {
		t.Fatal(got)
	}
	// Do not allow this console to cancel another feature's export generation.
	a.exportJob.Busy = true
	a.exportJob.Seq++
	rejected := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.cancel", `{"target":"export"}`))
	if rejected.Status != "rejected" || !a.exportJob.Busy {
		t.Fatal(rejected)
	}
	a.exportJob.Busy = false
	a.exportSave = func(mygo.SaveDialogOptions) (string, error) {
		return filepath.Join(t.TempDir(), "missing", "no.txt"), nil
	}
	r = a.ExecuteUICommand(a.pageCommandRequest("diagnostics.export", `{"scope":"record"}`))
	if got := wait(r.RequestID); got.Status != "failed" {
		t.Fatal(got)
	}
}
func TestDiagnosticCommandsRestoreFormDoesNotReplayEffects(t *testing.T) {
	for _, id := range []string{"diagnostics.clean", "diagnostics.export", "diagnostics.copy"} {
		t.Run(id, func(t *testing.T) {
			a := diagnosticCommandFixture(t)
			a.selectPanelCommand(id)
			a.commands.panel.open = true
			a.commands.panel.values["mode"] = "all"
			a.commands.panel.values["scope"] = "record"
			saved := a.snapshotCommandPanel()
			b := diagnosticCommandFixture(t)
			b.restoreCommandPanel(saved)
			if b.commands.panel.id != id || b.commands.panel.values["scope"] != saved.Values["scope"] && id != "diagnostics.clean" || b.exportJob.Busy || len(b.actions.Snapshot()) != 0 || len(b.diagnostic.entries) != 4 {
				t.Fatal("replayed saved draft")
			}
		})
	}
	a := diagnosticCommandFixture(t)
	a.selectPanelCommand("diagnostics.filter")
	a.commands.panel.values["repository"] = ""
	raw := a.panelCommandArguments(mustDiagnosticSpec(t, "diagnostics.filter"))
	if !bytes.Contains(raw, []byte(`"repository":""`)) {
		t.Fatal("cannot clear optional field", string(raw))
	}
}
func mustDiagnosticSpec(t *testing.T, id string) UICommandSpec {
	t.Helper()
	d, ok := findCommand(id)
	if !ok {
		t.Fatal(id)
	}
	return d.UICommandSpec
}
func TestDiagnosticCommandsCleanRealOwnedStoreAndMissingRestore(t *testing.T) {
	previous := diagnostic.Default
	store := diagnostic.New()
	diagnostic.Default = store
	t.Cleanup(func() { store.Close(context.Background()); diagnostic.Default = previous })
	store.StartDisk(t.TempDir())
	_, finish := store.Begin(context.Background(), "", "git", "log")
	finish("ok", 0)
	a := diagnosticCommandFixture(t)
	_, wait := gitSettingQueue(t, a)
	r := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.refresh", `{}`))
	if got := wait(r.RequestID); got.Status != "completed" || len(a.diagnostic.entries) == 0 {
		t.Fatal(got)
	}
	diagnosticExecute(t, a, "select", `{"target":"`+diagnosticKey(a.diagnostic.entries[0])+`"}`)
	r = a.ExecuteUICommand(a.pageCommandRequest("diagnostics.clean", `{"mode":"all"}`))
	if got := wait(r.RequestID); got.Status != "completed" || len(a.diagnostic.entries) != 0 || a.diagnostic.detailOpen || len(store.Snapshot()) != 0 {
		t.Fatal(got)
	}
	a.restoreLogView(savedLogView{Present: true, DetailOpen: true, DetailRun: "expired", DetailID: 1, Section: "stdout"})
	a.resolveDiagnosticDetail()
	if v := a.UIState().Diagnostics.Detail; v.Loaded || v.HasDetail || !v.Open {
		t.Fatal(v)
	}
	tt := ui.NewTester(func(c *ui.Context) { a.diagnosticDetailView(c) }, 900, 600)
	_ = tt
	if r := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.copy", `{"scope":"record"}`)); r.Status != "rejected" || !strings.Contains(r.Error.Message, "加载") {
		t.Fatal(r)
	}
}

func TestDiagnosticCommandsCleanupFailureIsNotSuccess(t *testing.T) {
	for _, mode := range []string{"expired", "all"} {
		t.Run(mode, func(t *testing.T) {
			previous := diagnostic.Default
			store := diagnostic.New()
			diagnostic.Default = store
			t.Cleanup(func() { store.Close(context.Background()); diagnostic.Default = previous })
			dir := t.TempDir()
			store.StartDisk(dir)
			if _, err := store.Archive(context.Background()); err != nil {
				t.Fatal(err)
			} // Writer acquired its own lock.
			blocked := filepath.Join(dir, "read-7.jsonl")
			if err := os.Mkdir(blocked, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(blocked, "owned-child"), []byte("keep"), 0600); err != nil {
				t.Fatal(err)
			}
			a := diagnosticCommandFixture(t)
			_, wait := gitSettingQueue(t, a)
			r := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.clean", `{"mode":"`+mode+`"}`))
			got := wait(r.RequestID)
			if got.Status != "failed" || a.diagnostic.failure == "" || store.Status().Failure == "" {
				t.Fatal(got, store.Status())
			}
			if _, err := os.Stat(filepath.Join(blocked, "owned-child")); err != nil {
				t.Fatal("cleanup removed unrelated child", err)
			}
		})
	}
}
func TestDiagnosticQueryTemporaryBindingKeepsStableFocusKey(t *testing.T) {
	a := diagnosticCommandFixture(t)
	a.diagnostic.query = "needle"
	a.resume = &workspaceRuntime{inputs: map[string]inputPosition{}, restoreInputs: map[string]inputPosition{"diagnostic/query": {Anchor: 1, Caret: 4}}, restoreFocus: "diagnostic/query"}
	tt := ui.NewTester(func(c *ui.Context) {
		a.beginKeyboardInputs()
		a.diagnosticsView(c)
		a.endWorkspaceFrame(c)
	}, 1000, 700)
	tt.Frame()

	if v := a.resume.inputs["diagnostic/query"]; v.Anchor != 1 || v.Caret != 4 || !v.Focused {
		t.Fatal("selection/focus not restored", v)
	}
}

func TestDiagnosticClearSearchButtonDispatchesAfterFrame(t *testing.T) {
	a := diagnosticCommandFixture(t)
	a.diagnostic.query = "log"
	a.diagnostic.level = "WARN"
	tt := ui.NewTester(func(c *ui.Context) { a.diagnosticsView(c) }, 1000, 700)
	if err := tt.Click("清除日志搜索"); err != nil {
		t.Fatal(err)
	}
	if a.diagnostic.query != "" || a.diagnostic.level != "WARN" {
		t.Fatal("deferred clear did not update actual filter")
	}
	if tt.HasText("清除日志搜索") {
		t.Fatal("clear button still visible")
	}
	records := a.actions.Snapshot()
	if len(records) != 1 || records[0].Command.ID != "diagnostics.filter" {
		t.Fatal("clear bypassed command")
	}
}

func TestDiagnosticPanelDestinationsCloseCommandOverlay(t *testing.T) {
	for _, id := range []string{"settings", "operations"} {
		t.Run(id, func(t *testing.T) {
			a := diagnosticCommandFixture(t)
			a.diagnostic.fromOperations = true
			a.commands.panel.open = true
			diagnosticExecute(t, a, id, `{}`)
			if a.commands.panel.open || a.diagnostic.open || a.diagnostic.detailOpen {
				t.Fatal("command overlay hid destination")
			}
			if id == "settings" && !a.settings || id == "operations" && !a.actionView.open {
				t.Fatal("destination not opened")
			}
		})
	}
}
