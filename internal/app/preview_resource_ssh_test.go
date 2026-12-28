package app

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/workspacenav"
)

func TestPreviewResourcesRealSSHFailureAndRepositoryCancellation(t *testing.T) {
	f, dir := ownedCatalogReadSSHFixture(t, "activate")
	owned := sshRecoveryShellQuote(dir)
	a, _, _ := operationFixture(t)
	cfg := gitread.SSHConfig{Host: f.Host, Git: dir + "/git", Adapter: "ssh-native"}
	binding, err := a.bindingForTask(gitread.Executor{SSH: cfg})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	r, err := gitread.Open(gitread.WithBinding(ctx, binding), cfg.Location(f.Repo))
	if err != nil {
		t.Fatal(err)
	}
	s := newRepositorySession(historyread.Repository{Repo: r})
	p := s.current()
	p.installPageState(p.WithPath("README.md").WithRevision(r.Head))
	p.fileBody = p.fileBody.WithRaw([]byte("# remote document"))
	setBodySourceFixture(p, textCode(p.CurrentPath(), p.fileBody.Raw()))
	a.sessions = workspacenav.Of(s)
	a.installMarkdownRead(p, r, p.SourceRevision(), p.CurrentPath(), binding)
	a.startPreviewResources()
	lifetime := p.previewResources
	t.Cleanup(func() {
		a.stopAllPreviewResources()
		waitPreviewClosed(t, lifetime)
		if a.bindingFactory != nil {
			a.bindingFactory.Close()
		}
	})
	count := a.commands.Len()
	// This is a real SSH blob read; the fixture README is text, so image
	// decoding fails without changing the accepted primary document.
	image, err := lifetime.Client().LoadImage("/README.md")
	if image != nil || err == nil || a.commands.Len() != count || p.fileBody.Text() != "# remote document" {
		t.Fatal("remote resource failure changed primary body or created a root", err)
	}
	f.remote(t, "printf slow > "+owned+"/mode")
	result := make(chan error, 1)
	go func() { _, err := lifetime.Client().LoadImage("/README.md"); result <- err }()
	var pids []string
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		pids = strings.Fields(f.remote(t, "cat "+owned+"/ready 2>/dev/null || :"))
		if len(pids) > 0 {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if len(pids) == 0 {
		t.Fatal("remote resource did not start")
	}
	closed := a.ExecuteUICommand(a.pageCommandRequest("repo.close", `{}`))
	if closed.Status != "completed" {
		t.Fatal(closed.Status, closed.Error)
	}
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatal("resource did not cancel", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("resource cancellation did not return")
	}
	waitPreviewClosed(t, lifetime)
	if a.sessions.Len() != 0 || a.commands.Len() != count+1 || lifetime.Client().Active() {
		t.Fatal("resource created a root or outlived repository")
	}
	for _, pid := range pids {
		if _, err := strconv.Atoi(pid); err != nil {
			t.Fatal("invalid owned PID")
		}
		if strings.TrimSpace(f.remote(t, "if /bin/kill -0 "+pid+" 2>/dev/null;then printf alive;fi")) != "" {
			t.Fatal("resource retained remote PID")
		}
	}
	t.Log("real SSH resource read/decode failure and repo.close cancellation release; only the explicit close creates a root; original Git fingerprint retained")
}
