package app

import (
	"bytes"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdexec"
	"xggit/internal/workspacenav"
)

func TestFileBodyUIRealSSHReadingArtifactFailureCancelAndSnapshot(t *testing.T) {
	f, dir := ownedCatalogReadSSHFixture(t, "filebody-ui")
	owned := sshRecoveryShellQuote(dir)
	repo := dir + "/repository"
	quoted := sshRecoveryShellQuote(repo)
	f.remote(t, "set -eu\n/usr/bin/git clone --no-hardlinks --quiet -- "+sshRecoveryShellQuote(f.Repo)+" "+quoted+"\ni=0;while test $i -lt 160;do printf 'needle row %s\\n' \"$i\";i=$((i+1));done > "+quoted+"/body.txt\n/usr/bin/git -C "+quoted+" -c core.hooksPath=/dev/null add body.txt\n/usr/bin/git -C "+quoted+" -c user.name=FileBodyFixture -c user.email=filebody@example.test -c commit.gpgsign=false -c core.hooksPath=/dev/null commit -qm file-body")
	a, _, _ := operationFixture(t)
	a.sessions = workspacenav.Tabs[*session]{}
	ensureUndoStorage(t, a)
	queue := fileSelectionQueue(a)
	t.Cleanup(func() {
		a.cancelUICommands()
		for _, s := range a.sessions.All() {
			s.stop()
		}
		if a.bindingFactory != nil {
			a.bindingFactory.Close()
		}
	})
	open := waitReadLifecycle(t, a, queue, a.ExecuteUICommand(a.pageExportRequest("repo.ssh.open", sourceExample{Host: f.Host, Path: repo, Git: dir + "/git", Adapter: "ssh-native"})))
	if open.Status != "completed" {
		t.Fatal("remote open", open.Status, open.Error)
	}
	s, p := a.current(), a.current().current()
	selectFile := waitReadLifecycle(t, a, queue, a.ExecuteUICommand(a.pageExportRequest("file.select", fileSelectionInput{Path: "body.txt"})))
	if selectFile.Status != "completed" {
		t.Fatal(selectFile.Status, selectFile.Error)
	}
	themeRun(t, a, "file.view", displayExample{Mode: "source"})
	tt := ui.NewTester(func(c *ui.Context) { a.fileView(c, s, p) }, 800, 350)
	focusBodyForTest(a, p)
	settleKeyboard(tt)
	tt.Key(ui.Cmd, ui.KeyF)
	settleKeyboard(tt)
	tt.Type("needle")
	settleKeyboard(tt)
	if side := a.contentUIState(p).Sides[0]; side.Find.Query != "needle" || side.Find.Matches != 160 {
		t.Fatal("native UI lost remote reading", side, a.error)
	}
	themeRun(t, a, "content.goto", textExample{Target: "source", Line: "120"})
	themeRun(t, a, "content.goto.apply", textExample{Target: "source"})
	settleKeyboard(tt)
	if got := bodyReaderViewForTest(t, p, "source").Cursor; got.Line != 119 || p.fileBodyReadingValue().Code.Y <= 0 {
		t.Fatal("remote body navigation did not reach actual native viewport", got)
	}
	source := p
	if source.timeline.Len() < 3 {
		t.Fatal("need distinct artifact targets")
	}
	artifact := waitReadLifecycle(t, a, queue, a.ExecuteUICommand(a.pageExportRequest("artifact.open", tabExample{Kind: "diff"})))
	p = s.current()
	if artifact.Status != "completed" || !p.hasSource() || len(p.fileBody.Text()) == 0 {
		t.Fatal("remote artifact", artifact.Status, artifact.Error)
	}
	want := bytes.Clone(p.fileBody.Raw())
	saved := capturePage(p)
	f.remote(t, "printf fail > "+owned+"/mode")
	// Reopening the loaded comparison reuses its tab even while Git is
	// unavailable. Exercise failure and cancellation on two new comparisons.
	reused := waitReadLifecycle(t, a, queue, a.ExecuteUICommand(a.pageExportRequest("artifact.open", tabExample{Kind: "diff"})))
	if reused.Status != "completed" || s.current() != p || len(reused.Tasks) != 0 || !bytes.Equal(want, p.fileBody.Raw()) {
		t.Fatal("ready artifact did not reuse its original content", reused.Status, reused.Error)
	}
	themeRun(t, a, "page.activate", cmdexec.Address{Page: source.ID()})
	failed := waitReadLifecycle(t, a, queue, a.ExecuteUICommand(a.pageExportRequest("artifact.open", tabExample{Kind: "diff", Target: source.timeline.ID(1)})))
	failedPage := s.current()
	if failedPage == source || failedPage == p || failedPage.Comparison().New != source.timeline.ID(1) || failed.Status != "failed" || len(presentationFacts(failed, "page.body.failed")) != 1 || failedPage.hasSource() || !bytes.Equal(want, p.fileBody.Raw()) {
		t.Fatal("remote failure lost actual effect or retained body", failed.Status, failed.Error)
	}
	f.remote(t, "rm -f "+owned+"/ready\nprintf slow > "+owned+"/mode")
	themeRun(t, a, "page.activate", cmdexec.Address{Page: source.ID()})
	started := a.ExecuteUICommand(a.pageExportRequest("artifact.open", tabExample{Kind: "diff", Target: source.timeline.ID(2)}))
	canceledPage := s.current()
	if started.Status != "accepted" || canceledPage == source || canceledPage == p || canceledPage == failedPage || canceledPage.Comparison().New != source.timeline.ID(2) {
		t.Fatal("second read did not own a new comparison", started.Status, started.Error)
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
		t.Fatal("owned artifact task did not start")
	}
	themeRun(t, a, "page.cancel", cmdexec.Empty{})
	done := waitReadLifecycle(t, a, queue, started)
	if done.Status != "canceled" || canceledPage.fileJob.Busy || canceledPage.hasSource() || !bytes.Equal(want, p.fileBody.Raw()) {
		t.Fatal("canceled remote body published late", done.Status, done.Error)
	}
	for _, pid := range pids {
		if _, err := strconv.Atoi(pid); err != nil {
			t.Fatal(err)
		}
		if strings.TrimSpace(f.remote(t, "if /bin/kill -0 "+pid+" 2>/dev/null;then printf alive;fi")) != "" {
			t.Fatal("remote task retained PID")
		}
	}
	f.remote(t, "printf normal > "+owned+"/mode")
	q := newPage(p.repo, "restored", "artifact")
	q.awaitRestore(&saved)
	s.pages.Append(q)
	count := a.commands.Len()
	a.readRestoredPage(s, q)
	for q.primaryJob.Busy || q.fileJob.Busy {
		fileSelectionApply(t, queue)
	}
	if !q.hasSource() || !bytes.Equal(want, q.fileBody.Raw()) || a.commands.Len() != count || q.fileJob.Command != nil || q.bodyViewport.Delivery().Kind != "" {
		t.Fatal("remote direct snapshot lost bound body or replayed action", q.fileJob.Err, a.error)
	}
	t.Log("headless SDK body + owned real OpenSSH/native Git: source Find/GoTo, actual artifact failure, cancellation/late-result rejection/PID release, independent snapshot continuation; original fixture fingerprint retained")
}
