package app

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/files"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func TestDirectoryReadContinuationsRetainOwnerBindingAndFacts(t *testing.T) {
	a, p, wait := readingFixture(t, "sha256")
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
	// Saved descendants may already be expanded before their parent is loaded.
	p.files = p.files.Opening("deep/nested")
	q := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageCommandRequest("tree.expand", `{"tree":"files","target":"deep","expanded":true}`))
	oldPath, oldCode := p.CurrentPath(), p.fileBody.Model()
	if r.Status != "accepted" || len(r.Receipts) != 1 || files.FolderFact.In(r.Receipts[0].Effects[0].After).Loaded || !files.FolderFact.In(r.Receipts[0].Effects[0].After).Expanded {
		t.Fatal("expansion claimed metadata was already loaded", r)
	}
	state := a.UIState().Repositories[0].Pages[0]
	if state.DirectoryRead == nil || state.DirectoryRead.RequestID != r.RequestID || state.DirectoryRead.Path != "deep" {
		t.Fatal(state.DirectoryRead)
	}
	binding := *r.Tasks[0].Binding
	pendingSaved := capturePage(p)
	a.prefs.GitExecutable = "/missing/git-after-directory-admission"
	fileSelectionApply(t, q)
	first, _ := a.UICommandResult(r.RequestID)
	if first.Status != "accepted" || len(first.Tasks) != 2 || *first.Tasks[1].Binding != binding || p.files.Reading().Folder != "deep/nested" {
		t.Fatal("continuation lost original identity/binding", first)
	}
	fileSelectionApply(t, q)
	done, _ := a.UICommandResult(r.RequestID)
	if done.Status != "completed" || len(done.Receipts) != 3 || p.CurrentPath() != oldPath || p.fileBody.Model() != oldCode || p.treeJob.Busy || p.files.Reading().Folder != "" || (&App{}).folderReadState(p) != nil {
		t.Fatal("directory chain did not settle", done)
	}
	for i, dir := range []string{"deep", "deep/nested"} {
		fact := done.Receipts[i+1].Effects[0]
		if fact.Kind != "directory.metadata.loaded" || fact.Before.Path != dir || files.FolderFact.In(fact.Before).Loaded || !files.FolderFact.In(fact.After).Loaded || len(fact.After.ObjectIDs[1]) != 64 {
			t.Fatal(fact)
		}
	}
	files.FolderFact.In(*done.Target).Expanded = false
	files.FolderFact.In(done.Receipts[1].Effects[0].After).Loaded = false
	actual, _ := a.UICommandResult(r.RequestID)
	if !files.FolderFact.In(*actual.Target).Expanded || !files.FolderFact.In(actual.Receipts[1].Effects[0].After).Loaded {
		t.Fatal("directory result aliases kernel")
	}
	if taskGuardOf(a.commands.Execution(r.RequestID), p.treeJob.Seq).Owner.PageID != "" {
		t.Fatal("terminal execution retained live page")
	}
	b := &App{prefs: defaults()}
	dest := newPage(p.repo, "restored", "history")
	owner := &session{repo: p.repo, pages: workspacenav.Of(dest)}
	b.sessions = workspacenav.Of(owner)
	queue := fileSelectionQueue(b)
	dest.awaitRestore(&pendingSaved)
	b.readRestoredPage(owner, dest)
	for dest.primaryJob.Busy || dest.detailJob.Busy || dest.fileJob.Busy {
		fileSelectionApply(t, queue)
	}
	b.maintainDirectoryReads()
	for dest.treeJob.Busy {
		fileSelectionApply(t, queue)
		b.maintainDirectoryReads()
	}
	if dest.files.Reading().Paused || b.commands.Count() != 0 || !dest.files.Opened("deep/nested") || len(dest.files.Directory().Folders()["deep/nested"]) != 1 {
		t.Fatal("pending intent did not reconstruct without execution replay")
	}
	owner.stop()
	if b.bindingFactory != nil {
		b.bindingFactory.Close()
	}
}

