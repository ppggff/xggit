package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/operation"
	"xggit/internal/workspacenav"
)

func TestUICommandsReadRealGitThroughUIQueueWithoutMouse(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	dir := t.TempDir()
	git := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(args, err, string(out))
		}
	}
	git("init")
	git("config", "user.name", "Command Fixture")
	git("config", "user.email", "commands@example.test")
	os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("first\n"), 0600)
	git("add", ".")
	git("commit", "-m", "First fixture")
	os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("first\nsecond\n"), 0600)
	git("commit", "-am", "Second fixture")
	repo, err := gitread.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	queue := make(chan func(), 100)
	a := &App{prefs: defaults(), actions: operation.New(), uiPost: func(fn func()) { queue <- fn }}
	p := newPage(repo, "history", "history")
	s := &session{repo: repo, pages: workspacenav.Of(p)}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	s.current().sidebar = s.current().sidebar.WithCollapsed(map[string]bool{})
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	s.current().timeline = s.current().timeline.WithIncluded(map[string]bool{})
	s.current().timeline = s.current().timeline.WithHidden(map[string]bool{})
	a.sessions = workspacenav.Of(s)
	wait := func(id string) cmdexec.Result {
		deadline := time.After(10 * time.Second)
		for {
			result, ok := a.UICommandResult(id)
			if !ok {
				t.Fatal("missing command result")
			}
			if result.Status != "accepted" {
				return result
			}
			select {
			case fn := <-queue:
				fn()
			case <-deadline:
				t.Fatal("command never finished", result)
			}
		}
	}
	result := a.ExecuteUICommand(a.pageCommandRequest("history.search", `{"query":"Second","kind":"message"}`))
	if result.Status != "accepted" {
		t.Fatal(result)
	}
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsent later draft"))
	finished := wait(result.RequestID)
	if finished.Status != "completed" || len(finished.Tasks) < 2 || p.timeline.Len() != 1 || strings.TrimSpace(p.timeline.Commits()[0].Message) != "Second fixture" {
		t.Fatal(finished, p.timeline.Len(), p.timeline.Commits())
	}
	if finished.CommittedToken == nil || finished.OriginContext.PageID != p.ID() {
		t.Fatal("real Git chain lost phase token or origin", finished)
	}
	for _, task := range finished.Tasks {
		if task.ExecutionID != result.RequestID || task.ExecutionTaskID == 0 || task.Binding == nil || task.Location != repo.Location() {
			t.Fatal("real Git task lost captured execution/binding", task)
		}
	}
	snapshot := a.UIState().Repositories[0].Pages[0]
	if snapshot.Applied.Text != "Second" || snapshot.Draft.Text != "unsent later draft" || snapshot.HistoryState != "loaded" || snapshot.FileState != "loaded" {
		t.Fatal(snapshot)
	}
	a.actions.SetEnabled(false)
	// Failure is observable through command status and the history job, rather
	// than treating an accepted request as a successful search.
	failed := a.ExecuteUICommand(a.pageCommandRequest("history.search", `{"query":"[","kind":"message","regexp":true}`))
	if got := wait(failed.RequestID); got.Status != "failed" {
		t.Fatal(got)
	}
	// Cancel before the UI queue applies a finished read. Its late callback must
	// neither apply data nor change the canceled command back to completed.
	before := p.CommitID()
	canceled := a.ExecuteUICommand(a.pageCommandRequest("page.refresh", "{}"))
	if canceled.Status != "accepted" {
		t.Fatal(canceled)
	}
	p.sourceJob.Stop()
	if got := wait(canceled.RequestID); got.Status != "canceled" {
		t.Fatal(got)
	}
	select {
	case fn := <-queue:
		fn()
	case <-time.After(5 * time.Second):
		t.Fatal("canceled job did not acknowledge")
	}
	if p.CommitID() != before {
		t.Fatal("late canceled refresh changed selection")
	}
}
