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

// Actual owned OpenSSH/native Git through SDK picker controls. This does not
// exercise a macOS application window or alter the shared wrapper/mode.
func TestFilePickerUIRealSSHFailureCancelAndFixedBlameActivation(t *testing.T) {
	f, dir := ownedCatalogReadSSHFixture(t, "picker-ui")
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
	auxiliaryRun(t, a, "navigation.files.open", cmdexec.Args{})
	tt := ui.NewTester(a.versionsView, 900, 650)
	clickLoad := func() cmdexec.Result {
		t.Helper()
		if err := tt.Click("加载版本文件候选"); err != nil {
			t.Fatal(err)
		}
		r := mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1])
		if r.CommandID != "navigation.files.load" || r.Status != "accepted" {
			t.Fatal("UI did not start original remote load", r.Status, r.Error)
		}
		return r
	}
	f.remote(t, "printf fail > "+owned+"/mode")
	failed := waitReadLifecycle(t, a, q, clickLoad())
	if failed.Status != "failed" || versionWindow(a).Loaded || a.current().versionFilesJob.Err == "" {
		t.Fatal("remote failure published a false tree", failed.Status)
	}
	tt.Frame()
	f.remote(t, "printf slow > "+owned+"/mode")
	pending := clickLoad()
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
		t.Fatal("actual owned remote picker did not start")
	}
	if err := tt.Click("取消版本文件查询"); err != nil {
		t.Fatal(err)
	}
	canceled := waitReadLifecycle(t, a, q, pending)
	if canceled.Status != "canceled" || versionWindow(a).Loaded || a.current().versionFilesJob.Busy {
		t.Fatal("cancel accepted late tree", canceled.Status)
	}
	for _, pid := range pids {
		if _, err := strconv.Atoi(pid); err != nil {
			t.Fatal("bad owned PID")
		}
		if strings.TrimSpace(f.remote(t, "if /bin/kill -0 "+pid+" 2>/dev/null;then printf alive;fi")) != "" {
			t.Fatal("picker cancellation retained remote PID")
		}
	}
	f.remote(t, "printf normal > "+owned+"/mode")
	tt.Frame()
	if err := tt.Click("版本草稿"); err != nil {
		t.Fatal(err)
	}
	tt.Command("selectAll")
	tt.Type("HEAD~1")
	loaded := waitReadLifecycle(t, a, q, clickLoad())
	tt.Frame()
	if loaded.Status != "completed" || !versionWindow(a).Loaded || versionWindow(a).RevisionDraft != "HEAD~1" || versionWindow(a).Revision == a.current().repo.Head {
		t.Fatal("UI load lost fixed revision", loaded.Status)
	}
	bound := false
	for _, task := range loaded.Tasks {
		bound = bound || (task.Binding != nil && task.Binding.Backend == "ssh-native" && task.ExecutionID == loaded.RequestID)
	}
	if !bound {
		t.Fatal("actual tree read lost original SSH binding")
	}
	if err := tt.Click("文件跳转方式"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Blame"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("README.md"); err != nil {
		t.Fatal(err)
	}
	revision := versionWindow(a).Revision
	if err := tt.Click("打开"); err != nil {
		t.Fatal(err)
	}
	result := mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1])
	result = waitReadLifecycle(t, a, q, result)
	p := a.current().current()
	if result.CommandID != "navigation.files.activate" || result.Status != "completed" || p.kind != "blame" || p.timeline.Query().Path != "README.md" || p.sourceRev != revision || len(p.blame.Lines()) == 0 || versionWindow(a).Open {
		t.Fatal("actual UI fixed blame target or same-root close lost", result.Status, result.Error, p.kind, p.sourceRev)
	}
	t.Log("headless SDK picker + real owned SSH: failure/retry, original cancel/late rejection/PID release, revision draft, bound fixed tree, kind/path selection and actual fixed blame activation/close; original remote Git fingerprint unchanged")
}