func TestDirectoryBulkPreparedPublicationFailureAndCancellation(t *testing.T) {
	for _, mode := range []string{"success", "failure", "cancel", "collapse", "closed", "mode", "side", "scope", "selection", "background"} {
		t.Run(mode, func(t *testing.T) {
			a, p, wait := readingFixture(t)
			readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
			q := fileSelectionQueue(a)
			oldModel, oldPath, oldCode := p.files.Directory(), p.CurrentPath(), p.fileBody.Model()
			if mode == "failure" {
				out, err := exec.Command("git", "-C", p.repo.Path, "rev-parse", "HEAD^{tree}").Output()
				if err != nil {
					t.Fatal(err)
				}
				oid := strings.TrimSpace(string(out))
				if err := os.Remove(filepath.Join(p.repo.Path, ".git/objects", oid[:2], oid[2:])); err != nil {
					t.Fatal(err)
				}
			}
			r := a.ExecuteUICommand(a.pageCommandRequest("tree.expand", `{"tree":"files","expanded":true}`))
			if r.Status != "accepted" || len(r.Receipts) != 0 || !p.files.Reading().Expand || p.files.Directory() != oldModel {
				t.Fatal("bulk expansion published before read", r)
			}
			switch mode {
			case "cancel":
				a.ExecuteUICommand(a.pageCommandRequest("page.cancel", `{"target":"tree"}`))
			case "collapse":
				a.ExecuteUICommand(a.pageCommandRequest("tree.expand", `{"tree":"files","expanded":false}`))
			case "closed":
				a.current().pages = workspacenav.Tabs[*page]{}
			case "mode":
				p.installPageState(p.WithMode(0))
			case "side":
				p.installPageState(p.WithSide(p.Side() + 1))
			case "scope":
				p.installPageState(p.WithScope("staged"))
			case "selection":
				p.timeline = p.timeline.Clearing()
			case "background":
				a.current().pages.Append(newPage(p.repo, "other", "history"))
				a.current().pages.SelectAt(1)
			}
			fileSelectionApply(t, q)
			done, _ := a.UICommandResult(r.RequestID)
			want := "canceled"
			if mode == "success" || mode == "background" {
				want = "completed"
			}
			if mode == "failure" {
				want = "failed"
			}
			if done.Status != want || p.files.Reading().Folder != "" || p.files.Reading().Expand || p.CurrentPath() != oldPath || p.fileBody.Model() != oldCode || p.files.Options().Whole() || p.files.Options().Flat() {
				t.Fatal("bulk result/context/reader", done)
			}
			if want == "completed" {
				if !p.files.Opened("deep/nested") || !p.files.Directory().Whole() || len(done.Receipts) != 1 || done.Receipts[0].Effects[0].After.Path != "" || !files.FolderFact.In(done.Receipts[0].Effects[0].After).Loaded {
					t.Fatal(done)
				}
			} else if p.files.Directory() != oldModel || len(done.Receipts) != 0 {
				t.Fatal("failed bulk partially published", done)
			}
		})
	}
}

func TestDirectoryRetryNativeCommandAndFailureDoNotReplaceReader(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
	q := fileSelectionQueue(a)
	// Break a real subtree object, then restore it for the retry command.
	out, err := exec.Command("git", "-C", p.repo.Path, "rev-parse", "HEAD:deep").Output()
	if err != nil {
		t.Fatal(err)
	}
	oid := strings.TrimSpace(string(out))
	object := filepath.Join(p.repo.Path, ".git/objects", oid[:2], oid[2:])
	data, err := os.ReadFile(object)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(object); err != nil {
		t.Fatal(err)
	}
	oldPath, oldCode := p.CurrentPath(), p.fileBody.Model()
	r := a.ExecuteUICommand(a.pageCommandRequest("tree.expand", `{"tree":"files","target":"deep","expanded":true}`))
	fileSelectionApply(t, q)
	done, _ := a.UICommandResult(r.RequestID)
	if done.Status != "failed" || p.files.Directory().Failure("deep") == "" || len(done.Receipts) != 2 || done.Receipts[1].Effects[0].Kind != "directory.metadata.failed" || p.files.Reading().Folder != "" || p.fileBody.Model() != oldCode {
		t.Fatal("failure lost metadata/reader or recorded success", done)
	}
	a.maintainDirectoryReads()
	if p.treeJob.Busy {
		t.Fatal("failure automatically retried")
	}
	if err = os.WriteFile(object, data, 0444); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.filesView(c, p) }, 500, 140)
	if err = tt.Click("重试目录"); err != nil {
		t.Fatal(err)
	}
	rid := a.commands.LatestID()
	r, _ = a.UICommandResult(rid)
	if r.CommandID != "tree.retry" || r.Status != "accepted" || !p.files.Opened("deep") {
		t.Fatal(r)
	}
	fileSelectionApply(t, q)
	done, _ = a.UICommandResult(rid)
	if done.Status != "completed" || p.files.Directory().Failure("deep") != "" || p.CurrentPath() != oldPath || p.fileBody.Model() != oldCode || len(done.Receipts) != 2 {
		t.Fatal(done)
	}
	if _, loaded := p.files.Directory().Folders()["deep"]; !loaded {
		t.Fatal("retry did not load directory")
	}
	before := a.UIState().Token
	bad := a.ExecuteUICommand(a.pageCommandRequest("tree.retry", `{"target":"../deep"}`))
	if bad.Status != "rejected" || a.UIState().Token != before {
		t.Fatal(bad)
	}
}

