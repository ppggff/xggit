package app

import (
	"context"
	"encoding/json"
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

	"github.com/egoist/mygo/ui"
)

func readingFixture(t *testing.T, objectFormat ...string) (*App, *page, func(cmdexec.Result) cmdexec.Result) {
	t.Helper()
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(args, err, string(out))
		}
	}
	initArgs := []string{"init"}
	if len(objectFormat) > 0 {
		initArgs = append(initArgs, "--object-format="+objectFormat[0])
	}
	git(initArgs...)
	git("config", "user.name", "Reading Fixture")
	git("config", "user.email", "reading@example.test")
	os.MkdirAll(filepath.Join(dir, "deep/nested"), 0700)
	for name, body := range map[string]string{"README.md": "# First\n", "other.txt": "old\n", "deep/nested/你好 file.go": "package main\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("deep", filepath.Join(dir, "linked")); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-m", "First")
	os.WriteFile(filepath.Join(dir, "README.md"), []byte("# Second\n\nhello\n"), 0600)
	os.WriteFile(filepath.Join(dir, "other.txt"), []byte("new\n"), 0600)
	git("commit", "-am", "Second")
	return openReadingFixture(t, dir)
}

func openReadingFixture(t *testing.T, dir string) (*App, *page, func(cmdexec.Result) cmdexec.Result) {
	t.Helper()
	r, err := gitread.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	queue := make(chan func(), 100)
	a := &App{prefs: defaults(), actions: operation.New(), uiPost: func(fn func()) { queue <- fn }}
	p := newPage(r, "history", "history")
	s := &session{commandEpoch: historyCommandIdentity.Add(1), repo: r, pages: workspacenav.Of(p)}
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
	t.Cleanup(func() { s.stop(); a.openJob.Stop() })
	a.refreshTheme()
	wait := func(result cmdexec.Result) cmdexec.Result {
		t.Helper()
		deadline := time.After(10 * time.Second)
		for result.Status == "accepted" {
			select {
			case fn := <-queue:
				fn()
			case <-deadline:
				t.Fatal("command timeout", result)
			}
			result, _ = a.UICommandResult(result.RequestID)
		}
		return result
	}
	got := wait(a.ExecuteUICommand(a.pageCommandRequest("history.search", string(cmdexec.EncodeArgs(cmdexec.Args{Page: p.id, Query: cmdexec.Text("Second"), Kind: "message"})))))
	if got.Status != "completed" {
		t.Fatal(got)
	}
	return a, p, wait
}
func readRun(t *testing.T, a *App, wait func(cmdexec.Result) cmdexec.Result, id string, args cmdexec.Args) cmdexec.Result {
	if d, ok := findCommand(id); ok && args.Page == "" && commandNeedsPage(d, args) {
		args.Page = a.current().current().id
	}
	t.Helper()
	if id == "favorite.set" || id == "favorite.move" {
		ensureUndoStorage(t, a)
	}
	r := wait(a.ExecuteUICommand(a.pageCommandRequest(id, string(cmdexec.EncodeArgs(args)))))
	if r.Status != "completed" {
		t.Fatalf("%s: %+v error=%+v", id, r, r.Error)
	}
	return r
}
func TestReadingCommandsRealGitModesStrictPathsAndFailure(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "layout.detail", cmdexec.Args{Expanded: cmdexec.Bool(true)})
	if layout := a.UIState().Layout; layout.SidebarVisible || !layout.SidebarPreferredVisible || a.prefs.SidebarHidden {
		t.Fatal("maximizing must only mask the global sidebar", layout)
	}
	if !p.info.Focused() || p.info.Hidden() {
		t.Fatal("zoom")
	}
	saved := capturePage(p)
	data, _ := json.Marshal(saved)
	var decoded savedPage
	json.Unmarshal(data, &decoded)
	restored := newPage(p.repo, "history", "history")
	applyPageInputs(restored, decoded)
	if !restored.info.Focused() {
		t.Fatal("zoom not restored")
	}
	restored.info = restored.info.WithFocused(false)
	applyRestoredPageInputs(restored, decoded)
	if restored.info.Focused() {
		t.Fatal("late restore replaced user zoom")
	}
	readRun(t, a, wait, "file.select", cmdexec.Args{Path: "other.txt"})
	readRun(t, a, wait, "file.view", cmdexec.Args{Mode: "source"})
	if !p.info.Focused() || a.UIState().Layout.SidebarVisible {
		t.Fatal("switching files lost the maximized layout")
	}
	if p.currentPath != "other.txt" || p.fileBody.Text() != "new\n" || p.preview != 1 {
		t.Fatal("file selection/source")
	}
	before := a.UIState().Token
	bad := a.ExecuteUICommand(a.pageCommandRequest("file.view", `{"mode":"preview"}`))
	if bad.Status != "rejected" || p.preview != 1 || a.UIState().Token != before {
		t.Fatal("invalid view mutated model", bad)
	}
	readRun(t, a, wait, "file.select", cmdexec.Args{Path: "README.md"})
	readRun(t, a, wait, "file.view", cmdexec.Args{Mode: "preview"})
	if p.preview != 2 {
		t.Fatal("markdown preview")
	}
	readRun(t, a, wait, "detail.mode", cmdexec.Args{Mode: "tree"})
	if p.mode != 1 || p.currentPath != "README.md" || p.files.Directory() == nil {
		t.Fatal("tree mode did not retain path")
	}
	if _, ok := p.files.Directory().Folders()["deep"]; ok {
		t.Fatal("fixture is not lazy")
	}
	p.files = p.files.WithOptions(p.files.Options().WithFilter("README"))
	p.files = p.files.Arranged(p.mode == 1, true)
	readRun(t, a, wait, "file.select", cmdexec.Args{Path: "deep/nested/你好 file.go"})
	if p.currentPath != "deep/nested/你好 file.go" || p.fileBody.Text() != "package main\n" || p.files.Options().Filter() != "README" {
		t.Fatal("deep path/filter", p.currentPath)
	}
	for _, name := range []string{"deep/missing.go", "deep", "linked/no.go"} {
		oldFile, oldCode, oldModel := p.currentPath, p.fileBody.Model(), p.files.Directory()
		r := wait(a.ExecuteUICommand(a.pageCommandRequest("file.select", string(cmdexec.EncodeArgs(cmdexec.Args{Path: name})))))
		if r.Status != "failed" || p.currentPath != oldFile || p.fileBody.Model() != oldCode || p.files.Directory() != oldModel {
			t.Fatalf("invalid %s replaced prior content: %+v", name, r)
		}
	}
	// The previous content stays readable under the error, rather than becoming blank.
	p.preview = 1
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.fileView(c, a.current(), p) }, 700, 400)
	tt.Frame()
	if a.keyboardUI == nil || !a.keyboardUI.HasBinding(pageFocusKey(p, "code")) {
		t.Fatal("prior content hidden")
	}
	for _, name := range []string{"../other.txt", "/other.txt", "deep/../other.txt", "deep//file.go", "deep/", "\x00"} {
		old := p.fileJob.Seq
		r := a.ExecuteUICommand(a.pageCommandRequest("file.select", string(cmdexec.EncodeArgs(cmdexec.Args{Path: name}))))
		if r.Status != "rejected" || p.fileJob.Seq != old {
			t.Fatal("unsafe path started read", name, r)
		}
	}
	readRun(t, a, wait, "layout.detail", cmdexec.Args{Expanded: cmdexec.Bool(false)})
	if p.info.Focused() {
		t.Fatal("return history")
	}
}
func TestReadingFileViewButtonsUseCommandAndRestore(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "file.select", cmdexec.Args{Path: "README.md"})
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.fileView(c, a.current(), p) }, 1000, 500)
	tt.Frame()
	if err := tt.Click("源码"); err != nil {
		t.Fatal(err)
	}
	if p.preview != 1 {
		t.Fatal("source segment did not dispatch")
	}
	latest, _ := a.UICommandResult(a.commands.order[len(a.commands.order)-1])
	if latest.CommandID != "file.view" {
		t.Fatal("button bypassed command")
	}
	if err := tt.Click("预览"); err != nil {
		t.Fatal(err)
	}
	saved := capturePage(p)
	p.preview = 0
	p.detail.next.reading = &saved
	restoreReadingPreview(p)
	if p.preview != 2 {
		t.Fatal("preview not restored")
	}
	state := a.UIState().Repositories[0].Pages[0]
	if len(state.AvailableFileViews) != 3 || state.FileMode != "preview" {
		t.Fatal("view capabilities missing")
	}
	state.AvailableFileViews[0] = "bad"
	if a.UIState().Repositories[0].Pages[0].AvailableFileViews[0] == "bad" {
		t.Fatal("view list aliases model")
	}
}
func TestReadingLatestSelectionWinsAndUnavailablePages(t *testing.T) {
	a, p, wait := readingFixture(t)
	first := a.ExecuteUICommand(a.pageCommandRequest("file.select", `{"path":"other.txt"}`))
	second := a.ExecuteUICommand(a.pageCommandRequest("file.select", `{"path":"README.md"}`))
	if got := wait(second); got.Status != "completed" {
		t.Fatal(got)
	}
	if p.currentPath != "README.md" {
		t.Fatal("late read replaced target")
	}
	old, _ := a.UICommandResult(first.RequestID)
	if old.Status != "canceled" {
		t.Fatal("superseded command not canceled", old)
	}
	p.kind = "blame"
	for _, id := range []string{"layout.detail", "detail.mode", "file.view", "file.select"} {
		d, _ := findCommand(id)
		if a.commandDisabled(d) == "" {
			t.Fatal("unsupported page enabled", id)
		}
	}
	p.kind = "working"
	d, _ := findCommand("detail.mode")
	if !strings.Contains(a.commandDisabled(d), "工作区") {
		t.Fatal("working tree mode offered")
	}
}

