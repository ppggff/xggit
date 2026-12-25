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

// This is an actual owned OpenSSH/native Git test, with the SDK UI in-process.
// It makes no claim about a macOS window or the user's daily application.
func TestBlameUIRealSSHRefreshFailureCancelLateReleaseAndSnapshot(t *testing.T) {
	f, dir := ownedCatalogReadSSHFixture(t, "blame-ui")
	owned := sshRecoveryShellQuote(dir)
	repo := dir + "/repository"
	quoted := sshRecoveryShellQuote(repo)
	wrapper := "#!/bin/sh\nroot=$(dirname \"$0\")\ncase \" $* \" in *' blame '*) case \"$(cat \"$root/mode\")\" in slow) printf '%s\\n' \"$$\" >> \"$root/ready\";exec /bin/sleep 30;;fail) printf 'owned blame Git failure\\n' >&2;exit 7;;esac;;esac\nexec /usr/bin/git \"$@\"\n"
	f.remote(t, "set -eu\n/usr/bin/git clone --no-hardlinks --quiet -- "+sshRecoveryShellQuote(f.Repo)+" "+quoted+"\ni=0;while test $i -lt 180;do printf 'blame row %s\\n' \"$i\";i=$((i+1));done > "+quoted+"/blame.txt\n/usr/bin/git -C "+quoted+" -c core.hooksPath=/dev/null add blame.txt\n/usr/bin/git -C "+quoted+" -c user.name=BlameFixture -c user.email=blame@example.test -c commit.gpgsign=false -c core.hooksPath=/dev/null commit -qm blame-ui\nprintf '%s' "+sshRecoveryShellQuote(wrapper)+" > "+owned+"/git\nchmod 700 "+owned+"/git")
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
		t.Fatal(opened.Status, opened.Error)
	}
	s := a.current()
	got := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageExportRequest("file.blame", cmdexec.Args{Path: "blame.txt", Revision: s.repo.Head})))
	p := s.current()
	if got.Status != "completed" || len(p.blame.Lines()) != 180 {
		t.Fatal(got.Status, got.Error)
	}
	tt := ui.NewTester(func(c *ui.Context) { a.blameView(c, s, p) }, 850, 350)
	list, ok := tt.Find("Blame 列表")
	if !ok {
		t.Fatal("missing actual Blame UI")
	}
	tt.Scroll(list.X+list.W-20, list.Y+list.H/2, 0, 700)
	tt.Frame()
	wanted := p.blameViewport()
	if wanted.Row < 10 {
		t.Fatal("native scroll did not reach remote body", wanted)
	}
	f.remote(t, "printf fail > "+owned+"/mode")
	failed := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageExportRequest("page.refresh", cmdexec.Args{})))
	tt.Frame()
	if failed.Status != "failed" || len(presentationFacts(failed, "page.body.failed")) != 1 || len(presentationFacts(failed, "page.body.ready")) != 0 || len(p.blame.Lines()) != 180 || p.blameViewport() != wanted {
		t.Fatal("remote failure lost actual rows/pose/fact", failed.Status, failed.Error, p.blameViewport())
	}
	f.remote(t, "printf normal > "+owned+"/mode")
	retried := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageExportRequest("page.refresh", cmdexec.Args{})))
	tt.Frame()
	if retried.Status != "completed" || len(presentationFacts(retried, "page.body.ready")) != 1 || p.blameViewport() != wanted {
		t.Fatal("remote retry", retried.Status, retried.Error, p.blameViewport())
	}
	bound := false
	for _, task := range retried.Tasks {
		if task.Binding != nil && task.Binding.Backend == "ssh-native" && task.ExecutionID == retried.RequestID {
			bound = true
		}
	}
	if !bound {
		t.Fatal("actual Blame read lost original SSH binding")
	}
	f.remote(t, "rm -f "+owned+"/ready\nprintf slow > "+owned+"/mode")
	pending := a.ExecuteUICommand(a.pageExportRequest("page.refresh", cmdexec.Args{}))
	for !p.primaryJob.Busy {
		fileSelectionApply(t, q)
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
		t.Fatal("owned remote blame did not start")
	}
	clickShellProgressCancel(t, a, "history")
	canceled := waitReadLifecycle(t, a, q, pending)
	tt.Frame()
	if canceled.Status != "canceled" || len(presentationFacts(canceled, "page.body.ready")) != 0 || p.primaryJob.Busy || len(p.blame.Lines()) != 180 || p.blameViewport() != wanted {
		t.Fatal("cancel accepted late Blame", canceled.Status, canceled.Error, a.error)
	}
	for _, pid := range pids {
		if _, err := strconv.Atoi(pid); err != nil {
			t.Fatal("invalid owned PID")
		}
		if strings.TrimSpace(f.remote(t, "if /bin/kill -0 "+pid+" 2>/dev/null;then printf alive;fi")) != "" {
			t.Fatal("canceled Blame retained remote PID")
		}
	}
	f.remote(t, "printf normal > "+owned+"/mode")
	saved := capturePage(p)
	dest := newPage(p.repo, "restored", "blame")
	dest.awaitRestore(&saved)
	s.pages.Append(dest)
	roots := len(a.commands.order)
	a.readRestoredPage(s, dest)
	for dest.primaryJob.Busy {
		fileSelectionApply(t, q)
	}
	if len(dest.blame.Lines()) != 180 || dest.blameViewport() != wanted || len(a.commands.order) != roots || dest.primaryJob.Command != nil || dest.blame.Delivery().Version != 0 {
		t.Fatal("snapshot replayed or lost remote state", dest.primaryJob.Err, a.error)
	}
	t.Log("headless SDK Blame + owned real OpenSSH/native Git: actual refresh failure/ready receipts, original Binding, scroll preservation, frozen task cancel/late rejection/PID release, direct snapshot without command replay; original shared fixture Git fingerprint retained")
}
