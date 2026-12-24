package app

import (
	"github.com/egoist/mygo/ui"
	"slices"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"
)

func TestTrailingClearOnlyClearsItsFieldAndDisappears(t *testing.T) {
	for _, locale := range []string{"zh-Hans", "en"} {
		a, _, p := operationFixture(t)
		p.draft = p.draft.WithKind("版本代码") // Clearing this draft must never execute a search.
		p.query.Text, p.draft = "applied query", p.draft.WithText("needle")
		p.query.Path, p.query.Since = "src", "2026-01-01"
		tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, a.current(), p) }, 1000, 100)
		tt.SetLocale(locale)
		label := localize(locale, "清除历史搜索")
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		if p.draft.Text() != "" || p.query.Text != "applied query" || p.query.Path != "src" || p.query.Since != "2026-01-01" || p.primaryJob.Busy || len(a.commands.order) != 1 {
			t.Fatal("clear bypassed intent or touched applied filters")
		}
		r, _ := a.UICommandResult(a.commands.order[0])
		if r.CommandID != "search.input" || r.Status != "completed" || len(r.Receipts) == 0 {
			t.Fatal("clear lacks actual input receipt", r.Status, r.Error)
		}
		if tt.HasText(label) {
			t.Fatal("empty input retained clear action")
		}

	}
}
func TestFileQuickClearCancelsSearchAndRestoresTreeExpansion(t *testing.T) {
	p := directoryFixture()
	p.fileOptions = p.fileOptions.WithFilter("needle")
	d := p.directory.copy()
	d.fullLoaded = true
	d.full = []gitread.File{{Path: "src/needle.go", Mode: "100644"}}
	p.fileOptions = p.fileOptions.WithWhole(true)
	p.publishDirectory(d)
	canceled := false
	p.directoryLoading = "*"
	p.treeJob = cmdexec.Slot{Busy: true, Cancel: func() { canceled = true }}
	a := &App{prefs: defaults(), sessions: workspacenav.Of(&session{repo: p.repo, pages: workspacenav.Of(p)})}
	tt := ui.NewTester(func(c *ui.Context) { a.filesView(c, p) }, 300, 400)
	if err := tt.Click("清除文件过滤"); err != nil {
		t.Fatal(err)
	}
	if p.fileOptions.Filter() != "" || p.fileOptions.Whole() || p.fileOptions.Flat() || !canceled || p.directoryLoading != "" {
		t.Fatal("clear did not restore directory mode")
	}
	if p.openDirs.Has("src") {
		t.Fatal("temporary filter expansion leaked")
	}
	if len(p.roots) != 3 {
		t.Fatal("loaded roots not restored", p.roots)
	}
}
func TestCurrentWorktreeUsesCheckAndHEADKeepsText(t *testing.T) {
	s := &session{repo: &gitread.Repo{Path: "/repo", Common: "/repo/.git", Branch: "main"}, refs: []gitread.Ref{{Name: "refs/heads/main", Kind: "branch"}}, worktrees: []gitread.Worktree{{Path: "/repo"}}}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	s.current().sidebar = s.current().sidebar.WithCollapsed(map[string]bool{})
	a := &App{prefs: defaults(), sessions: workspacenav.Of(s)}
	tt := ui.NewTester(func(c *ui.Context) { a.sidebar(c, s) }, 400, 700)

	if slices.Contains(tt.Texts(), "当前") {
		t.Fatal("current worktree is still rendered as text")
	}
	if _, ok := tt.Find("当前工作区"); !ok {
		t.Fatal("check lost accessible identity")
	}
	if rect, ok := tt.Find("当前工作区"); !ok || markerInkColors(tt, rect) < 2 {
		t.Fatal("missing current worktree check")
	}
	if !tt.HasText("HEAD") {
		t.Fatal("branch HEAD marker was changed")
	}
}