func TestDirectoryReplacementExplicitOwnerAndRestoreWithoutReplay(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
	q := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageCommandRequest("tree.expand", `{"tree":"files","target":"deep","expanded":true}`))
	// A newer complete expansion replaces the lazy demand without undoing its
	// applied expansion. Late completion cannot publish over the replacement.
	bulk := a.ExecuteUICommand(a.pageCommandRequest("tree.expand", `{"tree":"files","expanded":true}`))
	for p.treeJob.Busy {
		fileSelectionApply(t, q)
	}
	first, _ := a.UICommandResult(r.RequestID)
	second, _ := a.UICommandResult(bulk.RequestID)
	if first.Status != "canceled" || second.Status != "completed" || !p.files.Opened("deep/nested") {
		t.Fatal(first, second)
	}
	openTestPanel(t, a, "commands.open", formExample{Target: "tree.retry"})
	a.commandPanel.State = a.commandPanel.WithField("target", "deep")
	draft := a.snapshotCommandPanel()
	data, _ := json.Marshal(capturePage(p))
	var saved savedPage
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	b := &App{prefs: defaults()}
	dest := newPage(p.repo, "restored", "history")
	owner := &session{repo: p.repo, pages: workspacenav.Of(dest)}
	b.sessions = workspacenav.Of(owner)
	b.restoreCommandPanel(draft)
	if b.commandPanel.ID() != "tree.retry" || b.commandPanel.Value("target") != "deep" || b.commands.Count() != 0 {
		t.Fatal("retry form restore ran the command or lost draft")
	}
	queue := fileSelectionQueue(b)
	dest.awaitRestore(&saved)
	b.readRestoredPage(owner, dest)
	for dest.primaryJob.Busy || dest.detailJob.Busy || dest.fileJob.Busy {
		fileSelectionApply(t, queue)
	}
	b.maintainDirectoryReads()
	for dest.treeJob.Busy {
		fileSelectionApply(t, queue)
		b.maintainDirectoryReads()
	}
	if b.commands.Count() != 0 || !slices.Contains(capturePage(dest).OpenDirs, "deep/nested") || dest.CurrentPath() != saved.CurrentPath || (&App{}).folderReadState(dest) != nil {
		t.Fatal("restoration replayed commands or lost applied state")
	}
}

