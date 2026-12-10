package app

import (
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSidebarLazyMenusTargetWorktreePathInRealGit(t *testing.T) {
	a, p, wait := readingFixture(t)
	s := a.current()
	main := p.repo.Path
	s.workPages = map[string]*page{main: p}
	add := func(name string) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), name)
		cmd := exec.Command("git", "-C", main, "-c", "core.hooksPath=/dev/null", "worktree", "add", "--detach", path, p.repo.Head)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(output))
		}
		path, err := filepath.EvalSymlinks(path)
		if err != nil {
			t.Fatal(err)
		}
		return path
	}
	alpha, beta := add("alpha"), add("beta")
	readRun(t, a, wait, "page.refresh", uiCommandArgs{})
	tt := ui.NewTester(func(c *ui.Context) {
		a.bindDiagnosticServices(c)
		a.sidebar(c, s)
	}, 300, 680)
	choose := func(row, item string) UICommandResult {
		t.Helper()
		tt.Frame()
		n := len(a.commands.order)
		if err := tt.RightClick(row); err != nil {
			t.Fatal(err)
		}
		if len(a.commands.order) != n {
			t.Fatal("opening the menu submitted a command")
		}
		if err := tt.ChooseMenuItem(item); err != nil {
			t.Fatal(err)
		}
		if len(a.commands.order) != n+1 {
			t.Fatal("expected exactly one command", a.error)
		}
		return wait(mustUICommandResult(t, a, a.commands.order[n]))
	}
	for _, entry := range []struct{ name, path string }{{"alpha · ", alpha}, {"beta · ", beta}} {
		if r := choose(entry.name, "复制工作区路径"); r.CommandID != "clipboard.copy" || r.Status != "completed" || tt.Clipboard() != entry.path {
			t.Fatal("menu copied the wrong worktree", r.Status, r.Error, tt.Clipboard())
		}
		if r := choose(entry.name, "切换到此工作区"); r.CommandID != "worktree.activate" || r.Status != "completed" || s.repo.Path != entry.path || s.current().repo.Path != entry.path {
			t.Fatal("menu activated the wrong worktree", r.Status, r.Error, s.repo.Path)
		}
	}
}

func TestSidebarLazyMenuRejectsOldNativeChoiceAfterContextChanges(t *testing.T) {
	for _, change := range []string{"unchanged", "ref", "range", "refresh", "page-round-trip", "repo-round-trip"} {
		t.Run(change, func(t *testing.T) {
			a := sidebarFixture(t)
			s, p := a.current(), a.current().current()
			p.collapsed = map[string]bool{}
			s.refs = s.refs[:1]
			s.refs[0].Name = "refs/heads/menu-target"
			label := refLabel(s.refs[0].Name)
			tt := ui.NewTester(func(c *ui.Context) {
				a.sidebar(c, a.current())
			}, 300, 650)
			if err := tt.RightClick(label); err != nil {
				t.Fatal(err, tt.Texts())
			}
			switch change {
			case "ref":
				s.refs[0].OID = "replacement"
			case "range":
				p.included["refs/heads/another"] = true
			case "refresh":
				p.historyJob.seq++
			case "page-round-trip":
				other := newPage(s.repo, "Todo", "todo")
				s.pages.Append(other)
				sidebarRun(t, a, "page.activate", uiCommandArgs{Page: other.id})
				sidebarRun(t, a, "page.activate", uiCommandArgs{Page: p.id})
			case "repo-round-trip":
				other := navFixture().current()
				repo := *s.repo
				repo.Common, repo.Path = "/other/.git", "/other"
				other.repo = &repo
				other.pages.Replace(0, newPage(&repo, "其他", "history"))
				a.sessions.Append(other)
				for _, owner := range []*session{other, s} {
					result := a.ExecuteUICommand(a.pageExportRequest("repo.activate", uiCommandArgs{Repository: a.repositoryCommandKey(owner)}))
					if result.Status != "completed" {
						t.Fatal(result.Status, result.Error)
					}
				}
			}
			roots := len(a.commands.order)
			if err := tt.ChooseMenuItem("收藏 / 取消收藏"); err != nil {
				t.Fatal(err)
			}
			if change == "unchanged" {
				if len(a.commands.order) != roots+1 || len(a.prefs.Stars[s.repo.Identity()]) != 1 || a.prefs.Stars[s.repo.Identity()][0].Target != s.refs[0].Name {
					t.Fatal("current menu did not publish the original target", a.error)
				}
			} else if len(a.commands.order) != roots || len(a.prefs.Stars[s.repo.Identity()]) != 0 {
				t.Fatal("old menu published a command", a.error)
			}
		})
	}
}

