package app

import (
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/versions"
	"xggit/internal/filetreeui"
	"xggit/internal/filetreeview"
	"xggit/internal/markdownui"
	"xggit/internal/stdwidgets"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func TestPageEventOwnershipAcrossNavigation(t *testing.T) {
	for _, mode := range []string{"page", "repository", "reopen"} {
		t.Run(mode, func(t *testing.T) {
			a, p, _ := readingFixture(t)
			s := a.current()
			other := newPage(p.repo, "other", "history")
			s.pages.Append(other)
			second := &session{repo: p.repo, pages: workspacenav.Of(newPage(p.repo, "other repository", "history"))}
			a.sessions.Append(second)
			p.installPageState(p.WithPreview(2))
			var tree fileTreeFrame
			_ = ui.NewTester(func(c *ui.Context) { tree = a.projectFileTree(c, s, p) }, 600, 400)
			markdown := a.markdownProjection(p)
			scenes := map[string]func() string{
				"files":     func() string { return a.fileTreeScene(s, p) },
				"history":   func() string { return a.historyScene(s, p) },
				"search":    func() string { return a.searchScene(s, p) },
				"blame":     func() string { return a.blameScene(s, p) },
				"detail":    func() string { return a.detailScene(s, p) },
				"tag":       func() string { return a.tagScene(s, p) },
				"body":      func() string { return a.fileBodyScene(s, p) },
				"header":    func() string { return a.pageHeaderScene(s) },
				"sidebar":   func() string { return a.sidebarScene(s) },
				"navigator": a.navigatorScene, "picker": func() string { return a.versions.Scene(a.versionsHost()) },
			}
			a.versions.State = versions.Restore(versions.Saved{Open: true})
			original := map[string]string{}
			for name, scene := range scenes {
				original[name] = scene()
			}
			pose := filetreeui.Report{Scene: tree.scene, Rows: p.files.Rows(p.commandInstance), Reading: filetreeview.Reading{Version: p.files.Place().Version, Position: stdwidgets.ListPosition{Row: 8, Offset: 2}}}
			edit := markdownui.Report{HasReading: true, Y: 77, Actions: []markdownui.Action{{Kind: markdownui.OutlineFilter, Value: "stale"}}}
			switch mode {
			case "page":
				s.pages.Select(other)
			case "repository":
				a.sessions.Select(second)
			case "reopen":
				replacement := newPage(p.repo, "replacement", "history")
				replacement.installPageState(replacement.WithID(p.ID()))
				s.pages.Replace(0, replacement)
			}
			before, pos := a.commands.Len(), p.files.Place().Position
			check := func() {
				t.Helper()
				_ = a.consumeFileTreeReport(tree, pose)
				_ = a.consumeMarkdownReport(p, markdown, edit)
				if p.files.Place().Position != pos || p.fileBody.Outline().Filter() == "stale" || p.fileBody.Outline().Y() == 77 || a.commands.Len() != before {
					t.Fatalf("expired report changed pose, input or commands: %v %q %v %d", p.files.Place().Position, p.fileBody.Outline().Filter(), p.fileBody.Outline().Y(), a.commands.Len()-before)
				}
			}
			check()
			switch mode {
			case "page":
				s.pages.Select(p)
			case "repository":
				a.sessions.Select(s)
			case "reopen":
				s.pages.Replace(0, p)
			}
			check()
			for name, scene := range scenes {
				if original[name] == scene() {
					t.Errorf("%s reused the retired mount", name)
				}
			}
			if err := a.consumeMarkdownReport(p, a.markdownProjection(p), markdownui.Report{HasReading: true, Y: 11}); err != nil || p.fileBody.Outline().Y() != 11 {
				t.Fatal("fresh report failed", err)
			}
		})
	}
}

func TestPageEventOldMarkdownPressAfterReturn(t *testing.T) {
	a, p, _ := readingFixture(t)
	p.installPageState(p.WithPreview(2))
	s := a.current()
	other := newPage(p.repo, "other", "history")
	s.pages.Append(other)
	tt := ui.NewTester(func(c *ui.Context) { a.markdownTOCButton(c, p) }, 440, 140)
	button, ok := tt.Find("文档目录")
	if !ok {
		t.Fatal("outline button missing")
	}
	x, y := button.X+button.W/2, button.Y+button.H/2
	tt.Press(x, y)
	before, open := a.commands.Len(), p.fileBody.Outline().Open()
	s.pages.Select(other)
	s.pages.Select(p)
	tt.Frame()
	tt.Release(x, y)
	if p.fileBody.Outline().Open() != open || a.commands.Len() != before {
		t.Fatal("old press toggled the returned page")
	}
	if err := tt.Click("文档目录"); err != nil || p.fileBody.Outline().Open() == open {
		t.Fatal("fresh click did not reach the original command", err)
	}
}

func TestPageReadAfterCloseAndUndoUsesOriginalInstance(t *testing.T) {
	a, p, wait := readingFixture(t)
	s := a.current()
	ensureUndoStorage(t, a)
	// The primary slot is protected. Exercise a loaded, closeable history page
	// with the same real Git fixture, and hold its delivery outside the UI queue.
	home := newPage(p.repo, "home", "history")
	s.pages.Install([]*page{home, p}, 1)
	readRun(t, a, wait, "file.select", fileSelectionInput{Page: p.ID(), Path: "README.md"})
	q := fileSelectionQueue(a)
	drain := func(r cmdexec.Result) cmdexec.Result { return waitReadLifecycle(t, a, q, r) }
	result := a.ExecuteUICommand(a.pageCommandRequest("file.select", string(cmdexec.EncodeArgs(tabExample{Page: p.ID(), Path: "other.txt"}))))
	if result.Status != "accepted" {
		t.Fatal(result)
	}
	deliver := receiveProfileCallback(t, q)
	readRun(t, a, drain, "page.close", cmdexec.Address{Page: p.ID()})
	readRun(t, a, drain, "history.undo", cmdexec.Empty{})
	reopened := s.current()
	if reopened == p || reopened.ID() != p.ID() || reopened.commandInstance == p.commandInstance || reopened.CurrentPath() != "README.md" {
		t.Fatal("undo did not restore an independent reader", reopened.ID(), reopened.CurrentPath())
	}
	body, trail, focus := reopened.fileBody.Model(), navState(s), a.navigationFocus()
	deliver()
	finished, _ := a.UICommandResult(result.RequestID)
	if finished.Status != "canceled" || len(finished.Receipts) != 0 || reopened.CurrentPath() != "README.md" || reopened.fileBody.Model() != body || s.current() != reopened || navState(s) != trail || a.navigationFocus() != focus {
		t.Fatal("old read reached the new instance", finished, reopened.CurrentPath())
	}
}

func TestFileTreeActionPortExpiresOnReturn(t *testing.T) {
	a, p, wait := readingFixture(t)
	s := a.current()
	readRun(t, a, wait, "file.select", fileSelectionInput{Page: p.ID(), Path: "README.md"})
	var f fileTreeFrame
	tester := ui.NewTester(func(c *ui.Context) { f = a.projectFileTree(c, s, p) }, 600, 400)
	old := mountedFileTreeCommands{app: a, frame: f, source: "button"}
	other := newPage(p.repo, "other", "history")
	s.pages.Append(other)
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: other.ID()})
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
	count := a.commands.Len()
	intent := filetreeui.Action{Kind: filetreeview.SelectFile, Target: "other.txt"}
	if err := intent.Dispatch(old); err == nil || a.commands.Len() != count || p.CurrentPath() != "README.md" {
		t.Fatal("old mount submitted a read", err)
	}
	tester.Frame()
	queue := fileSelectionQueue(a)
	if err := intent.Dispatch(mountedFileTreeCommands{app: a, frame: f, source: "button"}); err != nil {
		t.Fatal(err)
	}
	fileSelectionApply(t, queue)
	if p.CurrentPath() != "other.txt" || a.commands.Len() != count+1 {
		t.Fatal("fresh mount failed to select original target", p.CurrentPath())
	}
}

func TestPageCommandCannotInferTargetAfterReturn(t *testing.T) {
	a, p, _ := readingFixture(t)
	s := a.current()
	other := newPage(p.repo, "other", "history")
	s.pages.Append(other)
	s.pages.Select(other)
	s.pages.Select(p)
	path := p.CurrentPath()
	result := a.invokeCommand("file.select", "button", fileSelectionInput{Path: "other.txt"})
	if result.Status != "rejected" || result.Error == nil || result.Error.Code != "invalid_arguments" || p.fileJob.Busy || p.CurrentPath() != path {
		t.Fatal("accepted a page command without a bound target", result)
	}
}
