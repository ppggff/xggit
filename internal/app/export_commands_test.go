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
	"testing"
	"time"
	"xggit/internal/cmdkernel"

	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/feature/export"
	"xggit/internal/feature/search"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func exportRequest(id string, args cmdexec.Payload) UICommandRequest {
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
	p.installPageState(p.WithKind("artifact"))
	p.fileBody = p.fileBody.WithRaw([]byte("diff --git a/你好 b/你好\n-full\n+body\n"))
	setBodySourceFixture(p, textCode("change.diff", p.fileBody.Raw()))
	p.fileBody = p.fileBody.WithArtifact("diff", p.fileBody.ArtifactName())
	p.fileBody = p.fileBody.WithArtifact(p.fileBody.ArtifactKind(), "change.diff")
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
	data := bytes.Clone(p.fileBody.Raw())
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
	a.current().undoRun.cancel = func() { cancelCalls++ }
	r := a.ExecuteUICommand(a.pageExportRequest("artifact.export", tabExample{Revision: cmdkernel.Key(string(data))}))
	if r.Status != "accepted" || len(r.Receipts) != 0 {
		t.Fatal(r)
	}
	<-entered
	// Retarget/close the browsing source while the save is pending.
	p.fileBody = p.fileBody.WithRaw([]byte("newer artifact"))
	a.sessions = workspacenav.Tabs[*session]{}
	close(release)
	r = waitExport(t, a, q, r)
	got, err := os.ReadFile(path)
	facts := presentationFacts(r, "file.exported")
	if err != nil || r.Status != "completed" || !bytes.Equal(got, data) || len(facts) != 1 || a.exports.State.Path() != path || cancelCalls != 0 {
		t.Fatal("export failed or retargeted", r, err)
	}
	f := feature.ExportFact.In(facts[0].After)
	if f.Destination != path || f.Bytes != int64(len(data)) || f.Key != fmt.Sprintf("%x", sha256.Sum256(data)) || f.Source.PageID != p.ID() || facts[0].After.Owner.PageID != "" {
		t.Fatal("wrong effect", f)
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
			r := a.ExecuteUICommand(a.pageExportRequest("artifact.export", cmdexec.Empty{}))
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
				a.exports.Slot().Stop()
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
				target := availabilityContext{App: a, owner: a.current(), page: a.current().current()}
				h := target.exportHost()
				v, err := export.Save(h, feature.Export{Name: "change.diff", Write: func(context.Context, io.Writer) error { return errors.New("producer failed") }})
				if err != nil {
					t.Fatal(err)
				}
				e, err := prepareFeatureIntent("artifact.export", h, v, commandInvocation{}).start(cmdexec.Result{RequestID: "fixture", CommandID: "artifact.export"})
				if err != nil {
					t.Fatal(err)
				}
				a.commands.active = e
				if err := v.Apply(h, e); err != nil {
					t.Fatal(err)
				}
				a.commands.active = nil
				e.Kernel.FinishBody(nil)
				fileSelectionApply(t, q)
				if e.Kernel.Result.Status != "failed" || len(e.Kernel.Result.Receipts) != 0 {
					t.Fatal(e.Kernel.Result)
				}
				assertNoExportTemps(t, path)
				return
			}
			r := a.ExecuteUICommand(a.pageExportRequest("artifact.export", cmdexec.Empty{}))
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
	readRun(t, a, wait, "history.search", historyMenuInput{Query: cmdexec.Text(""), Kind: "message"})
	if p.historyIndex.Len() != 2 {
		t.Fatal("fixture history", p.historyIndex.Len())
	}
	original := p.timeline.Query().Clone()
	p.timeline = p.timeline.WithCommits(p.timeline.Commits()[:1])
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted draft"))
	q := fileSelectionQueue(a)
	path := filepath.Join(t.TempDir(), "history.json")
	entered, release := make(chan struct{}), make(chan struct{})
	a.exportSave = func(mygo.SaveDialogOptions) (string, error) { close(entered); <-release; return path, nil }
	denied := withoutCommandEffect(t, a, "results.export", `{"mode":"all","format":"json"}`, "file.exported")
	if denied.Status != "failed" || len(denied.Receipts) != 0 || len(denied.Tasks) != 0 || a.exports.Slot().Busy {
		t.Fatal("missing file grant reached the dialog", denied.Status, denied.Error)
	}
	select {
	case <-entered:
		t.Fatal("denied dialog opened")
	default:
	}
	r := a.ExecuteUICommand(a.pageExportRequest("results.export", searchExample{Mode: "all", Format: "json"}))
	if r.Status != "accepted" {
		t.Fatal(r)
	}
	<-entered
	e := a.commands.Execution(r.RequestID)
	if e.Kernel.Binding != p.historyIndex.Binding() {
		t.Fatal("index binding lost")
	}
	{
		nextQuery := p.timeline.Query()
		nextQuery.Text = "later query"
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	{
		nextQuery := p.timeline.Query()
		nextQuery.Tips = nil
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	a.prefs.GitExecutable = "/missing/changed-after-admission"
	close(release)
	r = waitExport(t, a, q, r)
	var out struct {
		Query   gitread.Query
		Commits []gitread.Commit
	}
	data, err := os.ReadFile(path)
	json.Unmarshal(data, &out)
	if err != nil || r.Status != "completed" || len(out.Commits) != 2 || !reflect.DeepEqual(out.Query, original) || p.timeline.Draft().Text() != "unsubmitted draft" {
		t.Fatal("all export used loaded window/draft/new backend", r, out, err)
	}
	if feature.ExportFact.In(*r.Target).Count != 2 || feature.ExportFact.In(*r.Target).SelectionKey != "" {
		t.Fatal("wrong all traversal summary", r.Target)
	}
}
func TestResultsExportSelectedFrozenSearchAndRestoreDraft(t *testing.T) {
	a, p, _ := readingFixture(t)
	p.installPageState(p.WithKind("search"))
	p.installPageState(p.WithRevision(p.CommitID()))
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted"))
	showMatches(p, search.Query{Text: "applied", Regexp: true}, gitread.Match{Path: "a.go", Line: 1, Text: "first"}, gitread.Match{Path: "b.go", Line: 2, Text: "selected\t你好"})
	selectRows(p, -1, 1)
	q := fileSelectionQueue(a)
	path := filepath.Join(t.TempDir(), "results.json")
	a.exportSave = func(mygo.SaveDialogOptions) (string, error) { return path, nil }
	projection, selection := resultProjectionToken(p), resultSelectionToken(p)
	r := a.ExecuteUICommand(a.pageExportRequest("results.export", searchExample{Mode: "selected", Format: "json", ProjectionToken: projection, SelectionToken: selection}))
	if r.Status != "accepted" {
		t.Fatal(r)
	}
	p.search = search.New()
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("later draft"))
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
	a.commandPanel.State = a.commandPanel.WithField("mode", "selected")
	a.commandPanel.State = a.commandPanel.WithField("format", "json")
	a.commandPanel.State = a.commandPanel.WithField("selectionToken", "old unsubmitted token")
	saved := a.snapshotCommandPanel()
	b := &App{}
	b.restoreCommandPanel(saved)
	if !reflect.DeepEqual(saved.Values, b.snapshotCommandPanel().Values) || b.commands.Count() != 0 {
		t.Fatal("export draft replayed")
	}
	for _, args := range []searchExample{{Mode: "selected", Format: "csv", ProjectionToken: "old"}, {Mode: "all", Format: "bad"}} {
		if r := a.ExecuteUICommand(a.pageExportRequest("results.export", args)); r.Status != "rejected" {
			t.Fatal("invalid export accepted")
		}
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
	p.installPageState(p.WithKind("history"))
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

func TestExportSourceDescribesThePage(t *testing.T) {
	a, p, _, _ := artifactExportFixture(t)
	source := func() export.Source { return exportHost{featureHost{a}, a.current(), p}.Source() }
	v := source()
	if v.Restoring || v.Reading || !v.Window || v.Document == nil || v.Location != p.repo.Location() || v.Repository != p.repo.Path {
		t.Fatalf("%+v", v)
	}
	p.fileJob.Busy = true
	if source().Document != nil {
		t.Fatal("offers a document that is being read")
	}
	p.fileJob.Busy = false
	p.installPageState(p.WithKind("history"))
	if source().Document != nil {
		t.Fatal("offers the text of another page as a document")
	}
	p.primaryJob.Busy = true
	if !source().Reading {
		t.Fatal("hides that the list is being read")
	}
	p.primaryJob.Busy = false
	p.primary = p.primary.Begin(primaryTarget{saved: &savedPage{}, unverified: true}, p.primaryJob.Seq)
	if !p.restoreUnfinished() || !source().Restoring {
		t.Fatal("hides that the page is being restored")
	}
	a.uiPost = nil
	if source().Window {
		t.Fatal("claims a window")
	}
}
