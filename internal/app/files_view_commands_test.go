package app

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/files"
	"xggit/internal/feature/operations"
	"xggit/internal/workspacenav"
)

func TestFilesViewFilterCandidateAndNativeSubmitUseCommands(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.filesView(c, p) }, 440, 420)
	if err := tt.Click("文件过滤"); err != nil {
		t.Fatal(err)
	}
	tt.Type("你好")
	if p.files.Options().Filter() != "你好" || p.files.Options().Flat() || p.files.Options().Whole() {
		t.Fatal("filter did not preserve local tree", p.files.Options().Filter())
	}
	r, _ := a.UICommandResult(a.commands.LatestID())
	if r.CommandID != "files.filter" || r.Status != "completed" || files.ListFact.In(r.Receipts[0].Effects[0].After).Filter != "你好" {
		t.Fatal(r)
	}
	tt.Key(0, ui.KeyEnter)
	r, _ = a.UICommandResult(a.commands.LatestID())
	if r.CommandID != "files.scope" {
		t.Fatal("submit bypassed scope command", r)
	}
	if got := wait(r); got.Status != "completed" {
		t.Fatal(got)
	}
	tt.Frame()
	if !p.files.Options().Whole() || p.files.Options().Flat() {
		t.Fatal("whole path search changed layout")
	}
	if err := tt.Click("清除文件过滤"); err != nil {
		t.Fatal(err)
	}
	if p.files.Options().Whole() || p.files.Options().Flat() || p.files.Options().Filter() != "" {
		t.Fatal("clear did not return to directory browsing")
	}
}

func TestFilesViewPreparedLayoutUsesLatestFilterAndCapturedBinding(t *testing.T) {
	a, p, wait := readingFixture(t, "sha256")
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
	oldFile, oldCode, model := p.CurrentPath(), p.fileBody.Model(), p.files.Directory()
	q := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageCommandRequest("files.layout", `{"mode":"list"}`))
	state := a.UIState().Repositories[0].Pages[0].FilesView
	if r.Status != "accepted" || p.files.Options().Flat() || p.files.Options().Whole() || p.files.Directory() != model || state.Pending == nil || state.Layout != "tree" || state.Pending.Layout != "list" {
		t.Fatal("requested layout published before metadata", r, state)
	}
	readRun(t, a, wait, "files.filter", filesExample{Query: cmdexec.Text("你好")})
	bound := *r.Tasks[0].Binding
	a.prefs.GitExecutable = "/missing/git-after-files-admission"
	fileSelectionApply(t, q)
	done, _ := a.UICommandResult(r.RequestID)
	if done.Status != "completed" || !p.files.Options().Flat() || !p.files.Options().Whole() || p.files.Options().Filter() != "你好" || p.CurrentPath() != oldFile || p.fileBody.Model() != oldCode || *done.Tasks[0].Binding != bound {
		t.Fatal("prepared view lost filter/reader/binding", done)
	}
	effect := done.Receipts[0].Effects[0]
	if effect.Kind != "files.view.applied" || files.ListFact.In(effect.After).Filter != "你好" || files.ListFact.In(effect.After).Scope != "all" || files.ListFact.In(effect.Before).Layout != "tree" {
		t.Fatal(effect)
	}
	files.ListFact.In(done.Receipts[0].Effects[0].After).Filter = "external mutation"
	copy, _ := a.UICommandResult(r.RequestID)
	if files.ListFact.In(copy.Receipts[0].Effects[0].After).Filter != "你好" {
		t.Fatal("result aliases tree facts")
	}
	if a.UIState().Repositories[0].Pages[0].FilesView.Pending != nil {
		t.Fatal("completed request still pending")
	}
}

