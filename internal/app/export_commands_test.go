package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"
)

func exportRequest(id string, args cmdexec.Args) UICommandRequest {
	return commandRequest(id, string(cmdexec.EncodeArgs(args)))
}
func waitExport(t *testing.T, a *App, q chan func(), r cmdexec.Result) cmdexec.Result {
	t.Helper()
	for r.Status == "accepted" {
		fileSelectionApply(t, q)
		r, _ = a.UICommandResult(r.RequestID)
	}
	return r
}
func artifactExportFixture(t *testing.T) (*App, *page, chan func(), string) {
	t.Helper()
	a, p, _ := readingFixture(t)
	q := fileSelectionQueue(a)
	p.kind = "artifact"
	p.raw = []byte("diff --git a/你好 b/你好\n-full\n+body\n")
	setBodySourceFixture(p, textCode("change.diff", p.raw))
	p.artifactKind = "diff"
	p.artifactName = "change.diff"
	path := filepath.Join(t.TempDir(), "change.diff")
	a.exportSave = func(mygo.SaveDialogOptions) (string, error) { return path, nil }
	return a, p, q, path
}
func assertNoExportTemps(t *testing.T, path string) {
	t.Helper()
	xs, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".xggit-export-*"))
	if len(xs) != 0 {
		t.Fatal("temporary export leaked", xs)
	}
}
func TestFileExportArtifactFrozenBytesFactAndPostCommitCancel(t *testing.T) {
	a, p, q, path := artifactExportFixture(t)
	before := viewerFingerprint(t, p.repo.Path)
	data := bytes.Clone(p.raw)
	entered, release := make(chan struct{}), make(chan struct{})
	a.exportSave = func(opts mygo.SaveDialogOptions) (string, error) {
		if filepath.Base(opts.DefaultPath) != "change.diff" {
			return "", errors.New("wrong suggested filename")
		}
		close(entered)
		<-release
		return path, nil
	}
	cancelCalls := 0
	a.current().undo.cancel = func() { cancelCalls++ }
	r := a.ExecuteUICommand(a.pageExportRequest("artifact.export", cmdexec.Args{Revision: clipboardKey(string(data))}))
	if r.Status != "accepted" || len(r.Receipts) != 0 {
		t.Fatal(r)
	}
	<-entered
	// Retarget/close the browsing source while the save is pending.
	p.raw = []byte("newer artifact")
	a.sessions = workspacenav.Tabs[*session]{}
	close(release)
	r = waitExport(t, a, q, r)
	got, err := os.ReadFile(path)
	facts := presentationFacts(r, "file.exported")
	if err != nil || r.Status != "completed" || !bytes.Equal(got, data) || len(facts) != 1 || a.exportNotice != path || cancelCalls != 0 {
		t.Fatal("export failed or retargeted", r, err)
	}
	f := feature.ExportFact.In(facts[0].After)
	if f.Destination != path || f.Bytes != int64(len(data)) || f.Key != fmt.Sprintf("%x", sha256.Sum256(data)) || f.Source.PageID != p.id || facts[0].After.Owner.PageID != "" {
		t.Fatal("wrong effect", f)
	}
	e := a.commands.executions[r.RequestID]
	if exportOf(e).produce != nil || exportOf(e).owner != nil || !exportOf(e).handoff.closed {
		t.Fatal("terminal retained producer/owner")
	}
	feature.ExportFact.In(facts[0].After).Destination = "changed"
	again, _ := a.UICommandResult(r.RequestID)
	if feature.ExportFact.In(presentationFacts(again, "file.exported")[0].After).Destination != path {
		t.Fatal("fact aliases")
	}
	rejected := a.ExecuteUICommand(a.pageCommandRequest("task.cancel", `{"job":"export"}`))
	if rejected.Status != "rejected" {
		t.Fatal("cancel after commit rewrote outcome", rejected)
	}
	assertNoExportTemps(t, path)
	if !reflect.DeepEqual(before, viewerFingerprint(t, p.repo.Path)) {
		t.Fatal("export wrote viewed Git repo")
	}
}
func TestFileExportCancellationBeforeWorkerAndBeforeInstall(t *testing.T) {
	for _, mode := range []string{"save-panel", "staged", "app-close"} {
		t.Run(mode, func(t *testing.T) {
			a, _, q, path := artifactExportFixture(t)
			old := []byte("keep original")
			os.WriteFile(path, old, 0600)
			entered, release := make(chan struct{}), make(chan struct{})
			a.exportSave = func(mygo.SaveDialogOptions) (string, error) { close(entered); <-release; return path, nil }
			r := a.ExecuteUICommand(a.pageExportRequest("artifact.export", cmdexec.Args{}))
			<-entered
			var callback func()
			if mode != "save-panel" {
				close(release)
				select {
				case callback = <-q:
				case <-time.After(10 * time.Second):
					t.Fatal("worker timeout")
				}
				if xs, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".xggit-export-*")); len(xs) != 1 {
					t.Fatal("no staged temp", xs)
				}
			}
			if mode == "app-close" {
				a.closing = true
				a.cancelUICommands()
				a.exportJob.Stop()
			} else {
				c := a.ExecuteUICommand(a.pageCommandRequest("task.cancel", `{"job":"export"}`))
				if c.Status != "completed" {
					t.Fatal(c)
				}
			}
			if mode == "save-panel" {
				close(release)
				fileSelectionApply(t, q)
			} else {
				callback()
			}
			done, _ := a.UICommandResult(r.RequestID)
			got, _ := os.ReadFile(path)
			if done.Status != "canceled" || len(done.Receipts) != 0 || !bytes.Equal(got, old) {
				t.Fatal("canceled export installed", done, string(got))
			}
			assertNoExportTemps(t, path)
		})
	}
}
func TestFileExportDialogCancelProducerFailureAndRenameFailure(t *testing.T) {
	for _, mode := range []string{"dialog-cancel", "producer", "directory"} {
		t.Run(mode, func(t *testing.T) {
			a, _, q, path := artifactExportFixture(t)
			if mode == "dialog-cancel" {
				a.exportSave = func(mygo.SaveDialogOptions) (string, error) { return "", nil }
			}
			if mode == "directory" {
				path = filepath.Dir(path)
				a.exportSave = func(mygo.SaveDialogOptions) (string, error) { return path, nil }
			}
			if mode == "producer" {
				v, err := a.resolveFileExport("artifact.export", cmdexec.Args{})
				if err != nil {
					t.Fatal(err)
				}
				v.produce = func(context.Context) ([]byte, error) { return nil, errors.New("producer failed") }
				r := cmdexec.Result{RequestID: "fixture", CommandID: "artifact.export"}
				e, err := a.newFileExportExecution(r, v)
				if err != nil {
					t.Fatal(err)
				}
				a.commands.active = e
				a.applyFileExport(e)
				a.commands.active = nil
				e.Kernel.FinishBody(nil)
				fileSelectionApply(t, q)
				if e.Kernel.Result.Status != "failed" || len(e.Kernel.Result.Receipts) != 0 {
					t.Fatal(e.Kernel.Result)
				}
				assertNoExportTemps(t, path)
				return
			}
			r := a.ExecuteUICommand(a.pageExportRequest("artifact.export", cmdexec.Args{}))
			r = waitExport(t, a, q, r)
			status := "failed"
			if mode == "dialog-cancel" {
				status = "canceled"
			}
			if r.Status != status || len(r.Receipts) != 0 {
				t.Fatal(mode, r)
			}
			if mode == "directory" {
				path = filepath.Join(path, "unused")
			}
			assertNoExportTemps(t, path)
		})
	}
}
func TestResultsExportAllUsesImmutableIndexAndAppliedQuery(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "history.search", cmdexec.Args{Query: cmdexec.Text(""), Kind: "message"})
	if p.historyIndex.Len() != 2 {
		t.Fatal("fixture history", p.historyIndex.Len())
	}
	original := cloneUIQuery(p.query)
	p.commits = p.commits[:1]
	p.draft = p.draft.WithText("unsubmitted draft")
	q := fileSelectionQueue(a)
	path := filepath.Join(t.TempDir(), "history.json")
	entered, release := make(chan struct{}), make(chan struct{})
	a.exportSave = func(mygo.SaveDialogOptions) (string, error) { close(entered); <-release; return path, nil }
	r := a.ExecuteUICommand(a.pageExportRequest("results.export", cmdexec.Args{Mode: "all", Format: "json"}))
	if r.Status != "accepted" {
		t.Fatal(r)
	}
	<-entered
	e := a.commands.executions[r.RequestID]
	if exportOf(e).binding != p.historyIndex.Binding() {
		t.Fatal("index binding lost")
	}
	p.query.Text = "later query"
	p.query.Tips = nil
	a.prefs.GitExecutable = "/missing/changed-after-admission"
	close(release)
	r = waitExport(t, a, q, r)
	var out struct {
		Query   gitread.Query
		Commits []gitread.Commit
	}
	data, err := os.ReadFile(path)
	json.Unmarshal(data, &out)
	if err != nil || r.Status != "completed" || len(out.Commits) != 2 || !reflect.DeepEqual(out.Query, original) || p.draft.Text() != "unsubmitted draft" {
		t.Fatal("all export used loaded window/draft/new backend", r, out, err)
	}
	if feature.ExportFact.In(*r.Target).Count != 2 || feature.ExportFact.In(*r.Target).SelectionKey != "" {
		t.Fatal("wrong all traversal summary", r.Target)
	}
}
func TestResultsExportSelectedFrozenSearchAndRestoreDraft(t *testing.T) {
	a, p, _ := readingFixture(t)
	p.kind = "search"
	p.sourceRev = p.commit.OID
	p.searchReading.text = "applied"
	p.draft = p.draft.WithText("unsubmitted")
	p.searchReading.regexp = true
	p.matches = []gitread.Match{{Path: "a.go", Line: 1, Text: "first"}, {Path: "b.go", Line: 2, Text: "selected\t你好"}}
	p.matchSelected.Add(1)
	q := fileSelectionQueue(a)
	path := filepath.Join(t.TempDir(), "results.json")
	a.exportSave = func(mygo.SaveDialogOptions) (string, error) { return path, nil }
	projection, selection := resultProjectionToken(p), resultSelectionToken(p)
	r := a.ExecuteUICommand(a.pageExportRequest("results.export", cmdexec.Args{Mode: "selected", Format: "json", ProjectionToken: projection, SelectionToken: selection}))
	if r.Status != "accepted" {
		t.Fatal(r)
	}
	p.matchSelected.Clear()
	p.matches = nil
	p.draft = p.draft.WithText("later draft")
	r = waitExport(t, a, q, r)
	data, err := os.ReadFile(path)
	var out struct {
		Text    string
		Regexp  bool
		Matches []gitread.Match
	}
	json.Unmarshal(data, &out)
	if err != nil || r.Status != "completed" || out.Text != "applied" || !out.Regexp || len(out.Matches) != 1 || out.Matches[0].Path != "b.go" {
		t.Fatal("search snapshot", r, out, err)
	}
	a.selectPanelCommand("results.export")
	a.commands.panel.values["mode"] = "selected"
	a.commands.panel.values["format"] = "json"
	a.commands.panel.values["selectionToken"] = "old unsubmitted token"
	saved := a.snapshotCommandPanel()
	b := &App{}
	b.restoreCommandPanel(saved)
	if !reflect.DeepEqual(saved.Values, b.snapshotCommandPanel().Values) || len(b.commands.executions) != 0 {
		t.Fatal("export draft replayed")
	}
	for _, args := range []cmdexec.Args{{Mode: "selected", Format: "csv", ProjectionToken: "old"}, {Mode: "all", Format: "bad"}} {
		if v, err := a.resolveFileExport("results.export", args); err == nil || v != nil {
			t.Fatal("invalid export accepted")
		}
	}
}
func TestExportHandoffCancellationRaceAndPreparedBytes(t *testing.T) {
	for i := 0; i < 30; i++ {
		dir := t.TempDir()
		p, err := prepareExport(context.Background(), filepath.Join(dir, "out"), func(_ context.Context, w io.Writer) error {
			_, err := io.WriteString(w, strings.Repeat("binary\x00\xff", 100))
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		h := &exportHandoff{}
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); _ = h.put(p) }()
		go func() { defer wg.Done(); h.discard() }()
		wg.Wait()
		h.discard()
		assertNoExportTemps(t, filepath.Join(dir, "out"))
	}
}

