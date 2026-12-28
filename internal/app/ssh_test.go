package app

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"xggit/internal/feature/workspace"

	"xggit/internal/cmdexec"
	"xggit/internal/connectionform"
	"xggit/internal/feature/connections"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"
)

func appSSHFixture(t *testing.T) (*App, string, func(string) cmdexec.Result) {
	t.Helper()
	a, _, _ := operationFixture(t)
	a.sessions = workspacenav.Tabs[*session]{}
	t.Cleanup(func() { a.sshTransport.Close() })
	_, wait := gitSettingQueue(t, a)
	root := t.TempDir()
	repo := filepath.Join(root, "repository")
	if err := os.Mkdir(repo, 0700); err != nil {
		t.Fatal(err)
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) {
		cmd := exec.Command(git, append([]string{"-C", repo, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	run("init")
	run("config", "user.name", "SSH Fixture")
	run("config", "user.email", "ssh@example.test")
	os.WriteFile(filepath.Join(repo, "notes.txt"), []byte("ssh fixture\n"), 0600)
	run("add", ".")
	run("commit", "-m", "SSH fixture")
	useFakeSSH(t)
	return a, repo, wait
}

// useFakeSSH puts an ssh on PATH that runs its command on this computer.
func useFakeSSH(t *testing.T) {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "bin")
	os.Mkdir(bin, 0700)
	os.WriteFile(filepath.Join(bin, "ssh"), []byte("#!/bin/sh\nfor last do :; done\nexec /bin/sh -c \"$last\"\n"), 0700)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}
func TestSSHCommandsSeparateEndpointIdentityAndPreserveDrafts(t *testing.T) {
	a, repo, wait := appSSHFixture(t)
	for _, host := range []string{"host-a", "host-b"} {
		args := sourceExample{Host: host, Path: repo}
		request := a.ExecuteUICommand(a.pageCommandRequest("repo.ssh.open", string(cmdexec.EncodeArgs(args))))
		if request.Status != "accepted" {
			t.Fatal(request)
		}
		if done := wait(request.RequestID); done.Status != "completed" {
			t.Fatal(done)
		}
	}
	local := a.ExecuteUICommand(a.pageCommandRequest("repo.open", string(cmdexec.EncodeArgs(tabExample{Path: repo}))))
	if done := wait(local.RequestID); done.Status != "completed" {
		t.Fatal(done)
	}
	if a.sessions.Len() != 3 {
		t.Fatal("same path on different endpoints collapsed", a.sessions.Len())
	}
	ids := map[string]bool{}
	for _, session := range a.sessions.All() {
		if ids[session.repo.Identity()] {
			t.Fatal("identity collision")
		}
		ids[session.repo.Identity()] = true
	}
	a.captureSessions()
	for _, s := range a.prefs.OpenSessions {
		if strings.HasPrefix(s.Path, "ssh:") && !strings.HasPrefix(s.Pages[0].Path, "ssh:") {
			t.Fatal("page restore lost endpoint", s)
		}
	}
	a.resume = &workspaceRuntime{input: workspace.NewInputs(map[string]inputPosition{}, "", nil, "")}
	editSSH(a, func(f *connections.Form) {
		*f = connections.Form{Open: true, Address: connectionform.Address{Host: "unsent-host", Path: "/unsent/path", Git: "/custom/git", Python: "python3"}}
	})
	data, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	json.Unmarshal(data, &saved)
	b := &App{prefs: a.prefs, resume: &workspaceRuntime{panels: &saved.Panels}}
	b.restorePanels()
	if !sshForm(b).Open || sshForm(b).Path != "/unsent/path" || b.openJob.Busy || sshTask(b).Busy || len(b.prefs.SSHProfiles) != 2 {
		t.Fatal("SSH draft replayed or lost")
	}
	if b.UIState().Drafts.SSH.Host != "unsent-host" {
		t.Fatal("missing SSH draft state")
	}
}
func TestSSHDialogDismissDoesNotOpenOrSaveConnection(t *testing.T) {
	a, repo, wait := appSSHFixture(t)
	showSSH(a, true)
	result := a.ExecuteUICommand(a.pageCommandRequest("repo.ssh.open", string(cmdexec.EncodeArgs(sourceExample{Host: "host-a", Path: repo}))))
	showSSH(a, false)
	if done := wait(result.RequestID); done.Status != "canceled" || a.sessions.Len() != 0 || len(a.prefs.SSHProfiles) != 0 {
		t.Fatal(done, a.sessions.Len())
	}
}
func TestSSHUnavailableRecoveryDoesNotReplaceAnotherEndpoint(t *testing.T) {
	for _, location := range []string{"ssh://host-b/repo", "/repo"} {
		a, _, _ := operationFixture(t)
		a.sessions = workspacenav.Tabs[*session]{}
		first := savedSession{Path: "ssh://host-a/repo", Pages: []savedPage{{Title: "preserved host A draft"}}}
		second := savedSession{Path: "ssh://host-b/repo"}
		a.addUnavailable(first, os.ErrNotExist, true)
		a.addUnavailable(second, os.ErrNotExist, true)
		repo := gitread.Placeholder(location)
		repo.Common = "/repo/.git"
		session := &session{repo: repo, pages: workspacenav.Of(newPage(repo, "history", "history"))}
		a.installSession(session, location, true)
		if a.sessions.At(0).repo.Endpoint.Host != "host-a" || !a.sessions.At(0).unavailable.Present() || a.sessions.At(0).unavailable.Snapshot().Pages[0].Title != "preserved host A draft" {
			t.Fatal("replaced another endpoint")
		}
		if location == "/repo" && a.sessions.Len() != 3 {
			t.Fatal("local recovery discarded SSH placeholder")
		}
	}
}
func TestSSHUnavailableRefreshKeepsEndpoint(t *testing.T) {
	a, repo, wait := appSSHFixture(t)
	cfg := gitread.SSHConfig{Host: "host-a"}
	location := cfg.Location(repo)
	a.addUnavailable(savedSession{Path: location}, os.ErrNotExist, true)
	s := a.current()
	result := a.ExecuteUICommand(a.pageCommandRequest("page.refresh", "{}"))
	if a.openJob.Executor.SSH.Host != "host-a" {
		t.Fatal("refresh attempted local path", a.openJob.Executor)
	}
	if done := wait(result.RequestID); done.Status != "completed" || a.current().repo.Endpoint.Host != "host-a" || a.current().unavailable.Present() {
		t.Fatal(done, s)
	}
}

func TestSSHProbeDoesNotSaveEndpointAndDismissalCancels(t *testing.T) {
	a, _, wait := appSSHFixture(t)
	result := a.ExecuteUICommand(a.pageCommandRequest("repo.ssh.probe", `{"host":"host-a"}`))
	if done := wait(result.RequestID); done.Status != "completed" || testedServer(a) == nil || len(a.prefs.SSHProfiles) != 0 {
		t.Fatal(done)
	}
	showSSH(a, true)
	result = a.ExecuteUICommand(a.pageCommandRequest("repo.ssh.probe", `{"host":"host-a"}`))
	showSSH(a, false)
	if done := wait(result.RequestID); done.Status != "canceled" || testedServer(a) != nil {
		t.Fatal(done)
	}
}

func TestSSHRefreshFailurePreservesReadingAndRetry(t *testing.T) {
	a, repo, wait := appSSHFixture(t)
	opened := a.ExecuteUICommand(a.pageCommandRequest("repo.ssh.open", string(cmdexec.EncodeArgs(sourceExample{Host: "host-a", Path: repo}))))
	if done := wait(opened.RequestID); done.Status != "completed" {
		t.Fatal(done)
	}
	s := a.current()
	p := s.current()
	if p.CommitID() == "" || p.CurrentPath() == "" {
		t.Fatal("fixture not loaded")
	}
	selected, file := p.CommitID(), p.CurrentPath()
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted draft"))
	ssh, err := exec.LookPath("ssh")
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(ssh)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(ssh, []byte("#!/bin/sh\necho 'simulated connection lost' >&2\nexit 255\n"), 0700); err != nil {
		t.Fatal(err)
	}
	failed := a.ExecuteUICommand(a.pageCommandRequest("page.refresh", "{}"))
	if done := wait(failed.RequestID); done.Status != "failed" {
		t.Fatal(done)
	}
	if p.CommitID() != selected || p.CurrentPath() != file || p.timeline.Draft().Text() != "unsubmitted draft" || p.timeline.Len() != 1 || p.sourceJob.Err == "" {
		t.Fatal("failure lost reading state")
	}
	if err = os.WriteFile(ssh, original, 0700); err != nil {
		t.Fatal(err)
	}
	retried := a.ExecuteUICommand(a.pageCommandRequest("page.refresh", "{}"))
	if done := wait(retried.RequestID); done.Status != "completed" {
		t.Fatal(done)
	}
	if s.current() != p || p.CommitID() != selected || p.CurrentPath() != file || p.timeline.Draft().Text() != "unsubmitted draft" || a.sessions.Len() != 1 {
		t.Fatal("retry lost reading state or applied draft")
	}
}
