package app

import (
	"strconv"
	"strings"
	"testing"
	"time"
	"xggit/internal/cmdexec"
)

func TestCatalogWriteRealSSHSaveReloadFailureRetryAndCancellation(t *testing.T) {
	f, dir := ownedCatalogReadSSHFixture(t, "write")
	owned := sshRecoveryShellQuote(dir)
	// All programs and controls belong to this test's fresh directory.
	wrapper := "#!/bin/sh\nroot=$(dirname \"$0\")\ncase \"$(cat \"$root/mode\")\" in\nslow) printf '%s\\n' \"$$\" >> \"$root/ready\";exec /bin/sleep 30;;\nrefs-fail) for arg in \"$@\";do if [ \"$arg\" = for-each-ref ];then printf 'owned post-save SSH failure\\n' >&2;exit 7;fi;done;;\nesac\nexec /usr/bin/git \"$@\"\n"
	f.remote(t, "set -eu\nprintf '%s' "+sshRecoveryShellQuote(wrapper)+" > "+owned+"/git-next\nchmod 700 "+owned+"/git-next")
	a, local, _ := operationFixture(t)
	a.save()
	catalogLoadForTest(t, a)
	a.syncCatalog(local.repo)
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
	count := len(a.commands.executions)
	r := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageExportRequest("catalog.add", cmdexec.Args{Kind: "ssh-git", Host: f.Host, Path: f.Repo, Adapter: "ssh-native", Git: dir + "/git", Name: "owned native write", Open: cmdexec.Bool(true)})))
	data := r.Data.(catalogWriteResult)
	remote := a.current()
	if r.Status != "completed" || !data.Validated || !data.CatalogChanged || !data.Opened || !data.ReadingReady || remote == local || shownCatalog(a).Open || len(a.commands.executions) != count+1 {
		t.Fatal("actual SSH registration/open incomplete", r.Status, r.Error, data)
	}
	ref, ok := a.catalog.Store().Snapshot().Resolve(remote.repo.Identity())
	if !ok {
		t.Fatal("actual remote identity missing")
	}
	p := remote.current()
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("raw remote input must survive reload"))
	openCatalogWindow(t, a)
	f.remote(t, "printf refs-fail > "+owned+"/mode")
	r = waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageExportRequest("catalog.edit", cmdexec.Args{Repository: ref.SourceID, Git: dir + "/git-next"})))
	data = r.Data.(catalogWriteResult)
	if r.Status != "failed" || !data.Validated || !data.CatalogChanged || data.Reloaded != 0 || len(presentationFacts(r, "catalog.entry.configured")) != 1 || len(presentationFacts(r, "repository.reloaded")) != 0 || remote.current() != p || !shownCatalog(a).Open || p.timeline.Draft().Text() != "raw remote input must survive reload" {
		t.Fatal("actual SSH post-save failure lost truthful prefix/reading", r.Status, r.Error, data)
	}
	f.remote(t, "printf normal > "+owned+"/mode")
	r = a.ExecuteUICommand(a.pageExportRequest("catalog.edit", cmdexec.Args{Repository: ref.SourceID, Git: dir + "/git-next"}))
	admitted := a.catalog.Slot().Binding.Info()
	r = waitReadLifecycle(t, a, q, r)
	data = r.Data.(catalogWriteResult)
	if r.Status != "completed" || !data.Validated || data.CatalogChanged || data.Reloaded != 1 || remote.current() != p || p.timeline.Draft().Text() != "raw remote input must survive reload" || !shownCatalog(a).Open || len(presentationFacts(r, "catalog.entry.configured")) != 0 || len(presentationFacts(r, "repository.reloaded")) != 1 {
		t.Fatal("actual SSH retry failed or invented a second save", r.Status, r.Error, data)
	}
	for _, task := range r.Tasks {
		if task.Binding == nil || task.Binding.Backend != "ssh-native" || task.Binding.ConfigurationID != admitted.ConfigurationID || task.Binding.Generation != admitted.Generation || task.SourceID != ref.SourceID {
			t.Fatal("actual SSH task rebound", task.Kind)
		}
	}
	// Queue a successful validation, then block only the required post-save
	// read. Cancellation must retain the saved prefix and release remote work.
	f.remote(t, "cp "+owned+"/git-next "+owned+"/git-final\nchmod 700 "+owned+"/git-final")
	r = a.ExecuteUICommand(a.pageExportRequest("catalog.edit", cmdexec.Args{Repository: ref.SourceID, Git: dir + "/git-final"}))
	validation := receiveProfileCallback(t, q)
	f.remote(t, "printf slow > "+owned+"/mode")
	validation()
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
		t.Fatal("owned post-save SSH read never started")
	}
	cancel := a.ExecuteUICommand(a.pageExportRequest("task.cancel", a.cancelArguments(commandJobRef{job: &remote.workJob, owner: remote, name: "switch-worktree"})))
	if cancel.Status != "completed" {
		t.Fatal(cancel.Status, cancel.Error)
	}
	receiveProfileCallback(t, q)()
	r, _ = a.UICommandResult(r.RequestID)
	data = r.Data.(catalogWriteResult)
	if r.Status != "canceled" || !data.CatalogChanged || data.Reloaded != 0 || remote.current() != p || len(presentationFacts(r, "repository.reloaded")) != 0 || p.timeline.Draft().Text() != "raw remote input must survive reload" {
		t.Fatal("canceled SSH reload changed reading/lost durable prefix", r.Status, r.Error, data)
	}
	for _, pid := range pids {
		if _, err := strconv.Atoi(pid); err != nil {
			t.Fatal("invalid owned PID")
		}
		if strings.TrimSpace(f.remote(t, "if /bin/kill -0 "+pid+" 2>/dev/null;then printf alive;fi")) != "" {
			t.Fatal("canceled catalog write retained owned SSH PID")
		}
	}
	t.Log("real SSH registration/open, post-save failure, no-op save retry, frozen native Binding, same-session reading, actual prefix cancellation/late rejection and owned PID release; model integration, not native UI")
}
