package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"strconv"
	"strings"
	"testing"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/workspacenav"
)

// Real owned SSH processes with the actual command-console UI. This remains
// headless SDK integration, not macOS application acceptance.
func TestCommandUIRealSSHSequenceActualResultAndOwnedCancel(t *testing.T) {
	f, dir := ownedCatalogReadSSHFixture(t, "command-ui")
	a, _, _ := definitionFixture(t)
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
		t.Fatal("actual SSH open failed", opened.Status, opened.Error)
	}
	p := a.current().current()
	beforeCount := p.timeline.Len()
	if beforeCount != 2 {
		t.Fatal("fixture history incomplete")
	}
	root := saveSequence(t, a, `{"name":"remote UI completion","steps":[{"command":"history.search","arguments":{"query":"owned-no-such-message","kind":"message"}},{"command":"ui.state"}]}`)
	auxiliaryRun(t, a, "commands.open", cmdexec.Args{Target: root})
	tt := ui.NewTester(a.commandPanelView, 1000, 700)
	if err := tt.Click("执行命令"); err != nil {
		t.Fatal(err)
	}
	result := a.commands.panel.result
	if result.Status != "accepted" || result.CommandID != root {
		t.Fatal("UI did not start actual SSH sequence", result.Status, result.Error)
	}
	result = waitReadLifecycle(t, a, q, result)
	// Force the existing observation timer due; headless Frame does not advance wall time.
	a.commands.panel.lastPoll = time.Time{}
	a.maintainCommandPanelResult(time.Now())
	tt.Frame()
	view := sequenceView(t, result)
	if result.Status != "completed" || view.Completed != 2 || p.timeline.Len() != 0 || p.timeline.Query().Text != "owned-no-such-message" {
		t.Fatal("UI treated handler entry as actual remote success", result.Status, view.Completed)
	}
	bound := false
	for _, step := range view.Steps {
		child := mustUICommandResult(t, a, step.RequestID)
		for _, task := range child.Tasks {
			if task.Binding != nil && task.Binding.Backend == "ssh-native" {
				bound = true
			}
		}
	}
	if !bound {
		t.Fatal("actual sequence lost its SSH task binding")
	}
	cancelRoot := saveSequence(t, a, `{"name":"remote UI cancel prefix","steps":[{"command":"editor.configure","arguments":{"scope":"defaults","columns":"1"}},{"command":"history.search","arguments":{"query":"owned-distinct-slow-message","kind":"message"}},{"command":"editor.configure","arguments":{"scope":"defaults","columns":"2"}}]}`)
	f.remote(t, "printf slow > "+sshRecoveryShellQuote(dir)+"/mode")
	auxiliaryRun(t, a, "commands.open", cmdexec.Args{Target: cancelRoot})
	tt = ui.NewTester(a.commandPanelView, 1000, 700)
	if err := tt.Click("执行命令"); err != nil {
		t.Fatal(err)
	}
	pending := a.commands.panel.result
	if pending.Status != "accepted" || pending.CommandID != cancelRoot || !p.primaryJob.Busy {
		t.Fatal("actual remote cancel run was not pending", pending.Status, pending.Error)
	}
	deadline := time.Now().Add(12 * time.Second)
	var pids []string
	for time.Now().Before(deadline) {
		pids = strings.Fields(f.remote(t, "cat "+sshRecoveryShellQuote(dir)+"/ready 2>/dev/null || :"))
		if len(pids) > 0 {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if len(pids) == 0 {
		t.Fatal("owned remote UI read did not start")
	}
	if err := tt.Click("取消组合运行"); err != nil {
		t.Fatal(err)
	}
	observed := mustUICommandResult(t, a, pending.RequestID)
	t.Logf("after owned UI cancellation: status=%s error=%q busy=%v generation=%d queued=%d", observed.Status, a.error, p.primaryJob.Busy, p.primaryJob.Seq, len(q))
	receiveProfileCallback(t, q)()
	final := mustUICommandResult(t, a, pending.RequestID)
	view = sequenceView(t, final)
	if final.Status != "partial" || view.Cause != "canceled" || view.Completed != 1 || len(view.Steps) != 2 || a.prefs.Layout != 1 || p.timeline.Query().Text != "owned-no-such-message" || p.primaryJob.Busy {
		t.Fatal("UI cancel lost actual prefix or published late remote result", final.Status, view.Cause, view.Completed)
	}
	for _, pid := range pids {
		if _, err := strconv.Atoi(pid); err != nil {
			t.Fatal("bad owned PID")
		}
		if strings.TrimSpace(f.remote(t, fmt.Sprintf("if /bin/kill -0 %s 2>/dev/null;then printf alive;fi", pid))) != "" {
			t.Fatal("UI cancel retained owned remote process")
		}
	}
	t.Log("headless command UI executed real owned SSH sequence, retained actual completion/tasks and canceled the original slow SSH root with partial prefix, late rejection and remote PID release; no native-app acceptance")
}
