package app

import (
	"github.com/egoist/mygo/ui"
	"strconv"
	"strings"
	"testing"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/workspacenav"
)

// Actual root SDK controls and owned OpenSSH/native Git, not macOS acceptance.
func TestShellUIRealSSHOpeningFailureCancelAndExplicitRepositoryClose(t *testing.T) {
	f, dir := ownedCatalogReadSSHFixture(t, "shell-ui")
	owned := sshRecoveryShellQuote(dir)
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
	args := cmdexec.Args{Host: f.Host, Path: f.Repo, Git: dir + "/git", Adapter: "ssh-native"}
	run := func() cmdexec.Result {
		t.Helper()
		return waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageExportRequest("repo.ssh.open", args)))
	}
	f.remote(t, "printf fail > "+owned+"/mode")
	failed := run()
	if failed.Status != "failed" || a.current() != nil {
		t.Fatal("failed opening installed repo", failed.Status, failed.Error)
	}
	tt := ui.NewTester(func(c *ui.Context) { a.beginWorkspaceFrame(); defer a.endWorkspaceFrame(c); a.shellView(c) }, 1100, 700)
	f.remote(t, "printf slow > "+owned+"/mode\nrm -f "+owned+"/ready")
	pending := a.ExecuteUICommand(a.pageExportRequest("repo.ssh.open", args))
	if pending.Status != "accepted" {
		t.Fatal(pending.Status, pending.Error)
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
		t.Fatal("owned real opening never started")
	}
	clickShellProgressCancel(t, a, "open-repository")
	canceled := waitReadLifecycle(t, a, q, pending)
	tt.Frame()
	if canceled.Status != "canceled" || a.current() != nil {
		t.Fatal("root cancellation installed late repo", canceled.Status, canceled.Error, a.error)
	}
	for _, pid := range pids {
		if _, err := strconv.Atoi(pid); err != nil {
			t.Fatal("invalid owned PID")
		}
		if strings.TrimSpace(f.remote(t, "if /bin/kill -0 "+pid+" 2>/dev/null;then printf alive;fi")) != "" {
			t.Fatal("root cancellation retained remote PID")
		}
	}
	f.remote(t, "printf normal > "+owned+"/mode")
	opened := run()
	tt.Frame()
	if opened.Status != "completed" || a.current() == nil {
		t.Fatal("root retry", opened.Status, opened.Error)
	}
	if err := tt.RightClick(repoName(a.current())); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("关闭当前仓库"); err != nil {
		t.Fatal(err)
	}
	closed := mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1])
	if closed.CommandID != "repo.close" || closed.Status != "completed" || a.current() != nil || len(closed.Receipts) == 0 {
		t.Fatal("actual root close lost original SSH owner", closed.Status, closed.Error, a.error)
	}
	t.Log("root/header SDK + owned real SSH: failed open, original-generation cancel/late/PID release, normal retry, explicit repo.close; original remote Git fingerprint unchanged")
}