func TestExportButtonsAndMenusShareStableCommands(t *testing.T) {
	a, p, q, path := artifactExportFixture(t)
	tt := ui.NewTester(func(c *ui.Context) { a.artifactView(c, p) }, 800, 600)
	if err := tt.Click("导出文件"); err != nil {
		t.Fatal(err)
	}
	records := a.operationStore().Snapshot()
	last := records[len(records)-1]
	if last.Command == nil || last.Command.ID != "artifact.export" || last.Command.Source != "button" {
		t.Fatal("artifact button bypassed command", last)
	}
	r, _ := a.UICommandResult(last.Command.RequestID)
	r = waitExport(t, a, q, r)
	if r.Status != "completed" {
		t.Fatal(r)
	}
	p.kind = "history"
	path = filepath.Join(filepath.Dir(path), "history.json")
	a.exportSave = func(mygo.SaveDialogOptions) (string, error) { return path, nil }
	tt = ui.NewTester(func(c *ui.Context) {
		a.historyView(c, a.current(), p)
	}, 1000, 600)
	if err := tt.Click("更多"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("结果", "导出全部结果 · JSON…"); err != nil {
		t.Fatal(err)
	}
	records = a.operationStore().Snapshot()
	last = records[len(records)-1]
	if last.Command == nil || last.Command.ID != "results.export" || last.Command.Source != "menu" {
		t.Fatal("result menu bypassed command", last)
	}
	r, _ = a.UICommandResult(last.Command.RequestID)
	r = waitExport(t, a, q, r)
	data, err := os.ReadFile(path)
	if r.Status != "completed" || err != nil || !json.Valid(data) {
		t.Fatal("menu output", r, err)
	}
}
