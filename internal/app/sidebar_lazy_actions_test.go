package app

import (
	"bytes"
	"image"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
	"xggit/internal/feature/sidebar"

	"xggit/internal/cmdexec"
	"xggit/internal/refname"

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
	readRun(t, a, wait, "page.refresh", cmdexec.Empty{})
	tt := ui.NewTester(func(c *ui.Context) {
		a.bindClipboard(c)
		a.sidebar(c, s)
	}, 300, 680)
	choose := func(row, item string) cmdexec.Result {
		t.Helper()
		tt.Frame()
		n := a.commands.Len()
		if err := tt.RightClick(row); err != nil {
			t.Fatal(err)
		}
		if a.commands.Len() != n {
			t.Fatal("opening the menu submitted a command")
		}
		if err := tt.ChooseMenuItem(item); err != nil {
			t.Fatal(err)
		}
		if a.commands.Len() != n+1 {
			t.Fatal("expected exactly one command", a.error)
		}
		return wait(mustUICommandResult(t, a, a.commands.RequestID(n)))
	}
	// Detached worktrees have no branch suffix. Their labels must still
	// reach the same path-specific menu, including after changing HEAD.
	for _, entry := range []struct{ name, path string }{{"alpha", alpha}, {"beta", beta}} {
		if tt.HasText(entry.name + " · ") {
			t.Fatal("detached worktree still has an empty branch suffix", entry.name)
		}
		if r := choose(entry.name, "复制工作区路径"); r.CommandID != "clipboard.copy" || r.Status != "completed" || tt.Clipboard() != entry.path {
			t.Fatal("menu copied the wrong worktree", r.Status, r.Error, tt.Clipboard())
		}
		if r := choose(entry.name, "切换到此工作区"); r.CommandID != "worktree.activate" || r.Status != "completed" || s.repo.Path != entry.path || s.current().repo.Path != entry.path {
			t.Fatal("menu activated the wrong worktree", r.Status, r.Error, s.repo.Path)
		}
	}
}