func TestSidebarLazyQuickActionUsesOriginalPageAndReference(t *testing.T) {
	a, p, wait := readingFixture(t)
	s := a.current()
	p.collapsed = map[string]bool{"收藏": true}
	name := "lazy-scope"
	cmd := exec.Command("git", "-C", p.repo.Path, "branch", name)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	readRun(t, a, wait, "page.refresh", uiCommandArgs{})
	ensureUndoStorage(t, a)
	for _, row := range a.sideRows(s) {
		if row.Kind == "worktree" && row.Path == s.repo.Path {
			p.sideCursorKey = sidebarRowKey(row)
			break
		}
	}
	selectedKey := p.sideCursorKey
	if selectedKey == "" {
		t.Fatal("missing selected worktree")
	}
	tt := ui.NewTester(func(c *ui.Context) { a.sidebar(c, s) }, 320, 650)
	pixel := func(label string) [4]uint32 {
		t.Helper()
		rect, ok := tt.Find(label)
		if !ok {
			t.Fatal("missing row", label)
		}
		r, g, b, alpha := tt.Image().At(4, int(rect.Y+rect.H/2)).RGBA()
		return [4]uint32{r, g, b, alpha}
	}
	outline := pixel("当前工作区")
	if outline == pixel(name) {
		t.Fatal("selected worktree outline is not visible outside keyboard focus")
	}
	target := "refs/heads/" + name
	for _, action := range []struct {
		label, command string
		applied        func() bool
	}{
		{"＋", "history.scope", func() bool { return p.included[target] }},
		{"☆", "favorite.set", func() bool { return a.isStarred(s, sideRow{Kind: "branch", Target: target}) }},
		{"隐藏此引用", "history.scope", func() bool { return p.hidden[target] }},
	} {
		row, ok := tt.Find(name)
		if !ok {
			t.Fatal("missing branch", tt.Texts())
		}
		tt.Move(row.X+4, row.Y+row.H/2)
		n := len(a.commands.order)
		if err := tt.Click(action.label); err != nil {
			t.Fatal(err)
		}
		if len(a.commands.order) != n+1 {
			t.Fatal("quick action did not submit its command", a.error)
		}
		result := wait(mustUICommandResult(t, a, a.commands.order[n]))
		if result.CommandID != action.command || result.Status != "completed" || !action.applied() || a.current().current() != p {
			t.Fatal("quick action lost its page or reference", result.Status, result.Error)
		}
		tt.Move(315, 645)
		tt.Frame()
		if p.sideCursorKey != selectedKey || pixel("当前工作区") != outline {
			t.Fatal("quick action moved or removed the selected worktree outline", action.label)
		}
	}
	readRun(t, a, wait, "sidebar.configure", uiCommandArgs{Mode: "hidden"})
	tt.Frame()
	marker, ok := tt.Find("已隐藏")
	if !ok || markerInkColors(tt, marker) < 2 {
		t.Fatal("hidden ref is missing its visibility marker")
	}
	tt.Move(marker.X-3, marker.Y+marker.H/2)
	restore, ok := tt.Find("恢复此引用")
	if !ok || restore != marker {
		t.Fatal("restore action moved away from the hidden marker", marker, restore)
	}
	n := len(a.commands.order)
	if err := tt.Click("恢复此引用"); err != nil {
		t.Fatal(err)
	}
	if len(a.commands.order) != n+1 {
		t.Fatal("restore did not submit its command", a.error)
	}
	result := wait(mustUICommandResult(t, a, a.commands.order[n]))
	if result.CommandID != "history.scope" || result.Status != "completed" || p.hidden[target] {
		t.Fatal("restore did not restore the original reference", result.Status, result.Error)
	}
}
