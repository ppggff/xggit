package app

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"
)

// Opt-in fixture preparation, not a native acceptance assertion.
func TestWriteUpgradeAcceptanceFixture(t *testing.T) {
	root := os.Getenv("XGGIT_UPDATE_QA_ROOT")
	if root == "" {
		t.Skip("requires an explicit disposable QA root")
	}
	root, err := filepath.Abs(root)
	if err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(root, "repo")
	state := filepath.Join(root, "state")
	if err := os.Mkdir(repo, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(state, "workspace"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XGGIT_STATE_DIR", state)
	git := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=Upgrade QA", "-c", "user.email=qa@example.test", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(args, err, string(out))
		}
	}
	git("init", "-q")
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("# Upgrade QA\n"), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-qm", "BASE fixture")
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("# Upgrade QA\n\nSecond\n"), 0600); err != nil {
		t.Fatal(err)
	}
	git("commit", "-qam", "second fixture")
	r, err := gitread.Open(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	a := &App{prefs: defaults(), resume: &workspaceRuntime{}}
	a.prefs.Theme = "accent-light"
	a.prefs.Language = "zh-Hans"
	p := newPage(r, "history", "history")
	p.timeline = p.timeline.WithQuery(gitread.Query{Text: "BASE", Kind: "提交信息", Limit: 200})
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("UNSUBMITTED upgrade 草稿").WithKind("提交信息"))
	s := &session{repo: r, pages: workspacenav.Of(p)}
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
	openUpdates(a, true)
	data, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, "workspace/session.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	data, err = json.MarshalIndent(a.prefs, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(prefPath(), data, 0600); err != nil {
		t.Fatal(err)
	}
	t.Logf("fixture root=%s; applied=BASE; draft=UNSUBMITTED upgrade 草稿", root)
}
