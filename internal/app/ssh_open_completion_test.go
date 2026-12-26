package app

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/connections"
)

func TestSSHOpenCompletionSavesAndClosesOnlyAlongActualExecution(t *testing.T) {
	a, repo, wait := appSSHFixture(t)
	openTestPanel(t, a, "repo.ssh.dialog", cmdexec.Args{})
	before := len(a.commands.order)
	result := a.ExecuteUICommand(a.pageCommandRequest("repo.ssh.open", string(cmdexec.EncodeArgs(cmdexec.Args{Host: "completion-host", Path: repo, Adapter: "ssh-helper"}))))
	result = wait(result.RequestID)
	if result.Status != "completed" || sshForm(a).Open || len(a.prefs.SSHProfiles) != 1 || len(a.commands.order) != before+1 || len(presentationFacts(result, "ssh.connection.saved")) != 1 || len(presentationFacts(result, "panel.closed")) != 1 {
		t.Fatal("SSH completion lacks original-root actual facts", result.Status, result.Error)
	}
	if lifecycleOf(a.commands.executions[result.RequestID]).sshOpen != nil {
		t.Fatal("terminal retained endpoint/owner completion plan")
	}
	fact := connections.ServerFact.In(presentationFacts(result, "ssh.connection.saved")[0].After)
	if fact == nil || !fact.Exists || fact.Key == "" || fact.Endpoint == "" {
		t.Fatal("saved connection fact missing actual identity")
	}
	fact.Key = "mutated"
	again, _ := a.UICommandResult(result.RequestID)
	if connections.ServerFact.In(presentationFacts(again, "ssh.connection.saved")[0].After).Key == "mutated" {
		t.Fatal("fact leaked writable payload")
	}
}
func TestSSHOpenCompletionSaveFailureRetainsActualInstalledPrefix(t *testing.T) {
	a, repo, wait := appSSHFixture(t)
	openTestPanel(t, a, "repo.ssh.dialog", cmdexec.Args{})
	if err := os.Remove(prefPath()); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err := os.Mkdir(prefPath(), 0700); err != nil {
		t.Fatal(err)
	}
	result := a.ExecuteUICommand(a.pageCommandRequest("repo.ssh.open", string(cmdexec.EncodeArgs(cmdexec.Args{Host: "failed-save-host", Path: repo, Adapter: "ssh-helper"}))))
	result = wait(result.RequestID)
	if result.Status != "failed" || result.Error == nil || result.Error.Code != "settings_save_failed" || !sshForm(a).Open || len(a.prefs.SSHProfiles) != 0 || len(presentationFacts(result, "repository.installed")) != 1 || len(presentationFacts(result, "ssh.connection.saved")) != 0 || len(presentationFacts(result, "panel.closed")) != 0 {
		t.Fatal("failed save hid actual prefix or closed dialog", result.Status, result.Error)
	}
	record := retainedCommandRecord(t, a, result.ActionID)
	if record.Status != "partial" || !record.AfterApplied {
		t.Fatal("record lost actual installation on saved connection failure", record.Status)
	}
}
func TestSSHDialogCloseAfterDiscoveryCancelsRequiredReadingAndLateCallbacks(t *testing.T) {
	a, repo, _ := appSSHFixture(t)
	queue, wait := gitSettingQueue(t, a)
	openTestPanel(t, a, "repo.ssh.dialog", cmdexec.Args{})
	result := a.ExecuteUICommand(a.pageCommandRequest("repo.ssh.open", string(cmdexec.EncodeArgs(cmdexec.Args{Host: "close-after-discovery", Path: repo, Adapter: "ssh-helper"}))))
	callback := commandRecordCallback(t, queue)
	callback()
	if a.current() == nil || a.openJob.Busy || !a.current().current().primaryJob.Busy || !sshForm(a).Open {
		t.Fatal("fixture did not reach discovery/primary read window")
	}
	old := a.current().current()
	commits := old.timeline.Len()
	late1, late2 := commandRecordCallback(t, queue), commandRecordCallback(t, queue)
	auxiliaryRun(t, a, "panel.close", cmdexec.Args{Panel: "ssh"})
	openTestPanel(t, a, "repo.ssh.dialog", cmdexec.Args{})
	late1()
	late2()
	result = wait(result.RequestID)
	if result.Status != "canceled" || old.primaryJob.Busy || old.timeline.Len() != commits || !sshForm(a).Open || len(presentationFacts(result, "panel.closed")) != 0 {
		t.Fatal("close accepted late primary result or closed replacement dialog", result.Status, result.Error)
	}
}

func TestSSHOpenCompletionWaitsForRequestedWorktree(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(map[bool]string{false: "success", true: "failure"}[fail], func(t *testing.T) {
			a, repo, _ := appSSHFixture(t)
			queue, wait := gitSettingQueue(t, a)
			linked := filepath.Join(t.TempDir(), "linked")
			if out, err := exec.Command("git", "-C", repo, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "worktree", "add", "-b", "completion-linked", linked).CombinedOutput(); err != nil {
				t.Fatal(err, string(out))
			}
			r := a.ExecuteUICommand(a.pageCommandRequest("repo.ssh.open", string(cmdexec.EncodeArgs(cmdexec.Args{Host: "worktree-completion", Path: repo, Adapter: "ssh-helper"}))))
			r = wait(r.RequestID)
			if r.Status != "completed" {
				t.Fatal(r.Status, r.Error)
			}
			owner := a.current()
			originalPath := owner.repo.Path
			linked, err := filepath.EvalSymlinks(linked)
			if err != nil {
				t.Fatal(err)
			}
			old := owner.current()
			if !panelNavigationReady(old) {
				t.Fatal("original page not ready")
			}
			openTestPanel(t, a, "repo.ssh.dialog", cmdexec.Args{})
			r = a.ExecuteUICommand(a.pageCommandRequest("repo.ssh.open", string(cmdexec.EncodeArgs(cmdexec.Args{Host: "worktree-completion", Path: linked, Adapter: "ssh-helper"}))))
			for a.openJob.Busy {
				commandRecordCallback(t, queue)()
			}
			if !sshForm(a).Open || owner.repo.Path != originalPath || !owner.workJob.Busy {
				t.Fatal("old worktree ready closed requested worktree dialog", sshForm(a).Open, owner.repo.Path, owner.workJob.Busy)
			}
			late := commandRecordCallback(t, queue)
			if fail {
				a.completeTask(&owner.workJob, owner.workJob.Seq, nil, errors.New("controlled requested worktree failure"), cmdkernel.DiscardCanceledRead)
			}
			late()
			r = wait(r.RequestID)
			if fail {
				if r.Status != "failed" || !sshForm(a).Open || owner.repo.Path != originalPath || owner.current() != old || len(presentationFacts(r, "panel.closed")) != 0 {
					t.Fatal("worktree failure closed dialog or replaced ready page", r.Status, r.Error)
				}
			} else {
				if r.Status != "completed" || sshForm(a).Open || owner.repo.Path != linked || len(presentationFacts(r, "panel.closed")) != 1 {
					t.Fatal("requested worktree did not finish original close", r.Status, r.Error)
				}
			}
		})
	}
}