func TestDirectoryCanceledDemandAndQueuedFailuresStayPausedAndRetryable(t *testing.T) {
	for _, mode := range []string{"cancel", "replace"} {
		t.Run(mode, func(t *testing.T) {
			a, p, wait := readingFixture(t)
			readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
			next := p.files.Directory()
			next = next.WithFailure("deep", "first failure").WithFailure("deep/nested", "unattempted failure")
			p.files = p.files.WithDirectory(next, p.Mode() == 1)
			q := fileSelectionQueue(a)
			r := a.ExecuteUICommand(a.pageCommandRequest("tree.retry", `{}`))
			if r.Status != "accepted" || !strings.Contains(p.files.Directory().Failure("deep/nested"), "unattempted") {
				t.Fatal(r)
			}
			if mode == "cancel" {
				a.ExecuteUICommand(a.pageCommandRequest("page.cancel", `{"target":"tree"}`))
				a.maintainDirectoryReads()
				if p.treeJob.Busy || !p.files.Reading().Paused || !a.UIState().Repositories[0].Pages[0].DirectoryReadPaused {
					t.Fatal("cancel restarted queued demand")
				}
			} else {
				// Replacing with one targeted retry must retain the unattempted
				// sibling's failure rather than clear the old queue eagerly.
				a.ExecuteUICommand(a.pageCommandRequest("tree.retry", `{"target":"deep"}`))
				for p.treeJob.Busy {
					fileSelectionApply(t, q)
				}
			}
			first, _ := a.UICommandResult(r.RequestID)
			if first.Status != "canceled" || p.files.Directory().Failure("deep/nested") != "unattempted failure" {
				t.Fatal("lost unattempted retry", first, p.files.Directory().Failed())
			}
			second := a.ExecuteUICommand(a.pageCommandRequest("tree.retry", `{"target":"deep/nested"}`))
			for p.treeJob.Busy {
				fileSelectionApply(t, q)
			}
			done, _ := a.UICommandResult(second.RequestID)
			if done.Status != "completed" || p.files.Reading().Paused || p.files.Directory().Failure("deep/nested") != "" || p.files.Opened("deep/nested") {
				t.Fatal("closed directory retry altered expansion", done)
			}
		})
	}
	// Two pending visible folders demonstrate that the ordinary frame pump
	// would have read the second folder after canceling the first demand.
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
	next := p.files.Directory()
	next = next.WithFolder("", append(slices.Clone(next.Folders()[""]), gitread.File{Path: "other-folder", Mode: "040000"}))
	p.files = p.files.WithDirectory(next, p.Mode() == 1)
	p.files = p.files.Opening("other-folder")
	q := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageCommandRequest("tree.expand", `{"tree":"files","target":"deep","expanded":true}`))
	a.ExecuteUICommand(a.pageCommandRequest("page.cancel", `{"target":"tree"}`))
	fileSelectionApply(t, q)
	a.maintainDirectoryReads()
	if p.treeJob.Busy || !p.files.Reading().Paused || p.files.Unread() != "other-folder" {
		t.Fatal("remaining folder resumed after cancel", r)
	}
	data, _ := json.Marshal(capturePage(p))
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	_, paused := fields["DirectoryReadPaused"]
	if paused || strings.Contains(string(data), r.RequestID) {
		t.Fatal("runtime demand persisted")
	}
}

func TestDirectoryLiteralStarIsNotFullTreeRequest(t *testing.T) {
	a, p, wait := readingFixture(t)
	if err := os.Mkdir(filepath.Join(p.repo.Path, "*"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.repo.Path, "*", "literal.txt"), []byte("literal folder\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.repo.Path, "README.md"), []byte("# Literal folder fixture\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "--", ":(literal)*", "README.md"}, {"commit", "-m", "Literal star folder"}} {
		cmd := exec.Command("git", append([]string{"-C", p.repo.Path, "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	readRun(t, a, wait, "page.refresh", cmdexec.Empty{})
	readRun(t, a, wait, "history.search", historyMenuInput{Query: cmdexec.Text("Literal star folder"), Kind: "message"})
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "README.md"})
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
	q := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageCommandRequest("tree.expand", `{"tree":"files","target":"*","expanded":true}`))
	if r.Status != "accepted" || p.files.Reading().All || (&App{}).folderReadState(p).Kind != "load-directory" {
		t.Fatal(r)
	}
	a.ExecuteUICommand(a.pageCommandRequest("page.cancel", `{"target":"tree"}`))
	fileSelectionApply(t, q)
	if p.files.Directory().Failure("*") == "" || p.files.Directory().Whole() {
		t.Fatal("literal star treated as bulk cancellation")
	}
	retry := a.ExecuteUICommand(a.pageCommandRequest("tree.retry", `{"target":"*"}`))
	for p.treeJob.Busy {
		fileSelectionApply(t, q)
	}
	done, _ := a.UICommandResult(retry.RequestID)
	if done.Status != "completed" || p.files.Directory().Whole() || len(p.files.Directory().Folders()["*"]) != 1 || p.files.Directory().Folders()["*"][0].Path != "*/literal.txt" {
		t.Fatal("literal star read loaded whole revision", done)
	}
	if _, loaded := p.files.Directory().Folders()["deep"]; loaded {
		t.Fatal("single star folder eagerly read other directories")
	}
}
