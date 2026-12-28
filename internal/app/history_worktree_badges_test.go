package app

import (
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"xggit/internal/feature/discussion"

	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"

	"github.com/egoist/mygo/ui"
)

func TestHistoryWorktreeBadgesUseClickedPathAcrossRefresh(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	s := a.current()
	main := p.repo.Path
	s.workPages = map[string]*page{main: p}
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", main, "-c", "core.hooksPath=/dev/null"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	parent := t.TempDir()
	addWorktree := func(name string) string {
		t.Helper()
		path := filepath.Join(parent, name)
		git("worktree", "add", "--detach", path, p.repo.Head)
		path, err := filepath.EvalSymlinks(path)
		if err != nil {
			t.Fatal(err)
		}
		return path
	}
	alpha, beta := addWorktree("alpha"), addWorktree("beta")
	git("branch", "badge-topic")
	readRun(t, a, wait, "page.refresh", cmdexec.Empty{})
	readRun(t, a, wait, "history.scope", historyMenuInput{Mode: "only", Target: "refs/heads/" + p.repo.Branch})
	readRun(t, a, wait, "history.scope", refExample{Mode: "include", Target: "refs/heads/badge-topic", Enabled: cmdexec.Bool(true)})
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted history input"))
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: "thread:commit:" + p.CommitID()})
	draft, _, err := discussion.DraftRequest(a.collaboration.store.Snapshot(), a.collaborationSpace(s), p.ID(), p.notes.Editing())
	if err != nil {
		t.Fatal(err)
	}
	draft.Body = "unsubmitted comment"
	collabRun(t, a, p, "collaboration.draft", draft)

	tt := ui.NewTester(func(c *ui.Context) {
		a.bindClipboard(c)
		a.historyView(c, s, s.current())
	}, 1380, 680)
	click := func(label string) {
		t.Helper()
		tt.Frame()
		if err := tt.Click(label); err != nil {
			t.Fatal(err, tt.Texts())
		}
	}
	copyPath := func(label, path string) {
		t.Helper()
		click(label)
		if err := tt.ChooseMenuItem("复制工作区路径"); err != nil {
			t.Fatal(err, tt.Menu())
		}
		if tt.Clipboard() != path {
			t.Fatalf("%s copied %q, want %q", label, tt.Clipboard(), path)
		}
	}
	switchTo := func(label, path string) {
		t.Helper()
		click(label)
		roots := a.commands.Len()
		if err := tt.ChooseMenuItem("切换到此工作区"); err != nil {
			t.Fatal(err, tt.Menu())
		}
		if a.commands.Len() != roots+1 {
			t.Fatalf("%s did not submit one command", label)
		}
		result := wait(mustUICommandResult(t, a, a.commands.RequestID(roots)))
		if result.CommandID != "worktree.activate" || result.Status != "completed" || s.repo.Path != path || s.current().repo.Path != path {
			t.Fatalf("%s: command=%s status=%s error=%+v active=%s page=%s want=%s", label, result.CommandID, result.Status, result.Error, s.repo.Path, s.current().repo.Path, path)
		}
	}
	tt.Frame()
	before := capturePage(p)
	drafts := a.collaboration.store.Snapshot().Drafts
	mainLabel := "WT: " + filepath.Base(main)
	for _, refreshed := range []bool{false, true} {
		if refreshed {
			readRun(t, a, wait, "page.refresh", cmdexec.Empty{})
		}
		copyPath("HEAD", main)
		copyPath("WT: alpha", alpha)
		copyPath("WT: beta", beta)
		switchTo("WT: alpha", alpha)
		switchTo(mainLabel, main)
		switchTo("WT: beta", beta)
		switchTo(mainLabel, main)
		after := capturePage(p)
		if s.current() != p || after.SearchText != before.SearchText || !reflect.DeepEqual(after.Included, before.Included) ||
			after.TopCommit != before.TopCommit || after.Commit != before.Commit || after.CurrentPath != before.CurrentPath ||
			!reflect.DeepEqual(a.collaboration.store.Snapshot().Drafts, drafts) {
			t.Fatalf("round trip after refresh=%t: page retained=%t search=%q -> %q scope=%v -> %v top=%q -> %q selection=%q -> %q file=%q -> %q drafts retained=%t",
				refreshed, s.current() == p, before.SearchText, after.SearchText, before.Included, after.Included,
				before.TopCommit, after.TopCommit, before.Commit, after.Commit, before.CurrentPath, after.CurrentPath,
				reflect.DeepEqual(a.collaboration.store.Snapshot().Drafts, drafts))
		}
	}
}
