package app

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdexec"
	"xggit/internal/workspacenav"
)

// Owned real OpenSSH/native Git and the actual workspace/detail SDK controls;
// this does not substitute for final macOS window acceptance.
func TestDetailUIRealSSHModeFailureRetryCancelAndOriginalMetadata(t *testing.T) {
	f, dir := ownedCatalogReadSSHFixture(t, "detail-ui")
	owned := sshRecoveryShellQuote(dir)
	wrapper := "#!/bin/sh\nroot=$(dirname \"$0\")\ncase \" $* \" in *' ls-tree '*) case \"$(cat \"$root/mode\")\" in slow) printf '%s\\n' \"$$\" >> \"$root/ready\";exec /bin/sleep 30;;fail) printf 'owned detail tree failure\\n' >&2;exit 7;;esac;;esac\nexec /usr/bin/git \"$@\"\n"
	f.remote(t, "printf '%s' "+sshRecoveryShellQuote(wrapper)+" > "+owned+"/git\nchmod 700 "+owned+"/git")
	a, _, _ := operationFixture(t)
	a.sessions = workspacenav.Tabs[*session]{}
	ensureUndoStorage(t, a)
	a.loadCatalog()
	if a.catalog.Broken() != "" {
		t.Fatal(a.catalog.Broken())
	}
	if a.catalog.Store() != nil {
		t.Cleanup(a.catalog.Store().Close)
	}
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
	run := func(id string, args cmdexec.Payload) cmdexec.Result {
		t.Helper()
		return waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageExportRequest(id, args)))
	}
	opened := run("repo.ssh.open", sourceExample{Host: f.Host, Path: f.Repo, Git: dir + "/git", Adapter: "ssh-native"})
	if opened.Status != "completed" {
		t.Fatal(opened.Status, opened.Error)
	}
	s, p := a.current(), a.current().current()
	tt := ui.NewTester(func(c *ui.Context) { a.beginWorkspaceFrame(); defer a.endWorkspaceFrame(c); a.workspace(c, s) }, 1100, 800)
	start := func(label string) cmdexec.Result {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		r := mustUICommandResult(t, a, a.commands.LatestID())
		if r.CommandID != "detail.mode" || r.Status != "accepted" {
			t.Fatal("mode intent", r.CommandID, r.Status, r.Error, a.error)
		}
		return r
	}
	oldBody, oldPath := p.fileBody.Model(), p.CurrentPath()
	f.remote(t, "printf fail > "+owned+"/mode")
	failed := waitReadLifecycle(t, a, q, start("文件树"))
	tt.Frame()
	if failed.Status != "failed" || p.Mode() != 0 || p.fileBody.Model() != oldBody || p.CurrentPath() != oldPath {
		t.Fatal("failed tree replaced applied reader", failed.Status, failed.Error)
	}
	f.remote(t, "printf normal > "+owned+"/mode")
	ready := waitReadLifecycle(t, a, q, start("文件树"))
	tt.Frame()
	if ready.Status != "completed" || p.Mode() != 1 || p.files.Directory() == nil {
		t.Fatal("real tree retry", ready.Status, ready.Error)
	}
	bound := false
	for _, task := range ready.Tasks {
		bound = bound || task.Binding != nil && task.Binding.Backend == "ssh-native" && task.ExecutionID == ready.RequestID
	}
	if !bound {
		t.Fatal("original mode task Binding lost")
	}
	if err := tt.Click("提交"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("复制完整 message"); err != nil || tt.Clipboard() != p.Commit().Message {
		t.Fatal("original remote metadata copy", err, a.error)
	}
	if result := mustUICommandResult(t, a, a.commands.LatestID()); result.CommandID != "clipboard.copy" || result.Status != "completed" || len(presentationFacts(result, "clipboard.written")) != 1 {
		t.Fatal("missing actual clipboard publication", result.CommandID, result.Status, result.Error)
	}
	waitReadLifecycle(t, a, q, start("变更"))
	tt.Frame()
	if p.timeline.Len() < 2 {
		t.Fatal("missing uncached second commit")
	}
	selected := run("history.select", historyChoiceInput{Mode: "replace", Commits: []string{p.timeline.ID(1)}})
	if selected.Status != "completed" {
		t.Fatal(selected.Status, selected.Error)
	}
	oldPath = p.CurrentPath()
	tt.Frame()
	f.remote(t, "rm -f "+owned+"/ready\nprintf slow > "+owned+"/mode")
	pending := start("文件树")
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
		t.Fatal("remote tree read did not start")
	}
	clickShellProgressCancel(t, a, "detail")
	canceled := waitReadLifecycle(t, a, q, pending)
	tt.Frame()
	if canceled.Status != "canceled" || p.Mode() != 0 || p.detail.Next().Mode != nil || p.CurrentPath() != oldPath {
		t.Fatal("cancel or late result acquired replacement", canceled.Status, canceled.Error)
	}
	for _, pid := range pids {
		if _, err := strconv.Atoi(pid); err != nil {
			t.Fatal("invalid owned PID")
		}
		if strings.TrimSpace(f.remote(t, "if /bin/kill -0 "+pid+" 2>/dev/null;then printf alive;fi")) != "" {
			t.Fatal("remote mode PID retained")
		}
	}
	f.remote(t, "printf normal > "+owned+"/mode")
	saved := capturePage(p)
	roots := a.commands.Len()
	rebuilt := newPage(p.repo, p.Title(), p.Kind())
	applyPageInputs(rebuilt, saved)
	rebuilt.awaitRestore(&saved)
	s.pages.Replace(s.pages.Index(), rebuilt)
	tt.Frame()
	for rebuilt.primaryJob.Busy || rebuilt.detailJob.Busy || rebuilt.fileJob.Busy {
		fileSelectionApply(t, q)
		tt.Frame()
	}
	if rebuilt.parkedReading() != nil || rebuilt.restoring() || rebuilt.CommitID() != saved.Commit || a.commands.Len() != roots {
		t.Fatal("independent remote snapshot replayed or lost target", rebuilt.CommitID(), saved.Commit, a.error)
	}
	t.Log("actual workspace/detail SDK + owned real SSH: mode failure/retry, original Binding, metadata copy, cancellation/late rejection/PID release, independent snapshot without user roots; original remote Git unchanged")
}
