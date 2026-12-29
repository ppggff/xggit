package app

import (
	"context"
	"os"
	"testing"
	"time"
	"xggit/internal/feature/navigator"

	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/operation"
	"xggit/internal/workspacenav"
)

// Opt-in read-only command integration; normal tests never initiate SSH.
func TestRecentPagesRealSSH(t *testing.T) {
	host, repoPath := os.Getenv("XGGIT_RECENT_SSH_HOST"), os.Getenv("XGGIT_RECENT_SSH_REPO")
	if host == "" || repoPath == "" {
		t.Skip("set XGGIT_RECENT_SSH_HOST/REPO for an owned fixture")
	}
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	transport, err := gitread.NewSSHTransport()
	if err != nil {
		t.Fatal(err)
	}
	defer transport.Close()
	cfg, err := transport.Bind(gitread.SSHConfig{Host: host, Adapter: "ssh-native"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	ctx = gitread.WithSSH(ctx, cfg)
	r, err := gitread.Open(ctx, cfg.Location(repoPath))
	if err != nil {
		t.Fatal(err)
	}
	refs, err := r.Refs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	queue := make(chan func(), 100)
	a := &App{prefs: defaults(), actions: operation.New(), sshTransport: transport, uiPost: func(fn func()) { queue <- fn }}
	p := newPage(r, "history", "history")
	s := &session{repo: r, refs: refs, pages: workspacenav.Of(p)}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	s.current().timeline = s.current().timeline.WithIncluded(map[string]bool{})
	s.current().timeline = s.current().timeline.WithHidden(map[string]bool{})
	a.sessions = workspacenav.Of(s)
	t.Cleanup(func() {
		s.stop()
		a.openJob.Stop()
		if a.bindingFactory != nil {
			a.bindingFactory.Close()
		}
	})
	a.refreshTheme()
	wait := func(v cmdexec.Result) cmdexec.Result {
		t.Helper()
		deadline := time.After(60 * time.Second)
		for v.Status == "accepted" {
			select {
			case fn := <-queue:
				fn()
			case <-deadline:
				t.Fatal("SSH command did not finish", v.CommandID)
			}
			v, _ = a.UICommandResult(v.RequestID)
		}
		return v
	}
	readRun(t, a, wait, "history.search", historyMenuInput{Query: cmdexec.Text(""), Kind: "commit"})
	for _, kind := range []string{"file", "blame"} {
		command := "file.history"
		if kind == "blame" {
			command = "file.blame"
		}
		readRun(t, a, wait, command, tabExample{Revision: r.Head, Path: "README.md"})
		v := rememberRecentPage(t, a, s.current())
		closePageForTest(t, a, s)
		readRun(t, a, wait, "navigation.recent.open", navigatorInput{Target: navigator.RecordID(v)})
		opened := s.current()
		if string(opened.Kind()) != kind || opened.repo.Identity() != r.Identity() || opened.repo.Path != r.Path || pageIdentityFor(opened).Key != r.Head || opened.timeline.Query().Path != "README.md" {
			t.Fatal("SSH reopened another source, worktree or revision")
		}
		if kind == "file" && opened.timeline.Len() == 0 || kind == "blame" && len(opened.blame.Lines()) == 0 {
			t.Fatal("SSH primary data missing")
		}
		t.Logf("reopened %s @ %s via %s", kind, r.Head, cfg.EffectiveAdapter())
		closePageForTest(t, a, s)
	}
	latest, err := gitread.Open(ctx, r.Location())
	if err != nil || latest.Head != r.Head {
		t.Fatal("fixture HEAD changed during read acceptance", err)
	}
}