func TestReadingMissingBlobPreservesPreviousFileAndRejectsRestorePending(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "detail.mode", cmdexec.Args{Mode: "tree"})
	cmd := exec.Command("git", "-C", p.repo.Path, "rev-parse", "HEAD:deep/nested/你好 file.go")
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	oid := strings.TrimSpace(string(out))
	if len(oid) != 40 {
		t.Fatal(oid)
	}
	if err = os.Remove(filepath.Join(p.repo.Path, ".git", "objects", oid[:2], oid[2:])); err != nil {
		t.Fatal(err)
	}
	oldPath, oldCode, oldModel := p.currentPath, p.fileBody.Model(), p.files.Directory()
	result := wait(a.ExecuteUICommand(a.pageCommandRequest("file.select", `{"path":"deep/nested/你好 file.go"}`)))
	if result.Status != "failed" || p.currentPath != oldPath || p.fileBody.Model() != oldCode || p.files.Directory() != oldModel {
		t.Fatal("missing object replaced prior content", result)
	}
	p.awaitList(&savedPage{Mode: 0})
	for _, id := range []string{"layout.detail", "detail.mode", "file.view", "file.select"} {
		d, _ := findCommand(id)
		if a.commandDisabled(d) == "" {
			t.Fatal("restoring detail accepts mutating reading command", id)
		}
	}
	p.primary.clear()
	p.primaryJob.Busy = true
	d, _ := findCommand("detail.mode")
	if a.commandDisabled(d) == "" {
		t.Fatal("history reload can overwrite mode command")
	}
	p.primaryJob.Busy = false
}