func TestSidebarScopePublishesHistoryWithoutFlashingInstalledDetail(t *testing.T) {
	a, p, wait, main, topic := referenceFixture(t)
	readRun(t, a, wait, "history.search", historyMenuInput{Query: cmdexec.Text("")})
	runScope(t, a, wait, "only", main, nil)
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
	p.files = p.files.WithOptions(p.files.Options().WithFilter("other"))
	tt := ui.NewTester(a.view, 1200, 720)
	settleKeyboard(tt)
	old, file, version := p.CommitID(), p.CurrentPath(), p.bodyDocumentVersion
	caseFrame := func() (ui.Rect, []byte) {
		t.Helper()
		pane, ok := tt.Find("New text")
		if !ok || pane.W <= 8 || pane.H <= 8 {
			t.Fatal("the installed Diff disappeared", pane)
		}
		var pixels []byte
		im := tt.Image()
		area := image.Rect(int(pane.X)+4, int(pane.Y)+4, int(pane.X+pane.W)-4, int(pane.Y+pane.H)-4).Intersect(im.Bounds())
		for y := area.Min.Y; y < area.Max.Y; y++ {
			start := im.PixOffset(area.Min.X, y)
			pixels = append(pixels, im.Pix[start:start+4*area.Dx()]...)
		}
		return pane, pixels
	}
	oldPane, oldPixels := caseFrame()
	queue := make(chan func(), 40)
	a.uiPost = func(fn func()) { queue <- fn }
	next := func() {
		t.Helper()
		select {
		case fn := <-queue:
			fn()
			tt.Frame()
		case <-time.After(8 * time.Second):
			t.Fatal("missing async Git publication")
		}
	}
	assertOldDiff := func() {
		t.Helper()
		bounds, pixels := caseFrame()
		if bounds != oldPane || !bytes.Equal(pixels, oldPixels) {
			t.Fatal("the same Diff repainted or moved before the new target was ready", oldPane, bounds)
		}
		if filter, _ := tt.Find("文件过滤"); filter.W == 0 {
			t.Fatal("the installed file toolbar disappeared")
		}
		var state UIPageState
		populateHistoryReadingState(&state, p)
		if state.DisplayedTarget == nil || state.DisplayedTarget.Commit != old || state.DisplayedTarget.File != file {
			t.Fatal("the command state query lost the frame still visible on screen", state.DisplayedTarget)
		}
	}
	click := func(rowLabel, actionLabel string) string {
		t.Helper()
		row, ok := tt.Find(rowLabel)
		if !ok {
			t.Fatal("missing sidebar row", rowLabel)
		}
		tt.Move(row.X+2, row.Y+row.H/2)
		order := a.commands.Len()
		if err := tt.Click(actionLabel); err != nil {
			t.Fatal(err)
		}
		if a.commands.Len() != order+1 || !p.primaryJob.Busy {
			t.Fatal("scope click did not start exactly one history read", actionLabel, a.error)
		}
		return a.commands.RequestID(order)
	}
	for _, label := range []string{"加入/移出历史范围", "隐藏此引用"} {
		id := click(refname.Label(topic), label)
		assertOldDiff()
		for p.primaryJob.Busy {
			next()
			assertOldDiff()
		}
		result := mustUICommandResult(t, a, id)
		if result.Status != "completed" || p.detailJob.Busy || p.CommitID() != old || p.CurrentPath() != file || p.bodyDocumentVersion != version || p.files.Options().Filter() != "other" {
			t.Fatal("scope edit restarted the current reading", label, result.Status, p.CommitID(), p.CurrentPath())
		}
	}
	// Restore the topic and arrange for hiding main to leave only the older
	// commit. Observe the published history before its new Diff can publish.
	start := a.ExecuteUICommand(a.pageExportRequest("history.scope", historyMenuInput{Page: p.ID(), Mode: "restore", Target: topic}))
	for p.primaryJob.Busy {
		next()
	}
	if got := mustUICommandResult(t, a, start.RequestID); got.Status != "completed" {
		t.Fatal(got)
	}
	id := click(refname.Label(main), "隐藏此引用")
	for p.primaryJob.Busy {
		assertOldDiff()
		next()
	}
	if p.CommitID() == old || !p.detailJob.Busy || renderedDetailPage(p).CommitID() != old {
		t.Fatal("new history did not retain the previous displayed detail while reading the replacement")
	}
	assertOldDiff()
	var pending UIPageState
	populateHistoryReadingState(&pending, p)
	if !pending.ReadingPending || pending.SelectedTarget == nil || pending.SelectedTarget.Commit != p.CommitID() || pending.SelectedTarget.File != "" {
		t.Fatal("the command state query confused the requested and the displayed details", pending.SelectedTarget)
	}
	for p.detailJob.Busy {
		next()
	}
	if result := mustUICommandResult(t, a, id); result.Status != "completed" || renderedDetailPage(p) != p || p.bodyDocumentVersion == version {
		t.Fatal("new detail did not install on its original command", result.Status)
	}
}

