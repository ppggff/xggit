package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/detail"
	"xggit/internal/feature/files"
	"xggit/internal/gitread"
	"xggit/internal/preferences"

	"github.com/egoist/mygo/ui"
)

func TestWorkspacePolishPathHints(t *testing.T) {
	paths := []gitread.File{{Path: "internal/project/local/renderer/nav.go"}, {Path: "internal/project/shared/renderer/nav.go"}, {Path: "nav.go"}, {Path: "main.go"}}
	hints := files.State{}.WithFiles(paths, false)
	for i, want := range []string{"local/renderer/nav.go", "shared/renderer/nav.go", "./nav.go", ""} {
		if got := hints.Hint(paths[i].Path); got != want {
			t.Fatal(i, got, want)
		}
	}
}

func TestWorkspacePolishCountsAndActions(t *testing.T) {
	a, p, wait := readingFixture(t)
	s := a.current()
	run := func(id string, args cmdexec.Payload) { t.Helper(); readRun(t, a, wait, id, args) }
	run("workspace.open", cmdexec.Empty{})
	tt := ui.NewTester(func(c *ui.Context) { a.detailView(c, s, s.current()) }, 820, 450)
	settleKeyboard(tt)
	if !tt.HasText("工作区干净") {
		t.Fatal(tt.Texts())
	}
	run("page.activate", cmdexec.Address{Page: p.ID()})
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(p.repo.Path, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("other.txt", "stage\n")
	creationGit(t, p.repo.Path, "add", "other.txt")
	write("other.txt", "unstaged\n")
	write("new.go", "package main\n")
	run("workspace.open", cmdexec.Empty{})
	run("comparison.configure", compareExample{Scope: "conflicts"})
	working := s.current()
	counts := a.UIState().Repositories[0].Pages[s.pages.Index()].WorkingCounts
	for scope, want := range map[string]int{"all": 2, "staged": 1, "unstaged": 1, "untracked": 1, "conflicts": 0} {
		if n, ok := counts[scope]; !ok || n != want {
			t.Fatal(scope, counts)
		}
	}
	counts["all"] = 900
	if working.visibleWorkingCounts()["all"] != 2 {
		t.Fatal("mutable counts escaped")
	}
	click := func(label, cmd string) {
		t.Helper()
		settleKeyboard(tt)
		if err := tt.Click(label); err != nil {
			t.Fatal(err, tt.Texts())
		}
		r := wait(mustUICommandResult(t, a, a.commands.LatestID()))
		if r.Status != "completed" || r.CommandID != cmd {
			t.Fatal(label, r.CommandID, r.Status, r.Error, a.error)
		}
	}
	click("查看全部 2 个文件", "comparison.configure")
	if working.Scope() != "all" || working.files.Len() != 2 {
		t.Fatal(working.Scope())
	}
	run("files.filter", filesExample{Query: cmdexec.Text("missing-a-file")})
	tt = ui.NewTester(func(c *ui.Context) { a.fileView(c, s, working) }, 510, 350)
	click("清除文件过滤", "files.filter")
	if working.files.Options().Filter() != "" {
		t.Fatal(working.files.Options().Filter())
	}
	// Cancel the staged change in the working tree. The combined count is
	// the actual HEAD diff plus the new file, not the union of both lists.
	write("other.txt", "new\n")
	run("page.refresh", cmdexec.Empty{})
	if working.visibleWorkingCounts()["all"] != 1 {
		t.Fatal(working.visibleWorkingCounts())
	}
	if capturePage(working).Scope != "all" {
		t.Fatal("scope lost")
	}
}

func TestWorkspacePolishMetadata(t *testing.T) {
	a, p, wait := readingFixture(t)
	root := p.repo.Path
	git := func(args ...string) { t.Helper(); creationGit(t, root, args...) }
	git("mv", "other.txt", "renamed.txt")
	git("update-index", "--chmod=+x", "README.md")
	for name, data := range map[string]string{"empty.txt": "", "binary.bin": "a\x00b"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		git("add", name)
	}
	git("commit", "-qm", "metadata")
	refreshHistoryLoadFixture(t, a, p)
	run := func(id string, args cmdexec.Payload) { t.Helper(); readRun(t, a, wait, id, args) }
	run("history.search", historyMenuInput{Kind: "message", Query: cmdexec.Text("")})
	run("history.select", historyChoiceInput{Mode: "replace", Commits: []string{p.repo.Head}})
	// Project every selection. Rendering just the final entry in a map
	// leaves the rename and empty-content notices up to iteration order.
	var body fileBodyFrame
	reader := ui.NewTester(func(c *ui.Context) {
		var err error
		body, err = a.projectFileBodySurface(c, a.current(), p)
		if err != nil {
			t.Fatal(err)
		}
	}, 820, 430)
	for name, want := range map[string]string{"empty.txt": "新增空文件 · 0 字节", "binary.bin": "二进制文件 · 无文本差异预览", "README.md": "文件模式 · 100644 → 100755", "renamed.txt": "文件重命名 · 内容未变"} {
		run("file.select", fileSelectionInput{Path: name})
		if p.info.Notice() != want {
			t.Errorf("%s: %q", name, p.info.Notice())
		}
		reader.Frame()
		surface := body.model.Surface()
		if name == "renamed.txt" {
			want = "other.txt → renamed.txt · " + want
		}
		if surface.Path != name || surface.Message != want {
			t.Errorf("%s: displayed %q for %q, want %q", name, surface.Message, surface.Path, want)
		}
		if (name == "empty.txt" || name == "binary.bin") && (!surface.HideContent || len(surface.Views) != 0 || surface.Markdown || surface.TOC) {
			t.Errorf("%s: preview controls remain visible", name)
		}
	}
	run("layout.panel", panelExample{Panel: "commit-info", Visible: cmdexec.Bool(true)})
	tt := ui.NewTester(func(c *ui.Context) { a.detailView(c, a.current(), p) }, 820, 430)
	settleKeyboard(tt)
	id := p.ParentAt(0)
	if err := tt.RightClick("父提交 " + id); err != nil {
		t.Fatal(err, tt.Texts())
	}
	if err := tt.ChooseMenuItem("复制完整 hash"); err != nil || tt.Clipboard() != id {
		t.Fatal(err, tt.Clipboard(), a.error)
	}
	if p.CommitID() != p.repo.Head {
		t.Fatal("copy navigated")
	}
	if err := tt.RightClick("提交者"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("复制邮箱"); err != nil || tt.Clipboard() != p.Commit().Identity().CommitterEmail {
		t.Fatal(err, tt.Clipboard())
	}
	ids := []string{"aabbccddeeff1", "aabbccddeeff2"}
	if detail.ParentID(ids[0], ids, preferences.HashLength(a.prefs.HashLength)) == detail.ParentID(ids[1], ids, preferences.HashLength(a.prefs.HashLength)) {
		t.Fatal("ambiguous short ids")
	}
}

func TestWorkspacePolishConflictSides(t *testing.T) {
	a, p, wait := readingFixture(t)
	root := p.repo.Path
	main := strings.TrimPrefix(p.repo.Branch, "refs/heads/")
	git := func(args ...string) { t.Helper(); creationGit(t, root, args...) }
	commit := func(body string) {
		if err := os.WriteFile(filepath.Join(root, "other.txt"), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		git("commit", "-qam", body)
	}
	git("checkout", "-qb", "theirs")
	commit("from branch")
	git("checkout", "-q", main)
	commit("from main")
	if out, err := exec.Command("git", "-C", root, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "merge", "--no-ff", "-m", "conflict", "theirs").CombinedOutput(); err == nil || !strings.Contains(string(out), "other.txt") {
		t.Fatal(err, string(out))
	}
	refreshHistoryLoadFixture(t, a, p)
	readRun(t, a, wait, "workspace.open", cmdexec.Empty{})
	readRun(t, a, wait, "comparison.configure", compareExample{Scope: "conflicts"})
	s := a.current()
	tt := ui.NewTester(func(c *ui.Context) { a.fileView(c, s, s.current()) }, 760, 350)
	for _, item := range []struct{ name, want string }{{"我方", "from main"}, {"对方", "from branch"}, {"共同基准", "new\n"}} {
		settleKeyboard(tt)
		if err := tt.Click(item.name); err != nil {
			t.Fatal(err, tt.Texts())
		}
		r := wait(mustUICommandResult(t, a, a.commands.LatestID()))
		if r.Status != "completed" || r.CommandID != "file.side" || string(s.current().fileBody.Raw()) != item.want {
			t.Fatal(r.CommandID, r.Status, r.Error, string(s.current().fileBody.Raw()))
		}
	}
	tt.SetSize(340, 320)
	settleKeyboard(tt)
	if err := tt.Click("版本 · 共同基准"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	if err := tt.ChooseMenuItem("工作区"); err != nil {
		t.Fatal(err)
	}
	r := wait(mustUICommandResult(t, a, a.commands.LatestID()))
	if r.CommandID != "file.side" || !strings.Contains(string(s.current().fileBody.Raw()), "<<<<<<<") {
		t.Fatal(r.CommandID, r.Status)
	}
}
