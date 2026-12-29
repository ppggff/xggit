package app

import (
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
	"xggit/internal/feature/history"
	undostack "xggit/internal/feature/undo"

	"xggit/internal/cmdexec"
	"xggit/internal/workspacenav"
)

func TestUndoRealSSHAllPayloadsFrozenBindingFailureAndCancellation(t *testing.T) {
	f, dir := ownedCatalogReadSSHFixture(t, "undo")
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
	run := func(id string, args cmdexec.Payload) cmdexec.Result {
		t.Helper()
		r := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageExportRequest(id, args)))
		if r.Status != "completed" {
			t.Fatal("actual SSH command failed", id, r.Status, r.Error)
		}
		return r
	}
	run("repo.ssh.open", sourceExample{Host: f.Host, Path: f.Repo, Git: dir + "/git", Adapter: "ssh-native"})
	s, p := a.current(), a.current().current()
	originalCount := p.timeline.Len()
	if originalCount != 2 {
		t.Fatal("incomplete actual SSH fixture history")
	}
	cfg := a.executionForLocation(p.repo.Location()).SSH
	if cfg.Git != dir+"/git" {
		t.Fatal("owned wrapper not selected")
	}
	frozen := func(id string) cmdexec.Result {
		t.Helper()
		r := a.ExecuteUICommand(a.pageCommandRequest(id, `{}`))
		if r.Status != "accepted" || s.undoRun.current == nil {
			t.Fatal("inverse did not own its read", r.Status, r.Error)
		}
		admitted := s.undoRun.current.binding.Info()
		bad := cfg
		bad.Git = "/xggit-owned-nonexistent-git"
		a.prefs.SSHProfiles[cfg.ID()] = bad
		if a.executionForLocation(p.repo.Location()).SSH.Git != bad.Git {
			t.Fatal("fixture did not replace current profile")
		}
		r = waitReadLifecycle(t, a, q, r)
		a.prefs.SSHProfiles[cfg.ID()] = cfg
		if r.Status != "completed" {
			t.Fatal("admitted inverse rebound to changed configuration", r.Status, r.Error)
		}
		for _, task := range r.Tasks {
			if task.Binding == nil || task.Binding.Backend != "ssh-native" || task.Binding.ConfigurationID != admitted.ConfigurationID || task.Binding.Generation != admitted.Generation {
				t.Fatal("required SSH continuation lost original binding", task.Kind)
			}
		}
		return r
	}
	run("history.search", historyMenuInput{Query: cmdexec.Text("xggit-owned-no-such-message"), Kind: "message"})
	if p.timeline.Len() != 0 || s.undo.At(false, s.undo.Len(false)-1).Kind != "filter" {
		t.Fatal("filter did not actually apply")
	}
	undo := frozen("history.undo")
	if p.timeline.Len() != originalCount || len(presentationFacts(undo, "undo.applied")) != 1 {
		t.Fatal("actual SSH filter inverse missing")
	}
	frozen("history.redo")
	if p.timeline.Len() != 0 {
		t.Fatal("actual SSH filter redo did not apply")
	}
	frozen("history.undo")
	s.undo = undostack.FromStacks[undoCommand](nil, nil)
	run("history.scope", historyMenuInput{Mode: "only", Target: "refs/heads/" + s.repo.Branch})
	if len(s.current().timeline.Included()) != 1 {
		t.Fatal("scope not applied")
	}
	frozen("history.undo")
	if len(s.current().timeline.Included()) != 0 {
		t.Fatal("scope inverse not applied")
	}
	frozen("history.redo")
	if len(s.current().timeline.Included()) != 1 {
		t.Fatal("scope redo not applied")
	}
	s.undo = undostack.FromStacks[undoCommand](nil, nil)
	run("favorite.set", referenceMenuInput{Kind: "commit", Target: p.CommitID(), Enabled: cmdexec.Bool(true)})
	run("history.undo", cmdexec.Empty{})
	if len(a.prefs.Stars[s.repo.Identity()]) != 0 {
		t.Fatal("favorite inverse missing")
	}
	run("history.redo", cmdexec.Empty{})
	if len(a.prefs.Stars[s.repo.Identity()]) != 1 {
		t.Fatal("favorite redo missing")
	}
	s.undo = undostack.FromStacks[undoCommand](nil, nil)
	run("file.blame", tabExample{Revision: p.CommitID(), Path: "README.md"})
	pageID := s.current().ID()
	run("page.close", cmdexec.Empty{})
	frozen("history.undo")
	if s.pages.Len() != 2 || s.current().ID() != pageID || len(s.current().blame.Lines()) == 0 {
		t.Fatal("closed actual SSH page did not restore original body")
	}
	run("history.redo", cmdexec.Empty{})
	if s.pages.Len() != 1 {
		t.Fatal("closed page redo failed")
	}
	s.undo = undostack.FromStacks[undoCommand](nil, nil)
	run("history.search", historyMenuInput{Query: cmdexec.Text("xggit-owned-no-such-message"), Kind: "message"})
	payload := undostack.SaveEntries(s.undo.Entries(false))
	before := currentFilter(s, p)
	f.remote(t, "printf fail > "+owned+"/mode")
	failed := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`)))
	if failed.Status != "failed" || len(presentationFacts(failed, "undo.applied")) != 0 || !reflect.DeepEqual(payload, undostack.SaveEntries(s.undo.Entries(false))) || !history.SameFilter(before, currentFilter(s, p)) {
		t.Fatal("remote failed inverse changed actual state", failed.Status)
	}
	f.remote(t, "printf slow > "+owned+"/mode")
	pending := a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`))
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
		t.Fatal("actual inverse SSH process did not start")
	}
	run("task.cancel", a.cancelArguments(commandJobRef{job: &p.primaryJob, owner: s, page: p, name: "history"}))
	receiveProfileCallback(t, q)()
	canceled, _ := a.UICommandResult(pending.RequestID)
	if canceled.Status != "canceled" || s.undoRun.progress.Busy() || s.undoRun.current != nil || !history.SameFilter(before, currentFilter(s, p)) || !reflect.DeepEqual(payload, undostack.SaveEntries(s.undo.Entries(false))) {
		t.Fatal("canceled actual SSH inverse changed stack or state", canceled.Status)
	}
	for _, pid := range pids {
		if _, err := strconv.Atoi(pid); err != nil {
			t.Fatal("invalid owned PID")
		}
		if strings.TrimSpace(f.remote(t, "if /bin/kill -0 "+pid+" 2>/dev/null;then printf alive;fi")) != "" {
			t.Fatal("inverse cancellation retained owned remote process")
		}
	}
	f.remote(t, "printf normal > "+owned+"/mode")
	frozen("history.undo")
	if p.timeline.Len() != originalCount {
		t.Fatal("explicit remote inverse retry failed")
	}
	t.Log("actual owned SSH four inverse payloads, original Binding across profile replacement and required continuations, real history/body, failed read, owned remote cancellation/PID release and explicit retry verified; isolated model integration, no native acceptance")
}
