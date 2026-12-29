package app

import (
	"strconv"
	"strings"
	"testing"
	"time"
	"xggit/internal/feature/sidebar"

	"xggit/internal/cmdexec"
	"xggit/internal/workspacenav"
)

func TestSidebarRealSSHStateLeafAndOwnedCancellation(t *testing.T) {
	f, dir := ownedCatalogReadSSHFixture(t, "sidebar")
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
			t.Fatal(id, r.Status, r.Error)
		}
		return r
	}
	run("repo.ssh.open", sourceExample{Host: f.Host, Path: f.Repo, Git: dir + "/git", Adapter: "ssh-native"})
	s, p := a.current(), a.current().current()
	if p.timeline.Len() != 2 {
		t.Fatal("incomplete actual remote history")
	}
	// In-memory sidebar state needs neither a Git binding nor a live executable.
	f.remote(t, "printf fail > "+owned+"/mode")
	before := a.commands.Len()
	expanded := run("tree.expand", treeExample{Tree: "sidebar", Repository: s.repo.Identity(), Expanded: cmdexec.Bool(true), ProjectionToken: a.sidebarProjectionToken(s)})
	if len(expanded.Tasks) != 0 || len(presentationFacts(expanded, "sidebar.expansion.applied")) != 1 || a.commands.Len() != before+1 {
		t.Fatal("sidebar expansion started unrelated roots/reads")
	}
	f.remote(t, "printf normal > "+owned+"/mode")
	target := p.timeline.ID(p.timeline.Len() - 1)
	run("favorite.set", referenceMenuInput{Kind: "commit", Target: target, Name: "owned remote old commit", Enabled: cmdexec.Bool(true)})
	key := ""
	for _, row := range a.sideRows(s) {
		if row.Group == "收藏" && row.Kind == "commit" && row.Target == target {
			key = sidebar.RowKey(row)
		}
	}
	if key == "" {
		t.Fatal("original remote leaf missing")
	}
	count := a.commands.Len()
	result := a.ExecuteUICommand(a.pageExportRequest("sidebar.navigate", sidebarInput{Direction: "activate", Target: key, Repository: s.repo.Identity(), ProjectionToken: a.sidebarProjectionToken(s)}))
	result = waitReadLifecycle(t, a, q, result)
	if result.Status != "completed" || p.CommitID() != target || s.current().sidebar.Cursor() != key || a.commands.Len() != count+1 || len(presentationFacts(result, "sidebar.cursor.applied")) != 1 || len(result.Tasks) == 0 {
		t.Fatal("remote leaf did not use one formal execution", result.Status, result.Error)
	}
	for _, task := range result.Tasks {
		if task.Binding == nil || task.Binding.Backend != "ssh-native" || task.ExecutionID != result.RequestID {
			t.Fatal("remote continuation lost original root/binding", task.Kind)
		}
	}
	// A second actual leaf read must be canceled through its original task.
	run("history.locate", historyMenuInput{Target: s.repo.Head})
	f.remote(t, "printf slow > "+owned+"/mode")
	pending := a.ExecuteUICommand(a.pageExportRequest("sidebar.navigate", sidebarInput{Direction: "activate", Target: key, ProjectionToken: a.sidebarProjectionToken(s)}))
	if pending.Status != "accepted" {
		t.Fatal("no owned remote leaf task", pending.Status, pending.Error)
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
		t.Fatal("actual leaf remote process did not start")
	}
	found := false
	for _, ref := range a.commandJobRefs() {
		if ref.job.Command != nil && ref.job.Command.Execution.Result.RequestID == pending.RequestID {
			run("task.cancel", a.cancelArguments(ref))
			found = true
			break
		}
	}
	if !found {
		t.Fatal("original leaf task not addressable")
	}
	selected, cursor := p.CommitID(), s.current().sidebar.Cursor()
	receiveProfileCallback(t, q)()
	canceled, _ := a.UICommandResult(pending.RequestID)
	if canceled.Status != "canceled" || p.CommitID() != selected || s.current().sidebar.Cursor() != cursor {
		t.Fatal("late remote leaf modified another result", canceled.Status, canceled.Error)
	}
	for _, pid := range pids {
		if _, err := strconv.Atoi(pid); err != nil {
			t.Fatal("invalid owned PID")
		}
		if strings.TrimSpace(f.remote(t, "if /bin/kill -0 "+pid+" 2>/dev/null;then printf alive;fi")) != "" {
			t.Fatal("sidebar cancellation retained owned remote process")
		}
	}
	f.remote(t, "printf normal > "+owned+"/mode")
	t.Log("actual owned SSH: sidebar state without Git, fixed leaf same root/task Binding, original cancellation and remote PID release, late result rejection and original Git fingerprint verified; model integration, not native UI")
}
