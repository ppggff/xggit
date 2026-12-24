package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdexec"
	"xggit/internal/workspacenav"
)

func TestSSHOpenCompletionRealSSHRequestedWorktreeAndOriginalClose(t *testing.T) {
	f, dir := ownedCatalogReadSSHFixture(t, "completion-worktree")
	workA, workB := dir+"/work-a", dir+"/work-b"
	f.remote(t, "set -eu\ngit -c core.hooksPath=/dev/null -c commit.gpgsign=false clone --no-hardlinks --no-local "+sshRecoveryShellQuote(f.Repo)+" "+sshRecoveryShellQuote(workA)+" >/dev/null 2>&1\ngit -C "+sshRecoveryShellQuote(workA)+" -c core.hooksPath=/dev/null -c commit.gpgsign=false worktree add -b completion-linked "+sshRecoveryShellQuote(workB)+" HEAD >/dev/null 2>&1\n")
	workA = strings.TrimSpace(f.remote(t, "cd "+sshRecoveryShellQuote(workA)+" && pwd -P"))
	workB = strings.TrimSpace(f.remote(t, "cd "+sshRecoveryShellQuote(workB)+" && pwd -P"))
	a, _, _ := operationFixture(t)
	a.sessions = workspacenav.Tabs[*session]{}
	queue, wait := gitSettingQueue(t, a)
	t.Cleanup(func() {
		a.cancelUICommands()
		for _, s := range a.sessions.All() {
			s.stop()
		}
		if a.bindingFactory != nil {
			a.bindingFactory.Close()
		}
	})
	result := a.ExecuteUICommand(a.pageCommandRequest("repo.ssh.open", string(cmdexec.EncodeArgs(cmdexec.Args{Host: f.Host, Path: workA, Git: dir + "/git", Adapter: "ssh-native"}))))
	result = wait(result.RequestID)
	if result.Status != "completed" || len(presentationFacts(result, "ssh.connection.saved")) != 1 {
		t.Fatal("initial real SSH open did not save actual connection", result.Status, result.Error)
	}
	owner := a.current()
	if !panelNavigationReady(owner.current()) {
		t.Fatal("first remote worktree is not ready")
	}
	openTestPanel(t, a, "repo.ssh.dialog", cmdexec.Args{})
	auxiliaryRun(t, a, "repo.draft", cmdexec.Args{Target: "ssh", Fields: []cmdexec.FormField{{Name: "host", Value: f.Host}, {Name: "path", Value: workB}, {Name: "git", Value: dir + "/git"}, {Name: "adapter", Value: "ssh-native"}}})
	tt := ui.NewTester(a.sshOpenView, 700, 700)
	roots := len(a.commands.order)
	if err := tt.Click(a.tr("打开")); err != nil {
		t.Fatal(err)
	}
	if len(a.commands.order) != roots+1 {
		t.Fatal("remote worktree UI did not submit exactly one root", a.error)
	}
	id := a.commands.order[len(a.commands.order)-1]
	for a.openJob.Busy {
		commandRecordCallback(t, queue)()
	}
	if !sshForm(a).Open || owner.repo.Path != workA || !owner.workJob.Busy {
		t.Fatal("old ready remote worktree closed target dialog", sshForm(a).Open, owner.repo.Path)
	}
	result = wait(id)
	if result.Status != "completed" || sshForm(a).Open || a.current() != owner || owner.repo.Path != workB || len(presentationFacts(result, "repository.worktree.applied")) != 1 || len(presentationFacts(result, "panel.closed")) != 1 {
		t.Fatal("target remote worktree completion did not coordinate original closure", result.Status, result.Error)
	}
	t.Log("real OpenSSH/native Git, private cloned worktree A→B, actual SDK open button, delayed target application and same-root closure verified; source fixture Git is only read")
}
