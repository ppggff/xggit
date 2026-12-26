package app

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
	"xggit/internal/workspacenav"
)

func TestCatalogClosureRealSSHOwnedReadCancellationAndRestore(t *testing.T) {
	f, dir := ownedCatalogReadSSHFixture(t, "close")
	owned := sshRecoveryShellQuote(dir)
	a, local, localPage := operationFixture(t)
	a.save()
	catalogLoadForTest(t, a)
	a.syncCatalog(local.repo)
	localPage.timeline = localPage.timeline.WithDraft(localPage.timeline.Draft().WithText("keep replacement reading"))
	t.Cleanup(func() {
		a.cancelUICommands()
		if a.bindingFactory != nil {
			a.bindingFactory.Close()
		}
	})
	cfg := gitread.SSHConfig{Host: f.Host, Git: dir + "/git", Adapter: "ssh-native"}
	executor := gitread.Executor{SSH: cfg}
	binding, err := a.bindingForTask(executor)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	repo, err := gitread.Open(gitread.WithBinding(ctx, binding), cfg.Location(f.Repo))
	if err != nil {
		t.Fatal("actual SSH discovery failed", err)
	}
	p := newPage(repo, "历史", "history")
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("remote unsent close reading"))
	s := &session{repo: repo, pages: workspacenav.Of(p), workPages: map[string]*page{repo.Path: p}}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	s.current().timeline = s.current().timeline.WithIncluded(map[string]bool{})
	s.current().timeline = s.current().timeline.WithHidden(map[string]bool{})
	a.sessions = workspacenav.Of(local, s)
	a.sessions.SelectAt(1)
	a.syncCatalog(repo)
	ref, ok := a.catalog.Store().Snapshot().Resolve(repo.Identity())
	if !ok {
		t.Fatal("actual observed source missing")
	}
	if err = a.catalog.Store().Update(a.catalog.Store().Snapshot().Revision, nil, func(c *repocatalog.Catalog) error {
		id := c.InternExecution(repocatalog.ExecutionProfile{Name: "owned observed native read", Backend: repocatalog.SSHGit, Adapter: "ssh-native", Git: cfg.Git})
		_, err := c.Manage(ref.SourceID, nil, nil, nil, id, nil)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	q := make(chan func(), 16)
	a.uiPost = func(fn func()) { q <- fn }
	f.remote(t, "printf slow > "+owned+"/mode")
	lateApplied := 0
	// An actual page-owned system read: no user command root is created per
	// resource. The stable catalog.close below must release its real SSH process.
	a.taskWithExecutor(&p.fileJob, repo.Location(), "owned-page-read", &executor, func(ctx context.Context) (func(), error) {
		_, err := gitread.ProbeSSH(ctx, cfg)
		return func() {
			lateApplied++
			if current := a.current(); current != nil {
				current.current().timeline = current.current().timeline.WithDraft(current.current().timeline.Draft().WithText("late callback overwrite"))
			}
		}, err
	})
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
		t.Fatal("owned real SSH page read did not start")
	}
	beforeCommands := len(a.commands.executions)
	result := a.ExecuteUICommand(a.pageCommandRequest("catalog.close", `{"repository":"`+ref.SourceID+`"}`))
	if result.Status != "completed" || result.Data.(catalogClosureResult).Closed != 1 || a.sessions.Len() != 1 || a.current() != local || len(presentationFacts(result, "repository.closed")) != 1 || p.fileJob.Busy {
		t.Fatal("source closure failed to release its owned read", result.Status, result.Error)
	}
	receiveProfileCallback(t, q)()
	if lateApplied != 0 || len(a.commands.executions) != beforeCommands+1 || a.sessions.Len() != 1 || a.current() != local || localPage.timeline.Draft().Text() != "keep replacement reading" {
		t.Fatal("late read changed closed state or cleanup created unrelated command roots")
	}
	saved, ok := a.catalogReading(ref)
	if !ok || saved.Pages[0].Inputs.Text != p.timeline.Draft().Text() {
		t.Fatal("actual remote reading was lost")
	}
	for _, pid := range pids {
		if _, err := strconv.Atoi(pid); err != nil {
			t.Fatal("invalid owned PID")
		}
		if strings.TrimSpace(f.remote(t, "if /bin/kill -0 "+pid+" 2>/dev/null;then printf alive;fi")) != "" {
			t.Fatal("closed source left owned remote process")
		}
	}
	a.catalog.Store().Close()
	a.resume.store.Close()
	b := &App{}
	b.load()
	catalogLoadForTest(t, b)
	b.restorePanels()
	saved, ok = b.catalogReading(ref)
	if !ok || saved.Pages[0].Inputs.Text != "remote unsent close reading" || len(b.prefs.OpenSessions) != 1 || b.prefs.OpenSessions[0].Path != local.repo.Location() || b.prefs.OpenSessions[0].Pages[0].Inputs.Text != "keep replacement reading" || len(b.commands.executions) != 0 || b.catalog.Slot().Busy || b.openJob.Busy {
		t.Fatal("remote closed reading restarted an action or lost input")
	}
	t.Log("actual SSH discovery and page-owned system read, formal source closure, original target/fact, remote PID release, late callback rejection, source reading and snapshot restart without command replay verified; model integration, not native UI")
}