func TestFilesViewFailureCancellationAndReplacementKeepAppliedLayout(t *testing.T) {
	for _, kind := range []string{"failure", "clear", "replace", "cancel", "closed", "mode"} {
		t.Run(kind, func(t *testing.T) {
			a, p, wait := readingFixture(t)
			readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
			oldFile, oldCode, oldModel := p.CurrentPath(), p.fileBody.Model(), p.files.Directory()
			q := fileSelectionQueue(a)
			if kind == "failure" {
				// Leave the already-published root/content in memory, but make the
				// real Git full-tree read fail inside this disposable fixture.
				out, err := exec.Command("git", "-C", p.repo.Path, "rev-parse", "HEAD^{tree}").Output()
				if err != nil {
					t.Fatal(err)
				}
				oid := strings.TrimSpace(string(out))
				if err := os.Remove(filepath.Join(p.repo.Path, ".git/objects", oid[:2], oid[2:])); err != nil {
					t.Fatal(err)
				}
			}
			r := a.ExecuteUICommand(a.pageCommandRequest("files.layout", `{"mode":"list"}`))
			switch kind {
			case "clear":
				readRun(t, a, wait, "files.filter", filesExample{Query: cmdexec.Text("")})
			case "replace":
				readRun(t, a, wait, "files.layout", filesExample{Mode: "tree"})
			case "cancel":
				readRun(t, a, wait, "page.cancel", cmdexec.Empty{})
			case "closed":
				a.current().pages = workspacenav.Tabs[*page]{}
			case "mode":
				next := 0
				captured := p.detail.Next()
				captured.Mode = &next
				p.detail.PendingDetail = p.detail.Replace(captured)
			}
			fileSelectionApply(t, q)
			done, _ := a.UICommandResult(r.RequestID)
			want := "canceled"
			if kind == "failure" {
				want = "failed"
			}
			if done.Status != want || p.files.Options().Flat() || p.files.Options().Whole() || p.CurrentPath() != oldFile || p.fileBody.Model() != oldCode || p.files.Directory() != oldModel || len(done.Receipts) != 0 || p.files.Reading().Folder != "" {
				t.Fatal("failed/canceled view partially applied", done)
			}
		})
	}
}

func TestFilesViewPendingSaveAndAppliedViewRestoreDoNotReplay(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
	readRun(t, a, wait, "files.filter", filesExample{Query: cmdexec.Text("你好")})
	q := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageCommandRequest("files.layout", `{"mode":"list"}`))
	saved := capturePage(p)
	if saved.FlatFiles || saved.WholeTree || saved.FileFilter != "你好" {
		t.Fatal("saved uncommitted layout", saved)
	}
	fileSelectionApply(t, q)
	done, _ := a.UICommandResult(r.RequestID)
	if done.Status != "completed" {
		t.Fatal(done)
	}
	for _, snapshot := range []savedPage{saved, capturePage(p)} {
		data, _ := json.Marshal(snapshot)
		var decoded savedPage
		if err := json.Unmarshal(data, &decoded); err != nil {
			t.Fatal(err)
		}
		b := &App{prefs: defaults()}
		dest := newPage(p.repo, "restored", "history")
		owner := &session{repo: p.repo, pages: workspacenav.Of(dest)}
		b.sessions = workspacenav.Of(owner)
		queue := fileSelectionQueue(b)
		dest.awaitRestore(&decoded)
		b.readRestoredPage(owner, dest)
		for dest.primaryJob.Busy || dest.detailJob.Busy || dest.fileJob.Busy {
			fileSelectionApply(t, queue)
		}
		if dest.files.Options().Filter() != snapshot.FileFilter || dest.files.Options().Flat() != snapshot.FlatFiles || dest.files.Options().Whole() != snapshot.WholeTree || dest.CurrentPath() != snapshot.CurrentPath || b.commands.Count() != 0 || b.filesPage(dest).Summary().Pending != nil {
			t.Fatal("restore replayed or lost successful view", b.filesPage(dest).Summary())
		}
		owner.stop()
		if b.bindingFactory != nil {
			b.bindingFactory.Close()
		}
	}
}

