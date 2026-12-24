package app

import (
	"bytes"
	"context"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/diagnostic"
	"xggit/internal/feature"
	"xggit/internal/feature/logs"
	"xggit/internal/feature/operations"
	"xggit/internal/operation"

	"github.com/egoist/mygo"
)

// The repository of a record is no open repository.
func TestDiagnosticFilterChoosesTheRepositoryOfRecords(t *testing.T) {
	a := diagnosticCommandFixture(t)
	records := logState(a).Records
	i := slices.IndexFunc(records, func(r logs.Record) bool { return strings.HasPrefix(r.Repository, "repo-2 ") })
	repository := records[i].Repository
	diagnosticExecute(t, a, "filter", `{"repository":"`+repository+`"}`)
	if v := logState(a); v.Visible != 1 || v.Records[0].Key != records[i].Key {
		t.Fatal("the condition was not applied", v.Visible)
	}
	a.selectPanelCommand("diagnostics.filter")
	a.commands.panel.open = true
	if got := a.commands.panel.values["repository"]; got != repository {
		t.Fatal("the form does not start with the condition", got)
	}
	if reason := a.commandFormDisabled(mustDiagnosticSpec(t, "diagnostics.filter")); reason != "" {
		t.Fatal("the form is refused:", reason)
	}
	setLogs(a, func(v *logs.Saved) { v.Diagnostics = false })
	if a.commandFormDisabled(mustDiagnosticSpec(t, "diagnostics.filter")) == "" {
		t.Fatal("the form of a closed console is offered")
	}
}

func TestLogRecordsOfAnOperationBelongToTheStoreTheyAreReadFrom(t *testing.T) {
	a, _, _ := operationFixture(t)
	q := fileSelectionQueue(a)
	id := seedOperation(a, "search", "main", "/repo")
	a.actions.Task(id, "load-history", "older-run", 7)
	store := diagnostic.Default
	policy := store.Config()
	defer store.Configure(policy)
	showActivity(a, true)
	showHistory(a, true)
	r := a.ExecuteUICommand(a.pageCommandRequest("operations.diagnostics", string(cmdexec.EncodeArgs(cmdexec.Args{Target: id, Task: operations.TaskKey(operation.Task{Run: "older-run", ID: 7}), ProjectionToken: a.operations.Token(a.operationsHost())}))))
	if r.Status != "accepted" {
		t.Fatal(r.Status, r.Error)
	}
	e := a.commands.executions[r.RequestID]
	if a.activity.State.Open() {
		t.Fatal("the activity panel stays over the console")
	}
	if !e.ApplicationControl {
		t.Fatal("the command belongs to a page")
	}
	released, release := 0, e.Kernel.OnTerminal
	e.Kernel.OnTerminal = func() { released++; release() }
	version := logState(a).Snapshot.Version
	late := awaitDiagnosticOwner(t, q)
	next := policy
	next.Days++
	store.Configure(next)
	late()
	if r := executionResult(e); r.Status == "completed" || logState(a).Snapshot.Version != version || len(presentationFacts(r, "log.snapshot.loaded")) != 0 {
		t.Fatal("installed records read under another policy", r.Status)
	}
	if e.Kernel.Running() || released != 1 {
		t.Fatal("the finished command does not release its reading", released)
	}
}

func TestLogExportFromThePaletteClosesItAndEndsWithItsContext(t *testing.T) {
	a := diagnosticCommandFixture(t)
	q := fileSelectionQueue(a)
	path := filepath.Join(t.TempDir(), "report.txt")
	a.exportSave = func(mygo.SaveDialogOptions) (string, error) { return path, nil }
	a.palette = true
	req := a.pageCommandRequest("diagnostics.export", `{"scope":"filtered"}`)
	req.Source = "palette"
	r := a.ExecuteUICommand(req)
	if r.Status != "accepted" || !a.palette {
		t.Fatal("the palette closed before the file was written", r.Status, r.Error)
	}
	if r = waitReadLifecycle(t, a, q, r); r.Status != "completed" || a.palette {
		t.Fatal("the palette stays over the finished export", r.Status, r.Error)
	}

	ctx, cancel := context.WithCancel(context.Background())
	out := &bytes.Buffer{}
	v, err := a.featureExport(feature.Export{Write: func(_ context.Context, w io.Writer) error {
		_, _ = io.WriteString(w, "before")
		cancel()
		_, err := io.WriteString(w, "after")
		return err
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := v.stream(ctx, out); err == nil || out.String() != "before" {
		t.Fatal("wrote for a canceled command", out, err)
	}
}

func TestPanelOverTheConsoleEndsOnlyRunningReads(t *testing.T) {
	a := diagnosticCommandFixture(t)
	task, follow := a.logs.Slots()
	task.Seq, follow.Seq, follow.Busy = 4, 9, true
	diagnosticExecute(t, a, "settings", `{}`)
	if a.logs.State.Open() || task.Seq != 4 || follow.Busy || follow.Seq != 10 {
		t.Fatal(task.Seq, follow.Seq, follow.Busy)
	}
}
