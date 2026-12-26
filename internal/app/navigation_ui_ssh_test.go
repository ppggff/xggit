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

// Headless SDK UI + actual owned OpenSSH/native Git, not macOS acceptance.
func TestNavigationUIRealSSHDerivedReadFailureRetryAndModeCancellation(t *testing.T) {
	f, dir := ownedCatalogReadSSHFixture(t, "sidebar")
	owned := sshRecoveryShellQuote(dir)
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
	opened := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageExportRequest("repo.ssh.open", cmdexec.Args{Host: f.Host, Path: f.Repo, Git: dir + "/git", Adapter: "ssh-native"})))
	if opened.Status != "completed" {
		t.Fatal("real SSH open failed", opened.Status, opened.Error)
	}
	s, p := a.current(), a.current().current()
	tt := ui.NewTester(func(c *ui.Context) { a.sidebar(c, s) }, 400, 700)
	chooseMode := func(label string) {
		t.Helper()
		if err := tt.Click("侧栏显示"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(label); err != nil {
			t.Fatal(err)
		}
	}
	chooseMode("仅引用")
	root := mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1])
	if root.CommandID != "sidebar.configure" || root.Status != "completed" || len(root.Tasks) != 0 {
		t.Fatal("UI preference did not publish actual independent semantic change", root.Status)
	}
	roots := len(a.commands.order)
	bad := a.gitExecutor()
	bad.Executable = "/unrelated-must-not-run"
	a.taskExecutor = &bad
	a.maintainSidebarReferenceReads()
	if !s.current().referenceJob.Busy || s.current().referenceJob.Command != nil || s.current().referenceJob.Binding == nil || s.current().referenceJob.Executor.SSH.Host == "" || len(a.commands.order) != roots {
		t.Fatal("derived read borrowed execution/root")
	}
	receiveProfileCallback(t, q)()
	if s.current().referenceJob.Busy || s.current().referenceJob.Err != "" || len(s.current().membership.Visible()) == 0 || len(a.commands.order) != roots {
		t.Fatal("actual remote membership missing", s.current().referenceJob.Err)
	}
	// An actual remote error queued for the old page instance cannot become the
	// replacement page's error. Retry belongs to its newly resolved lifetime.
	f.remote(t, "printf fail > "+owned+"/mode")
	{
		nextQuery := p.timeline.Query()
		nextQuery.Text = "failure-window"
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	a.maintainSidebarReferenceReads()
	late := receiveProfileCallback(t, q)
	p.commandInstance++
	late()
	if s.current().referenceJob.Err != "" || len(a.commands.order) != roots {
		t.Fatal("late remote failure escaped final target guard", s.current().referenceJob.Err)
	}
	f.remote(t, "printf normal > "+owned+"/mode")
	{
		nextQuery := p.timeline.Query()
		nextQuery.Text = ""
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	a.maintainSidebarReferenceReads()
	receiveProfileCallback(t, q)()
	if s.current().referenceJob.Err != "" || len(s.current().membership.Visible()) == 0 {
		t.Fatal("new page lifetime failed remote retry", s.current().referenceJob.Err)
	}
	f.remote(t, "printf slow > "+owned+"/mode")
	{
		nextQuery := p.timeline.Query()
		nextQuery.Text = "slow-window"
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	a.maintainSidebarReferenceReads()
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
		t.Fatal("owned remote derived read did not start")
	}
	tt.Frame()
	chooseMode("全部")
	roots = len(a.commands.order)
	a.maintainSidebarReferenceReads()
	receiveProfileCallback(t, q)()
	if s.current().referenceJob.Busy || s.current().referenceJob.Err != "" || s.current().membership.Key() != "" || s.current().membership.Visible() != nil || len(a.commands.order) != roots {
		t.Fatal("mode switch retained or published canceled derived task")
	}
	for _, pid := range pids {
		if _, err := strconv.Atoi(pid); err != nil {
			t.Fatal("bad owned PID")
		}
		if strings.TrimSpace(f.remote(t, "if /bin/kill -0 "+pid+" 2>/dev/null;then printf alive;fi")) != "" {
			t.Fatal("derived cancel retained owned remote process")
		}
	}
	t.Log("actual owned SSH: SDK sidebar mode command, rootless bound membership read, stale remote failure rejection, new-instance retry, mode cancellation and PID release; original remote Git fingerprint unchanged")
}
