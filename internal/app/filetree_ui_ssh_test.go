package app

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/files"
	"xggit/internal/workspacenav"
)

func TestFileTreeUIRealSSHMetadataFailureRetryDerivedCancelAndRestore(t *testing.T) {
	f, dir := ownedCatalogReadSSHFixture(t, "filetree-ui")
	owned := sshRecoveryShellQuote(dir)
	repo := dir + "/repository"
	quoted := sshRecoveryShellQuote(repo)
	// Every write is inside this test's owned clone. The source fixture fingerprint
	// is checked by the fixture cleanup; its wrapper/mode and Git data stay intact.
	f.remote(t, "set -eu\n/usr/bin/git clone --no-hardlinks --quiet -- "+sshRecoveryShellQuote(f.Repo)+" "+quoted+"\nmkdir -p "+quoted+"/tree-ui\nprintf 'owned file\\n' > "+quoted+"/tree-ui/file.go\nprintf 'root file\\n' > "+quoted+"/00-tree-root.txt\n/usr/bin/git -C "+quoted+" -c core.hooksPath=/dev/null add tree-ui/file.go 00-tree-root.txt\n/usr/bin/git -C "+quoted+" -c user.name=FileTreeFixture -c user.email=filetree@example.test -c commit.gpgsign=false -c core.hooksPath=/dev/null commit -qm tree-ui")
	a, _, _ := operationFixture(t)
	a.sessions = workspacenav.Tabs[*session]{}
	ensureUndoStorage(t, a)
	q := fileSelectionQueue(a)
	t.Cleanup(func() {
		a.cancelUICommands()
		for _, s := range a.sessions.All() {
			s.stop()
		}
		if a.bindingFactory != nil {
			a.bindingFactory.Close()
		}
	})
	opened := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageExportRequest("repo.ssh.open", cmdexec.Args{Host: f.Host, Path: repo, Git: dir + "/git", Adapter: "ssh-native"})))
	if opened.Status != "completed" {
		t.Fatal("SSH open failed", opened.Status, opened.Error)
	}
	s, p := a.current(), a.current().current()
	selected := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageExportRequest("file.select", cmdexec.Args{Path: "00-tree-root.txt"})))
	if selected.Status != "completed" {
		t.Fatal("root file selection", selected.Status, selected.Error)
	}
	mode := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageExportRequest("detail.mode", cmdexec.Args{Mode: "tree"})))
	if mode.Status != "completed" {
		t.Fatal(mode.Status, mode.Error)
	}
	tt := ui.NewTester(func(c *ui.Context) { a.filesView(c, p) }, 500, 500)
	if err := tt.Click("tree-ui"); err != nil {
		t.Fatal(err)
	}
	f.remote(t, "printf fail > "+owned+"/mode")
	tt.Key(0, ui.KeyRight)
	failed := mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1])
	failed = waitReadLifecycle(t, a, q, failed)
	if failed.CommandID != "tree.expand" || failed.Status != "failed" || p.files.Directory().Failure("tree-ui") == "" || len(presentationFacts(failed, "directory.metadata.failed")) != 1 {
		t.Fatal("SSH metadata failure lost original actual fact", failed.Status, failed.Error)
	}
	f.remote(t, "printf normal > "+owned+"/mode")
	tt.Frame()
	if err := tt.Click("重试目录"); err != nil {
		t.Fatal(err)
	}
	retried := mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1])
	retried = waitReadLifecycle(t, a, q, retried)
	tt.Frame()
	if retried.CommandID != "tree.retry" || retried.Status != "completed" || len(p.files.Directory().Folders()["tree-ui"]) != 1 {
		t.Fatal("SSH retry lost metadata", retried.Status, retried.Error)
	}
	if err := tt.RightClick("file.go"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("文件历史"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	history := mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1])
	history = waitReadLifecycle(t, a, q, history)
	if history.CommandID != "file.history" || history.Status != "completed" || s.current() == p || s.current().timeline.Query().Path != "tree-ui/file.go" {
		t.Fatal("original row menu lost remote path", history.Status, history.Error)
	}
	activated := a.ExecuteUICommand(a.pageExportRequest("page.activate", cmdexec.Args{Page: p.id}))
	if activated.Status != "completed" {
		t.Fatal(activated.Status, activated.Error)
	}
	// Restored applied expansion demands metadata through an independent lifetime.
	known := p.files.Directory().Read()
	delete(known.Folders, "tree-ui")
	next := files.NewDirectory(known)
	p.files = p.files.WithDirectory(next, p.mode == 1)
	p.files = p.files.Opening("tree-ui")
	roots := len(a.commands.order)
	f.remote(t, "rm -f "+owned+"/ready\nprintf slow > "+owned+"/mode")
	a.maintainDirectoryReads()
	if !p.treeJob.Busy || p.treeJob.Command != nil || len(a.commands.order) != roots {
		t.Fatal("derived SSH read created/borrowed user root")
	}
	deadline := time.Now().Add(12 * time.Second)
	var pids []string
	for time.Now().Before(deadline) {
		pids = strings.Fields(f.remote(t, "cat "+owned+"/ready 2>/dev/null || :"))
		if len(pids) > 0 {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if len(pids) == 0 {
		t.Fatal("owned directory process did not start")
	}
	clickShellProgressCancel(t, a, "tree")
	fileSelectionApply(t, q)
	if p.treeJob.Busy || !p.files.Reading().Paused {
		t.Fatal("derived cancellation did not settle")
	}
	if _, loaded := p.files.Directory().Folders()["tree-ui"]; loaded {
		t.Fatal("canceled metadata installed late")
	}
	for _, pid := range pids {
		if _, err := strconv.Atoi(pid); err != nil {
			t.Fatal("invalid owned PID")
		}
		if strings.TrimSpace(f.remote(t, "if /bin/kill -0 "+pid+" 2>/dev/null;then printf alive;fi")) != "" {
			t.Fatal("remote PID retained")
		}
	}
	f.remote(t, "printf normal > "+owned+"/mode")
	// No paused token/action is durable; restored values start a new page lifetime.
	saved := capturePage(p)
	dest := newPage(p.repo, "restored", "history")
	s.pages.Append(dest)
	s.pages.SelectAt(s.pages.Len() - 1)
	dest.awaitRestore(&saved)
	roots = len(a.commands.order)
	a.readRestoredPage(s, dest)
	for dest.primaryJob.Busy || dest.detailJob.Busy || dest.fileJob.Busy {
		fileSelectionApply(t, q)
	}
	a.maintainDirectoryReads()
	for dest.treeJob.Busy {
		fileSelectionApply(t, q)
		a.maintainDirectoryReads()
	}
	if len(a.commands.order) != roots || dest.files.Reading().Paused || len(dest.files.Directory().Folders()["tree-ui"]) != 1 || dest.currentPath != saved.CurrentPath {
		t.Fatal("restoration replayed command or lost bound metadata")
	}
	t.Log("headless SDK file tree + owned real OpenSSH/native Git: failure fact/retry/original row history, independent metadata cancellation/late rejection/PID release and direct snapshot recovery; original fixture Git fingerprint unchanged")
}
