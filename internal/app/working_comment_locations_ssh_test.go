package app

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"xggit/internal/feature/discussion"

	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/workspacenav"
)

func TestWorkingCommentHistoryRemainsSafeOnRealSSHDisconnect(t *testing.T) {
	f, dir := ownedCatalogReadSSHFixture(t, "working-comments")
	remoteRepo := dir + "/repo"
	quotedRepo, quotedDir := sshRecoveryShellQuote(remoteRepo), sshRecoveryShellQuote(dir)
	f.remote(t, "set -eu\ngit clone --no-local "+sshRecoveryShellQuote(f.Repo)+" "+quotedRepo+" >/dev/null 2>&1\nprintf 'ssh original line\\n' > "+quotedRepo+"/notes.txt")

	bin := t.TempDir()
	controlLog := filepath.Join(bin, "controls")
	wrapper := "#!/bin/sh\nfor arg do case \"$arg\" in ControlPath=/tmp/xggit-ssh-*) printf '%s\\n' \"${arg#ControlPath=}\" >> " + sshRecoveryShellQuote(controlLog) + ";; esac; done\nexec /usr/bin/ssh \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte(wrapper), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	a, _, _ := operationFixture(t)
	a.sessions = workspacenav.Tabs[*session]{}
	catalogLoadForTest(t, a)
	a.loadCollaboration()
	if a.collaboration.store == nil {
		t.Fatal(a.collaboration.err)
	}
	defer a.collaboration.store.Close()
	defer func() {
		a.cancelUICommands()
		for _, s := range a.sessions.All() {
			s.stop()
		}
		if a.bindingFactory != nil {
			a.bindingFactory.Close()
		}
	}()
	queue := fileSelectionQueue(a)
	wait := func(result cmdexec.Result) cmdexec.Result {
		t.Helper()
		return waitReadLifecycle(t, a, queue, result)
	}
	readRun(t, a, wait, "repo.ssh.open", sourceExample{Host: f.Host, Path: remoteRepo, Git: dir + "/git", Adapter: "ssh-native"})
	readRun(t, a, wait, "workspace.open", cmdexec.Empty{})
	s, p := a.current(), a.current().current()
	wait(collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "toggle"}))
	anchor, err := collaborationLineAnchor(p, "new", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	key := anchorEditor(anchor)
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: key})
	state := a.collaboration.snapshot()
	draft, id, err := discussion.DraftRequest(state, a.collaborationSpace(s), p.ID(), key)
	if err != nil {
		t.Fatal(err)
	}
	draft.Body = "Owned SSH line discussion"
	collabRun(t, a, p, "collaboration.draft", draft)
	published := wait(collabRun(t, a, p, id, draft))
	var thread collaboration.Result
	value, _ := json.Marshal(published.Data)
	if err := json.Unmarshal(value, &thread); err != nil || published.Status != "completed" || thread.ID == "" {
		t.Fatal("publish", published.Status, published.Error, err)
	}
	whole := anchorEditor(collaborationAnchor(p))
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: whole})
	keep, _, err := discussion.DraftRequest(a.collaboration.snapshot(), a.collaborationSpace(s), p.ID(), whole)
	if err != nil {
		t.Fatal(err)
	}
	keep.Body = "Unsubmitted workspace discussion"
	collabRun(t, a, p, "collaboration.draft", keep)
	kept := a.collaboration.snapshot().Drafts[keep.DraftID]
	f.remote(t, "printf 'changed without the original line\\n' > "+quotedRepo+"/notes.txt")
	readRun(t, a, wait, "page.refresh", cmdexec.Empty{})
	toggle := func() {
		t.Helper()
		result := wait(collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "history-toggle"}))
		if result.Status != "completed" {
			t.Fatal(result.Error)
		}
	}
	toggle()
	if row := a.workingCommentRow(s, p, thread.ID); row.Status != "history" {
		t.Fatal("fixture has no verified history", row)
	}
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "history-confirm", Target: thread.ID})
	readRun(t, a, wait, "page.refresh", cmdexec.Empty{})

	f.remote(t, "printf slow > "+quotedDir+"/mode\nrm -f "+quotedDir+"/ready")
	a.maintainWorkingCommentLocations(s, p)
	deadline := time.Now().Add(10 * time.Second)
	var pids []string
	for len(pids) == 0 && time.Now().Before(deadline) {
		pids = strings.Fields(f.remote(t, "cat "+quotedDir+"/ready 2>/dev/null || :"))
	}
	if len(pids) == 0 {
		t.Fatal("remote location check did not start")
	}
	data, err := os.ReadFile(controlLog)
	if err != nil {
		t.Fatal(err)
	}
	sockets := strings.Fields(string(data))
	if len(sockets) == 0 {
		t.Fatal("no owned SSH socket recorded")
	}
	socket := sockets[len(sockets)-1]
	if !strings.HasPrefix(socket, "/tmp/xggit-ssh-") || filepath.Dir(socket) == "/tmp" {
		t.Fatal("not a private SSH socket")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if output, err := exec.CommandContext(ctx, "/usr/bin/ssh", "-T", "-o", "BatchMode=yes", "-S", socket, "-O", "exit", f.Host).CombinedOutput(); err != nil {
		t.Fatal("close test-owned SSH connection", err, string(output))
	}
	for p.sourceJob.Busy {
		fileSelectionApply(t, queue)
	}
	if row := a.workingCommentRow(s, p, thread.ID); row.Status != "pending" {
		t.Fatal("failed SSH read must remain unverified", row)
	}
	result := a.submitCollaboration("thread.delete", collaboration.Request{Repository: a.repositoryCommandKey(s), Page: p.ID(), Target: thread.ID, ExpectedRevision: thread.Revision})
	if result.Status != "rejected" || result.Error == nil || !strings.Contains(result.Error.Message, "尚未确认失效") {
		t.Fatal("unverified history had deletion authority", result.Status, result.Error)
	}
	f.remote(t, "printf normal > "+quotedDir+"/mode\nprintf 'shifted\\nssh original line\\n' > "+quotedRepo+"/notes.txt")
	readRun(t, a, wait, "page.refresh", cmdexec.Empty{})
	toggle()
	row := a.workingCommentRow(s, p, thread.ID)
	got := a.collaboration.snapshot()
	if row.Status != "current" || row.Line != 2 || s.current() != p || p.CurrentPath() != "notes.txt" ||
		got.Threads[thread.ID].ID == "" || !reflect.DeepEqual(got.Drafts[keep.DraftID], kept) {
		t.Fatal("reconnect changed context, lost draft, or failed to relocate", row, p.CurrentPath())
	}
	t.Log("Real private SSH connection interrupted during location check. Pending history rejected deletion and reconnect restored the same page, draft and relocated line.")
}
