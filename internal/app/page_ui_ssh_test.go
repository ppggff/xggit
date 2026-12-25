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

// Owned real OpenSSH/native Git plus actual in-process SDK controls. This is
// separate from macOS window acceptance and preserves the original remote repo.
func TestTagUIRealSSHReadFailureCancelPoseAndIndependentSnapshot(t *testing.T) {
	f, dir := ownedCatalogReadSSHFixture(t, "page-ui")
	owned := sshRecoveryShellQuote(dir)
	repo := dir + "/repository"
	quoted := sshRecoveryShellQuote(repo)
	wrapper := "#!/bin/sh\nroot=$(dirname \"$0\")\ncase \" $* \" in *' cat-file '*) case \"$(cat \"$root/mode\")\" in slow) printf '%s\\n' \"$$\" >> \"$root/ready\";exec /bin/sleep 30;;fail) printf 'owned tag read failure\\n' >&2;exit 7;;esac;;esac\nexec /usr/bin/git \"$@\"\n"
	f.remote(t, "set -eu\n/usr/bin/git clone --no-hardlinks --quiet -- "+sshRecoveryShellQuote(f.Repo)+" "+quoted+"\nprintf '%s' "+sshRecoveryShellQuote(strings.Repeat("Owned long annotation line\n", 250))+" > "+owned+"/message\n/usr/bin/git -C "+quoted+" -c user.name=TagFixture -c user.email=tag@example.test -c commit.gpgsign=false -c core.hooksPath=/dev/null tag -a page-info -F "+owned+"/message\nprintf '%s' "+sshRecoveryShellQuote(wrapper)+" > "+owned+"/git\nchmod 700 "+owned+"/git")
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
	run := func(id string, args cmdexec.Args) cmdexec.Result {
		t.Helper()
		return waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageExportRequest(id, args)))
	}
	opened := run("repo.ssh.open", cmdexec.Args{Host: f.Host, Path: repo, Git: dir + "/git", Adapter: "ssh-native"})
	if opened.Status != "completed" {
		t.Fatal(opened.Status, opened.Error)
	}
	s := a.current()
	f.remote(t, "printf fail > "+owned+"/mode")
	failed := run("tag.open", cmdexec.Args{Target: "refs/tags/page-info"})
	p := s.current()
	if failed.Status != "failed" || p.tagContent.Loaded() || len(presentationFacts(failed, "page.body.failed")) != 1 || len(presentationFacts(failed, "tag.loaded")) != 0 {
		t.Fatal("actual Tag failure lacked truthful prefix", failed.Status, failed.Error)
	}
	tt := ui.NewTester(func(c *ui.Context) { a.tagView(c, s, p) }, 750, 350)
	f.remote(t, "printf normal > "+owned+"/mode")
	ready := run("page.refresh", cmdexec.Args{})
	tt.Frame()
	if ready.Status != "completed" || !tagShown(p) || len(presentationFacts(ready, "page.body.ready")) != 1 {
		t.Fatal("Tag retry", ready.Status, ready.Error)
	}
	for _, task := range ready.Tasks {
		if task.Binding == nil || task.Binding.Backend != "ssh-native" || task.ExecutionID != ready.RequestID {
			t.Fatal("lost original native Binding", task.Kind)
		}
	}
	if err := tt.Click("复制标签对象"); err != nil || tt.Clipboard() != p.tagContent.Info().OID {
		t.Fatal("actual original object copy failed", err, tt.Clipboard(), a.error)
	}
	tt.Scroll(720, 200, 0, 900)
	tt.Frame()
	wanted := p.tagReadingValue().Y
	if wanted < 100 {
		t.Fatal("native remote Tag scroll failed", wanted)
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
		t.Fatal("owned remote Tag read did not start")
	}
	clickShellProgressCancel(t, a, "history")
	last := mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1])
	if last.CommandID != "task.cancel" {
		t.Fatal("Tag cancel did not use the original task", last.CommandID)
	}
	canceled := waitReadLifecycle(t, a, q, pending)
	tt.Frame()
	if canceled.Status != "canceled" || len(presentationFacts(canceled, "page.body.ready")) != 0 || !tagShown(p) || p.tagReadingValue().Y != wanted {
		t.Fatal("cancel accepted late body or lost pose", canceled.Status, canceled.Error, p.tagReadingValue(), wanted)
	}
	for _, pid := range pids {
		if _, err := strconv.Atoi(pid); err != nil {
			t.Fatal("invalid owned PID")
		}
		if strings.TrimSpace(f.remote(t, "if /bin/kill -0 "+pid+" 2>/dev/null;then printf alive;fi")) != "" {
			t.Fatal("remote Tag PID retained")
		}
	}
	f.remote(t, "printf normal > "+owned+"/mode")
	saved := capturePage(p)
	dest := newPage(p.repo, "restored", "tag")
	saved.PageID = dest.id
	dest.awaitRestore(&saved)
	s.pages.Append(dest)
	roots := len(a.commands.order)
	a.readRestoredPage(s, dest)
	for dest.primaryJob.Busy {
		fileSelectionApply(t, q)
	}
	if !tagShown(dest) || dest.tagContent.Info().OID != p.tagContent.Info().OID || dest.tagReadingValue().Y != wanted || len(a.commands.order) != roots || dest.primaryJob.Command != nil || s.current() != p {
		t.Fatal("independent SSH snapshot replayed/steered/lost pose", dest.primaryJob.Err, a.error, dest.tagReadingValue())
	}
	t.Log("owned actual SSH/native Git + SDK: failed/readied Tag facts, targeted task.cancel, original Binding, actual object clipboard, native scroll preserved, late cancel/PID release, independent fixed-object snapshot with zero user roots/foreground steering; original shared remote Git fingerprint retained")
}
