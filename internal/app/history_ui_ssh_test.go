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

// Actual SDK controls and owned OpenSSH/native Git. This is deliberately
// separate from the final isolated macOS window acceptance.
func TestHistoryUIRealSSHFailureRetryCancelAndFrozenRowArtifact(t *testing.T) {
	f, dir := ownedCatalogReadSSHFixture(t, "history-ui")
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
	opened := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageExportRequest("repo.ssh.open", sourceExample{Host: f.Host, Path: f.Repo, Git: dir + "/git", Adapter: "ssh-native"})))
	if opened.Status != "completed" {
		t.Fatal("actual SSH open failed", opened.Status, opened.Error)
	}
	s, p := a.current(), a.current().current()
	tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, s, p) }, 1100, 700)
	start := func(label, id string) cmdexec.Result {
		t.Helper()
		if id == "history.search" {
			// Submitting a blank filter is a no-op. Match both fixture rows so
			// the failed query can be retried and canceled through its own UI.
			draft := a.ExecuteUICommand(a.pageExportRequest("search.input", historyMenuInput{Kind: "message", Query: cmdexec.Text("."), Regexp: cmdexec.Bool(true)}))
			if draft.Status != "completed" {
				t.Fatal("search draft", draft.Status, draft.Error)
			}
			tt.Frame()
		}
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		r := mustUICommandResult(t, a, a.commands.LatestID())
		if r.CommandID != id || r.Status != "accepted" {
			t.Fatal("UI lost original read", r.CommandID, r.Status, r.Error)
		}
		return r
	}
	f.remote(t, "printf fail > "+owned+"/mode")
	failed := waitReadLifecycle(t, a, q, start("搜索", "history.search"))
	if failed.Status != "failed" || p.queries.Failed() == nil {
		t.Fatal("failure lost submitted query", failed.Status, p.primaryJob.Err)
	}
	f.remote(t, "printf normal > "+owned+"/mode")
	tt.Frame()
	retried := waitReadLifecycle(t, a, q, start("重试失败查询", "page.query.retry"))
	tt.Frame()
	if retried.Status != "completed" || p.queries.Failed() != nil || p.timeline.Visible() < 2 {
		t.Fatal("retry lost actual remote history", retried.Status, p.primaryJob.Err)
	}
	before := historyProjectionToken(p)
	f.remote(t, "printf slow > "+owned+"/mode")
	pending := start("搜索", "history.search")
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
		t.Fatal("owned history process did not start")
	}
	tt.Frame()
	if err := tt.Click("取消筛选"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	cancellation := mustUICommandResult(t, a, a.commands.LatestID())
	if cancellation.CommandID != "task.cancel" || cancellation.Status != "completed" || len(presentationFacts(cancellation, "task.cancel.requested")) != 1 {
		t.Fatal("wrong filter cancellation", cancellation.CommandID, cancellation.Status, cancellation.Error)
	}
	canceled := waitReadLifecycle(t, a, q, pending)
	if canceled.Status != "canceled" || p.primaryJob.Busy || p.timeline.Visible() < 2 || historyProjectionToken(p) == before {
		t.Fatal("cancel installed late rows or lost retained history", canceled.Status)
	}
	for _, pid := range pids {
		if _, err := strconv.Atoi(pid); err != nil {
			t.Fatal("bad owned PID")
		}
		if strings.TrimSpace(f.remote(t, "if /bin/kill -0 "+pid+" 2>/dev/null;then printf alive;fi")) != "" {
			t.Fatal("history cancel retained remote PID")
		}
	}
	f.remote(t, "printf normal > "+owned+"/mode")
	tt.Frame()
	target := p.timeline.Graph().Rows[p.timeline.Visible()-1].Commit
	if err := clickCommitTitle(tt, target.Subject(), 0, true); err != nil {
		t.Fatal(err)
	}
	selection := mustUICommandResult(t, a, a.commands.LatestID())
	if selection.CommandID != "history.select" || p.CommitID() != target.OID {
		t.Fatal("right-click did not publish original selection", a.error)
	}
	if err := tt.ChooseMenuItem("复制完整 hash"); err != nil {
		t.Fatal(err)
	}
	if tt.Clipboard() != target.OID {
		t.Fatal("menu copied ambient commit", a.error)
	}
	selection = waitReadLifecycle(t, a, q, selection)
	if selection.Status != "completed" || p.CommitID() != target.OID {
		t.Fatal("actual bound selected detail failed", selection.Status, selection.Error)
	}
	bound := false
	for _, task := range selection.Tasks {
		bound = bound || task.Binding != nil && task.Binding.Backend == "ssh-native" && task.ExecutionID == selection.RequestID
	}
	if !bound {
		t.Fatal("selection lost original binding")
	}
	tt.Frame()
	if err := clickCommitTitle(tt, target.Subject(), 0, true); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("生成 Patch…"); err != nil {
		t.Fatal(err)
	}
	artifact := mustUICommandResult(t, a, a.commands.LatestID())
	artifact = waitReadLifecycle(t, a, q, artifact)
	result := s.current()
	if artifact.CommandID != "artifact.open" || artifact.Status != "completed" || result == p || result.CommitID() != target.OID || result.Comparison().New != target.OID || len(result.fileBody.Raw()) == 0 {
		t.Fatal("actual frozen row artifact lost target", artifact.Status, artifact.Error, result.Kind(), result.Comparison())
	}
	t.Log("headless SDK history + owned real SSH: failure/retry, original read cancellation/late guard/PID release, actual bound selected detail, frozen row copy and artifact; remote Git fingerprint unchanged")
}
