package app

import (
	"context"
	"github.com/egoist/mygo/ui"
	"strconv"
	"strings"
	"testing"
	"time"

	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

func TestCatalogActivationRealSSHFailureRetryAndOwnedCancellation(t *testing.T) {
	f, dir := ownedCatalogReadSSHFixture(t, "activate")
	owned := sshRecoveryShellQuote(dir)
	a, local, localPage := operationFixture(t)
	a.save()
	catalogLoadForTest(t, a)
	a.syncCatalog(local.repo)
	localPage.timeline = localPage.timeline.WithDraft(localPage.timeline.Draft().WithText("keep local raw reading"))
	cfg := gitread.SSHConfig{Host: f.Host, Git: dir + "/git", Adapter: "ssh-native"}
	binding, err := a.bindingForTask(gitread.Executor{SSH: cfg})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	repo, err := gitread.Open(gitread.WithBinding(ctx, binding), cfg.Location(f.Repo))
	if err != nil {
		t.Fatal("actual remote discovery failed", err)
	}
	a.syncCatalog(repo)
	ref, ok := a.catalog.Store().Snapshot().Resolve(repo.Identity())
	if !ok {
		t.Fatal("observed remote source missing")
	}
	c := a.catalog.Store().Snapshot()
	if err = a.catalog.Store().Update(c.Revision, nil, func(c *repocatalog.Catalog) error {
		id := c.InternExecution(repocatalog.ExecutionProfile{Name: "owned native catalog read", Backend: repocatalog.SSHGit, Adapter: "ssh-native", Git: cfg.Git})
		_, err := c.Manage(ref.SourceID, nil, nil, nil, id, nil)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		a.cancelUICommands()
		for _, s := range a.sessions.All() {
			s.stop()
		}
		if a.bindingFactory != nil {
			a.bindingFactory.Close()
		}
	})
	openCatalogWindow(t, a)
	q := fileSelectionQueue(a)
	catalogRun(t, a, "catalog.select", map[string]any{"repository": ref.SourceID})
	f.remote(t, "printf fail > "+owned+"/mode")
	tt := ui.NewTester(a.catalogView, 1100, 800)
	roots := len(a.commands.order)
	if err := tt.Click(a.tr("打开")); err != nil {
		t.Fatal(err)
	}
	if len(a.commands.order) != roots+1 {
		t.Fatal("real catalog UI did not submit one root", a.error)
	}
	r, _ := a.UICommandResult(a.commands.order[len(a.commands.order)-1])
	r = waitReadLifecycle(t, a, q, r)
	if r.Status != "failed" || a.current() != local || a.sessions.Len() != 1 || !shownCatalog(a).Open || localPage.timeline.Draft().Text() != "keep local raw reading" || len(r.Receipts) != 0 {
		t.Fatal("failed actual SSH discovery altered workspace", r.Status, r.Error)
	}
	f.remote(t, "printf normal > "+owned+"/mode")
	before := len(a.commands.executions)
	tt.Frame()
	if err := tt.Click(a.tr("打开")); err != nil {
		t.Fatal(err)
	}
	r, _ = a.UICommandResult(a.commands.order[len(a.commands.order)-1])
	admitted := a.openJob.Binding.Info()
	r = waitReadLifecycle(t, a, q, r)
	remote := a.current()
	if r.Status != "completed" || remote == local || remote.repo.Identity() != repo.Identity() || !primaryPageReady(remote.current()) || shownCatalog(a).Open || len(presentationFacts(r, "repository.discovered")) != 1 || len(presentationFacts(r, "repository.installed")) != 1 || len(presentationFacts(r, "panel.closed")) != 1 || len(a.commands.executions) != before+1 {
		t.Fatal("formal SSH reading or same-root close incomplete", r.Status, r.Error)
	}
	for _, task := range r.Tasks {
		want := admitted
		// Files reports the channel observed at task admission (e.g. before or
		// after an SFTP capability read). It is not immutable execution identity.
		if task.Binding == nil || task.Binding.Backend != "ssh-native" || task.Binding.ConfigurationID != want.ConfigurationID || task.Binding.Generation != want.Generation {
			t.Fatalf("native binding changed: task=%+v original=%+v", task.Binding, want)
		}
	}
	catalogRun(t, a, "catalog.close", map[string]any{"repository": ref.SourceID})
	openCatalogWindow(t, a)
	f.remote(t, "printf slow > "+owned+"/mode")
	r = a.ExecuteUICommand(a.pageCommandRequest("catalog.activate", `{"repository":"`+ref.SourceID+`"}`))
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
		t.Fatal("actual owned SSH read never started")
	}
	canceled := a.ExecuteUICommand(a.pageCommandRequest("task.cancel", `{"job":"open-repository"}`))
	if canceled.Status != "completed" {
		t.Fatal(canceled.Status, canceled.Error)
	}
	receiveProfileCallback(t, q)()
	r, _ = a.UICommandResult(r.RequestID)
	if r.Status != "canceled" || a.current() != local || a.sessions.Len() != 1 || !shownCatalog(a).Open || localPage.timeline.Draft().Text() != "keep local raw reading" || len(r.Receipts) != 0 {
		t.Fatal("canceled SSH activation applied late", r.Status, r.Error)
	}
	for _, pid := range pids {
		if _, err := strconv.Atoi(pid); err != nil {
			t.Fatal("invalid owned PID")
		}
		if strings.TrimSpace(f.remote(t, "if /bin/kill -0 "+pid+" 2>/dev/null;then printf alive;fi")) != "" {
			t.Fatal("canceled activation retained owned remote PID")
		}
	}
	t.Log("real OpenSSH metadata/primary read, explicit failure/retry, native frozen binding, same-root close, source cancellation, late rejection and owned PID release verified; model integration, not native UI")
}