func TestSidebarLazyMenuRejectsOldNativeChoiceAfterContextChanges(t *testing.T) {
	for _, change := range []string{"unchanged", "ref", "range", "refresh", "page-round-trip", "repo-round-trip"} {
		t.Run(change, func(t *testing.T) {
			a := sidebarFixture(t)
			s, p := a.current(), a.current().current()
			p.sidebar = p.sidebar.WithCollapsed(map[string]bool{})
			s.refs = s.refs[:1]
			s.refs[0].Name = "refs/heads/menu-target"
			label := refname.Label(s.refs[0].Name)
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
				{
					nextIncluded := p.timeline.Included()
					nextIncluded["refs/heads/another"] = true
					p.timeline = p.timeline.WithIncluded(nextIncluded)
				}
			case "refresh":
				p.primaryJob.Seq++
			case "page-round-trip":
				other := newPage(s.repo, "Todo", "todo")
				s.pages.Append(other)
				sidebarRun(t, a, "page.activate", sidebarInput{Page: other.ID()})
				sidebarRun(t, a, "page.activate", sidebarInput{Page: p.ID()})
			case "repo-round-trip":
				other := navFixture().current()
				repo := *s.repo
				repo.Common, repo.Path = "/other/.git", "/other"
				other.repo = &repo
				other.pages.Replace(0, newPage(&repo, "其他", "history"))
				a.sessions.Append(other)
				for _, owner := range []*session{other, s} {
					result := a.ExecuteUICommand(a.pageExportRequest("repo.activate", cmdexec.Address{Repository: a.repositoryCommandKey(owner)}))
					if result.Status != "completed" {
						t.Fatal(result.Status, result.Error)
					}
				}
			}
			roots := a.commands.Len()
			if err := tt.ChooseMenuItem("收藏 / 取消收藏"); err != nil {
				t.Fatal(err)
			}
			if change == "unchanged" {
				if a.commands.Len() != roots+1 || len(a.prefs.Stars[s.repo.Identity()]) != 1 || a.prefs.Stars[s.repo.Identity()][0].Target != s.refs[0].Name {
					t.Fatal("current menu did not publish the original target", a.error)
				}
			} else if a.commands.Len() != roots || len(a.prefs.Stars[s.repo.Identity()]) != 0 {
				t.Fatal("old menu published a command", a.error)
			}
		})
	}
}

func TestSidebarLazyQuickActionUsesOriginalPageAndReference(t *testing.T) {
	a, p, wait := readingFixture(t)
	s := a.current()
	p.sidebar = p.sidebar.WithCollapsed(map[string]bool{"收藏": true})
	name := "lazy-scope"
	cmd := exec.Command("git", "-C", p.repo.Path, "branch", name)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	readRun(t, a, wait, "page.refresh", cmdexec.Empty{})
	ensureUndoStorage(t, a)
	for _, row := range a.sideRows(s) {
		if row.Kind == "worktree" && row.Path == s.repo.Path {
			p.sidebar = p.sidebar.WithCursor(sidebar.RowKey(row))
			break
		}
	}
	selectedKey := p.sidebar.Cursor()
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
		{"＋", "history.scope", func() bool { return p.timeline.Included()[target] }},
		{"☆", "favorite.set", func() bool {
			return (sideRow{Kind: "branch", Target: target}).Starred(a.prefs.Stars[s.repo.Identity()])
		}},
		{"隐藏此引用", "history.scope", func() bool { return p.timeline.Hidden()[target] }},
	} {
		row, ok := tt.Find(name)
		if !ok {
			t.Fatal("missing branch", tt.Texts())
		}
		tt.Move(row.X+4, row.Y+row.H/2)
		n := a.commands.Len()
		if err := tt.Click(action.label); err != nil {
			t.Fatal(err)
		}
		if a.commands.Len() != n+1 {
			t.Fatal("quick action did not submit its command", a.error)
		}
		result := wait(mustUICommandResult(t, a, a.commands.RequestID(n)))
		if result.CommandID != action.command || result.Status != "completed" || !action.applied() || a.current().current() != p {
			t.Fatal("quick action lost its page or reference", result.Status, result.Error)
		}
		tt.Move(315, 645)
		tt.Frame()
		if p.sidebar.Cursor() != selectedKey || pixel("当前工作区") != outline {
			t.Fatal("quick action moved or removed the selected worktree outline", action.label)
		}
	}
	readRun(t, a, wait, "sidebar.configure", referenceMenuInput{Mode: "hidden"})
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
	n := a.commands.Len()
	if err := tt.Click("恢复此引用"); err != nil {
		t.Fatal(err)
	}
	if a.commands.Len() != n+1 {
		t.Fatal("restore did not submit its command", a.error)
	}
	result := wait(mustUICommandResult(t, a, a.commands.RequestID(n)))
	if result.CommandID != "history.scope" || result.Status != "completed" || p.timeline.Hidden()[target] {
		t.Fatal("restore did not restore the original reference", result.Status, result.Error)
	}
}