func TestFileHistoryAndBlameUseDisplayedRevision(t *testing.T) {
	a, source, wait := readingFixture(t)
	s := a.current()
	const name = "README.md"
	base := source.repo.Head
	creationGit(t, source.repo.Path, "rm", "--", name)
	creationGit(t, source.repo.Path, "commit", "-m", "Remove readme")
	cmd := exec.Command("git", "-C", source.repo.Path, "rev-parse", "HEAD")
	raw, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	deletion := strings.TrimSpace(string(raw))
	creationGit(t, source.repo.Path, "commit", "--allow-empty", "-m", "Later commit")
	source.file = gitread.File{Path: name, Status: "D"}
	source.currentPath = name
	source.Comparison = gitread.Comparison{Old: base, New: deletion}
	readRun(t, a, wait, "file.history", cmdexec.Args{})
	history := s.current()
	if len(history.timeline.Query().Tips) != 1 || history.timeline.Query().Tips[0] != deletion || history.timeline.Len() < 2 || history.timeline.ID(0) != deletion {
		t.Fatal("file history skipped the deleting commit", history.timeline.Query().Tips, history.timeline.Commits())
	}
	// Updating the selected file revision must not move the history anchor.
	readRun(t, a, wait, "history.select", cmdexec.Args{Page: history.id, Mode: "replace", Commits: []string{base}})
	readRun(t, a, wait, "page.refresh", cmdexec.Args{})
	if len(history.timeline.Query().Tips) != 1 || history.timeline.Query().Tips[0] != deletion || history.timeline.Len() == 0 || history.timeline.ID(0) != deletion {
		t.Fatal("selection or refresh moved file history's starting commit", history.timeline.Query().Tips)
	}
	// Both tabs can display base, but their history starts at different commits.
	openHistory := func(rev string) *page {
		t.Helper()
		readRun(t, a, wait, "page.activate", cmdexec.Args{Page: source.id})
		readRun(t, a, wait, "file.history", cmdexec.Args{Revision: rev, Path: name})
		return s.current()
	}
	earlier := openHistory(base)
	if earlier == history || len(earlier.timeline.Query().Tips) != 1 || earlier.timeline.Query().Tips[0] != base {
		t.Fatal("file histories with different starting commits shared a tab")
	}
	if openHistory(deletion) != history || history.commit.OID != base || openHistory(base) != earlier || s.pages.Len() != 3 {
		t.Fatal("reopening by starting commit lost the original tab or selection")
	}
	readRun(t, a, wait, "page.activate", cmdexec.Args{Page: source.id})
	readRun(t, a, wait, "file.blame", cmdexec.Args{})
	blame := s.current()
	if blame.sourceRev != base || len(blame.blame.Lines()) == 0 {
		t.Fatal("Blame did not use the last version containing the deleted file", blame.sourceRev, blame.blame.Lines())
	}
}
