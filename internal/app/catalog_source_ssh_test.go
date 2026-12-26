package app

import (
	"strconv"
	"strings"
	"testing"
	"time"
	"xggit/internal/cmdexec"
)

func TestCatalogSourceRealSSHInstallFailureRetryAndCancellation(t *testing.T) {
	f, dir := ownedCatalogReadSSHFixture(t, "source")
	owned := sshRecoveryShellQuote(dir)
	a, local, _ := operationFixture(t)
	a.save()
	catalogLoadForTest(t, a)
	a.syncCatalog(local.repo)
	base, _ := a.catalog.Store().Snapshot().Resolve(local.repo.Identity())
	t.Cleanup(func() {
		a.cancelUICommands()
		for _, s := range a.sessions.All() {
			s.stop()
		}
		if a.bindingFactory != nil {
			a.bindingFactory.Close()
		}
	})
	q := fileSelectionQueue(a)
	r := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageExportRequest("repo.source.configure", cmdexec.Args{Repository: base.SourceID, Kind: "ssh-git", Host: f.Host, Path: f.Repo, Adapter: "ssh-native", Git: dir + "/git"})))
	data := r.Data.(catalogSourceResult)
	remote := a.current()
	if r.Status != "completed" || !data.Validated || !data.CatalogSaved || !data.SnapshotSaved || !data.Installed || !data.ReadingReady || data.Retired != 1 || remote == local || remote.repo.Endpoint.Host == "" || len(presentationFacts(r, "repository.reconfigured")) != 1 || len(presentationFacts(r, "repository.closed")) != 1 {
		t.Fatal("formal local-to-SSH source transition incomplete", r.Status, r.Error, data)
	}
	ref, _ := a.catalog.Store().Snapshot().Resolve(remote.repo.Identity())
	p := remote.current()
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("remote source raw input"))
	f.remote(t, "cp "+owned+"/git "+owned+"/git-next\nchmod 700 "+owned+"/git-next")
	r = a.ExecuteUICommand(a.pageExportRequest("repo.source.configure", cmdexec.Args{Repository: ref.SourceID, Git: dir + "/git-next"}))
	validation := receiveProfileCallback(t, q)
	f.remote(t, "printf fail > "+owned+"/mode")
	validation()
	r, _ = a.UICommandResult(r.RequestID)
	r = waitReadLifecycle(t, a, q, r)
	data = r.Data.(catalogSourceResult)
	if r.Status != "failed" || !data.CatalogSaved || !data.Installed || data.ReadingReady || !data.ReusedSession || remote.current() != p || p.timeline.Draft().Text() != "remote source raw input" || len(presentationFacts(r, "repository.reloaded")) != 1 {
		t.Fatal("actual SSH body failure lost installed prefix", r.Status, r.Error, data)
	}
	f.remote(t, "printf normal > "+owned+"/mode")
	r = a.ExecuteUICommand(a.pageExportRequest("repo.source.configure", cmdexec.Args{Repository: ref.SourceID, Git: dir + "/git-next"}))
	admitted := a.catalog.Slot().Binding.Info()
	r = waitReadLifecycle(t, a, q, r)
	data = r.Data.(catalogSourceResult)
	if r.Status != "completed" || data.CatalogSaved || !data.ReadingReady || remote.current() != p || p.timeline.Draft().Text() != "remote source raw input" {
		t.Fatal("actual SSH explicit source retry incomplete", r.Status, r.Error, data)
	}
	for _, task := range r.Tasks {
		if task.Binding == nil || task.Binding.Backend != "ssh-native" || task.Binding.ConfigurationID != admitted.ConfigurationID || task.Binding.Generation != admitted.Generation || task.SourceID != ref.SourceID {
			t.Fatal("actual source SSH task rebound", task.Kind)
		}
	}
	f.remote(t, "printf slow > "+owned+"/mode")
	r = a.ExecuteUICommand(a.pageExportRequest("repo.source.configure", cmdexec.Args{Repository: ref.SourceID, Git: dir + "/git-next"}))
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
		t.Fatal("owned source validation never started")
	}
	x := a.ExecuteUICommand(a.pageExportRequest("task.cancel", a.cancelArguments(commandJobRef{job: a.catalog.Slot(), name: "catalog-management"})))
	if x.Status != "completed" {
		t.Fatal(x.Status, x.Error)
	}
	receiveProfileCallback(t, q)()
	r, _ = a.UICommandResult(r.RequestID)
	if r.Status != "canceled" || len(r.Receipts) != 0 || remote.current() != p || p.timeline.Draft().Text() != "remote source raw input" {
		t.Fatal("canceled SSH validation published late", r.Status, r.Error)
	}
	for _, pid := range pids {
		if _, err := strconv.Atoi(pid); err != nil {
			t.Fatal("invalid owned PID")
		}
		if strings.TrimSpace(f.remote(t, "if /bin/kill -0 "+pid+" 2>/dev/null;then printf alive;fi")) != "" {
			t.Fatal("canceled source validation retained owned remote process")
		}
	}
	t.Log("real SSH local-to-remote source installation, exact retirement, in-place program reload failure, explicit no-op-save retry, frozen Binding/source target, canceled validation/late rejection and owned PID release; model integration, not native UI")
}