func TestFilesViewExplicitOwnerCASAndCommandFormRecovery(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
	owner := a.current()
	other := newPage(p.repo, "foreground", "tag")
	a.sessions.Append(&session{repo: p.repo, pages: workspacenav.Of(other)})
	a.sessions.SelectAt(1)
	readRun(t, a, wait, "files.filter", filesExample{Page: p.ID(), Query: cmdexec.Text("你好")})
	readRun(t, a, wait, "files.layout", filesExample{Page: p.ID(), Mode: "list"})
	if a.current() == owner || !p.files.Options().Flat() || !p.files.Options().Whole() {
		t.Fatal("explicit owner stole foreground")
	}
	before := a.UIState().Token
	for _, args := range []filesExample{{Page: "closed", Mode: "tree"}, {Page: p.ID(), Mode: "tree", ProjectionToken: "old-tree"}, {Page: p.ID(), Repository: "wrong-repo", Mode: "tree"}} {
		r := a.ExecuteUICommand(a.pageCommandRequest("files.layout", string(cmdexec.EncodeArgs(args))))
		if r.Status != "rejected" || a.UIState().Token != before {
			t.Fatal("rejection changed state", r)
		}
	}
	a.sessions.SelectAt(0)
	openTestPanel(t, a, "commands.open", formExample{Target: "files.filter"})
	if a.commandPanel.Value("query") != p.files.Options().Filter() {
		t.Fatal("form default used history query")
	}
	a.commandPanel.State = a.commandPanel.WithField("query", "unsubmitted file filter D")
	panel := a.snapshotCommandPanel()
	b := &App{}
	b.restoreCommandPanel(panel)
	if b.commandPanel.Value("query") != "unsubmitted file filter D" || b.commands.Count() != 0 {
		t.Fatal("draft lost or replayed")
	}
	// The existing return-to-directory action canonicalizes a list to tree.
	readRun(t, a, wait, "files.scope", filesExample{Scope: "loaded"})
	if p.files.Options().Flat() || p.files.Options().Whole() {
		t.Fatal("loaded scope left a partial path-list layout")
	}
	if !reflect.DeepEqual(captureInputs(p).FileFilter, p.files.Options().Filter()) {
		t.Fatal("filter input not saved")
	}
}

func TestShellProgressDirectoryCancelLeavesConcurrentFileReadRunning(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
	q := fileSelectionQueue(a)
	tree := a.ExecuteUICommand(a.pageCommandRequest("files.layout", `{"mode":"list"}`))
	file := a.ExecuteUICommand(a.pageCommandRequest("file.select", `{"path":"other.txt"}`))
	if !p.treeJob.Busy || !p.fileJob.Busy {
		t.Fatal("fixture is not concurrent")
	}
	tt := newShellProgressTester(t, a)
	p.treeJob.Started, p.fileJob.Started = tt.Now().Add(-shellProgressDelay), tt.Now()
	tt.Frame()
	if !tt.HasText("读取目录") {
		t.Fatal("a new file read displaced the eligible directory task")
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if p.treeJob.Busy || !p.fileJob.Busy || p.files.Options().Flat() {
		t.Fatal("directory cancel stopped the wrong read")
	}
	for p.fileJob.Busy {
		fileSelectionApply(t, q)
	}
	tree, _ = a.UICommandResult(tree.RequestID)
	file, _ = a.UICommandResult(file.RequestID)
	if tree.Status != "canceled" || file.Status != "completed" || p.CurrentPath() != "other.txt" {
		t.Fatal(tree, file)
	}
}

func TestFilesViewRejectedFilterSubmitDoesNotSearchOldText(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
	seq, count := p.treeJob.Seq, a.commands.Len()
	a.ExecuteUICommand(a.pageCommandRequest("files.scope", string(cmdexec.EncodeArgs(filesExample{Scope: "all", Query: cmdexec.Text(strings.Repeat("x", 20000))}))))
	if p.treeJob.Busy || p.treeJob.Seq != seq || p.files.Options().Filter() != "" || p.files.Options().Whole() || p.files.Options().Flat() || a.commands.Len() != count {
		t.Fatal("rejected filter was followed by a different scope operation")
	}
}

func TestFilesViewOperationLabels(t *testing.T) {
	if operations.Kind("filter-files", wordsIn("zh-Hans")) != "过滤文件路径" || operations.Kind("search-files", wordsIn("en")) != "Change file path scope" || operations.Task("configure-files", wordsIn("en")) != "Read all file paths" {
		t.Fatal("new file actions leaked implementation names")
	}
}
