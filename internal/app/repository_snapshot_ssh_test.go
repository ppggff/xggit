package app

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"xggit/internal/gitread"
	"xggit/internal/repocatalog"

	"github.com/egoist/mygo/ui"
)

func TestRepositorySnapshotReadRealSSHFailureRecoveryAndCancellation(t *testing.T) {
	f, dir := ownedCatalogReadSSHFixture(t, "activate")
	owned := sshRecoveryShellQuote(dir)
	a, _, _ := operationFixture(t)
	a.save()
	catalogLoadForTest(t, a)
	cfg := gitread.SSHConfig{Host: f.Host, Git: dir + "/git", Adapter: "ssh-native"}
	binding, err := a.bindingForTask(gitread.Executor{SSH: cfg})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	r, err := gitread.Open(gitread.WithBinding(ctx, binding), cfg.Location(f.Repo))
	if err != nil {
		t.Fatal(err)
	}
	a.syncCatalog(r)
	ref, ok := a.catalog.Store().Snapshot().Resolve(r.Identity())
	if !ok {
		t.Fatal("remote source missing")
	}
	c := a.catalog.Store().Snapshot()
	if err = a.catalog.Store().Update(c.Revision, nil, func(c *repocatalog.Catalog) error {
		id := c.InternExecution(repocatalog.ExecutionProfile{Name: "owned snapshot read", Backend: repocatalog.SSHGit, Adapter: "ssh-native", Git: cfg.Git})
		_, err := c.Manage(ref.SourceID, nil, nil, nil, id, nil)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	p := newPage(r, "历史", "history")
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted remote snapshot input"))
	saved := savedSession{Path: r.Location(), EntryID: ref.EntryID, SourceID: ref.SourceID, Pages: []savedPage{capturePage(p)}}
	a.startup = a.startup.WithSessions([]savedSession{saved})
	a.startup = a.startup.WithPending(saved.Path)
	queue := fileSelectionQueue(a)
	t.Cleanup(func() {
		a.openJob.Stop()
		for _, s := range a.sessions.All() {
			s.stop()
		}
		if a.bindingFactory != nil {
			a.bindingFactory.Close()
		}
	})
	count := len(a.commands.order)
	f.remote(t, "printf fail > "+owned+"/mode")
	a.readRepositorySnapshot(saved.Path)
	for a.openJob.Busy {
		fileSelectionApply(t, queue)
	}
	if a.current() == nil || !a.current().unavailable.Present() || a.current().unavailable.Snapshot().Pages[0].PageID != p.id || len(a.commands.order) != count {
		t.Fatal("actual SSH failure lost snapshot or created user root")
	}
	f.remote(t, "printf normal > "+owned+"/mode")
	a.readRepositorySnapshot(saved.Path)
	for a.openJob.Busy || a.current().moduleJob.Busy {
		fileSelectionApply(t, queue)
	}
	s := a.current()
	if s.unavailable.Present() || s.repo.Identity() != r.Identity() || s.current().id != p.id || s.current().timeline.Draft().Text() != p.timeline.Draft().Text() || len(a.commands.order) != count || a.openJob.Binding.Executor().SSH.Git != cfg.Git {
		t.Fatal("actual SSH restore lost target, applied binding or raw input")
	}
	f.remote(t, "printf slow > "+owned+"/mode")
	a.readRepositorySnapshot(saved.Path)
	var pids []string
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		pids = strings.Fields(f.remote(t, "cat "+owned+"/ready 2>/dev/null || :"))
		if len(pids) > 0 {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if len(pids) == 0 {
		t.Fatal("actual SSH read did not start")
	}
	showActivity(a, true)
	tt := ui.NewTester(func(c *ui.Context) { a.activityPanel(c, a.activityJobs()) }, 420, 360)
	if err := tt.Click("取消 · 读取仓库"); err != nil {
		t.Fatal(err)
	}
	if len(a.commands.order) != count+1 {
		t.Fatal("SSH activity cancel created unrelated roots")
	}
	canceled, _ := a.UICommandResult(a.commands.order[len(a.commands.order)-1])
	if canceled.Status != "completed" {
		t.Fatal(canceled.Status, canceled.Error)
	}
	receiveProfileCallback(t, queue)()
	if a.current() != s || s.current().id != p.id || s.current().timeline.Draft().Text() != p.timeline.Draft().Text() || a.openJob.Result != "canceled" || len(a.commands.order) != count+1 {
		t.Fatal("canceled SSH result changed saved/current owner")
	}
	for _, pid := range pids {
		if _, err := strconv.Atoi(pid); err != nil {
			t.Fatal("invalid owned PID")
		}
		if strings.TrimSpace(f.remote(t, "if /bin/kill -0 "+pid+" 2>/dev/null;then printf alive;fi")) != "" {
			t.Fatal("canceled snapshot read retained remote PID")
		}
	}
	t.Log("real SSH snapshot failure, configured binding, recovery, native component activity cancellation and remote PID release; no restore user roots")
}
