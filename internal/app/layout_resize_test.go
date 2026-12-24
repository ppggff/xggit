package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"
	"xggit/internal/cmdexec"
)

func TestLayoutResizeCommandsSaveAndRestoreWithoutReplay(t *testing.T) {
	a, _, p := operationFixture(t)
	for panel, value := range map[string]string{"sidebar": "310", "history": "340", "files": "320"} {
		r := a.ExecuteUICommand(a.pageCommandRequest("layout.resize", string(cmdexec.EncodeArgs(cmdexec.Args{Panel: panel, Value: value}))))
		if r.Status != "completed" || len(r.Receipts) != 1 || r.Target == nil {
			t.Fatal(panel, r)
		}
	}
	b := &App{}
	b.load()
	if b.prefs.Sidebar != 310 || b.prefs.History != 340 || b.prefs.Files != 320 {
		t.Fatal("sizes not restored", b.prefs.Sidebar, b.prefs.History, b.prefs.Files)
	}
	ensureUndoStorage(t, a)
	p.kind = "search"
	before, _ := os.ReadFile(prefPath())
	r := a.invokeReadingPresentation(p, "layout.resize", "test", cmdexec.Args{Panel: "search-results", Value: "72"})
	if r.Status != "completed" || len(r.Receipts) != 1 {
		t.Fatal(r)
	}
	saved := readTabLayoutFixtureWorkspace(t)
	b.restoreTabLayouts(saved.TabLayouts, saved.ActiveRepo, saved.Sessions, saved.SourceReadings)
	q := newPage(p.repo, "search", "search")
	if b.layoutSize("search-results", q) != 72 || captureReading(p).SearchSplit != 0 {
		t.Fatal("search split not saved as one shared setting")
	}
	after, _ := os.ReadFile(prefPath())
	if !reflect.DeepEqual(before, after) {
		t.Fatal("page split wrote global preferences")
	}
	if len(a.operationStore().Snapshot()) != 4 {
		t.Fatal("restore replayed commands")
	}
}

func TestLayoutResizeDiffSidesSavesPerKind(t *testing.T) {
	a, p, wait := readingFixture(t)
	ensureUndoStorage(t, a)
	render := func(page *page) *ui.Tester {
		tt := ui.NewTester(func(c *ui.Context) { a.fileView(c, a.current(), page) }, 900, 420)
		tt.Frame()
		tt.Frame()
		return tt
	}
	divider := func(tt *ui.Tester) ui.Rect {
		rect, ok := tt.Find("Divider")
		if !ok {
			t.Fatal("missing split Diff divider")
		}
		return rect
	}
	tt := render(p)
	line := divider(tt)
	x, y := line.X+line.W/2, line.Y+line.H/2
	roots := len(a.commands.order)
	tt.Press(x, y)
	tt.Move(x+100, y)
	if preview := divider(tt); preview.X <= line.X || a.tabLayouts[p.kind].DiffSplit != 0 || len(a.commands.order) != roots {
		t.Fatal("drag failed to preview privately", preview, a.tabLayouts[p.kind].DiffSplit, a.error)
	}
	tt.Release(x+100, y)
	if a.tabLayouts[p.kind].DiffSplit <= 50 || len(a.commands.order) != roots+1 {
		t.Fatal("drag did not submit one resize", a.tabLayouts[p.kind].DiffSplit, a.error)
	}
	drag := mustUICommandResult(t, a, a.commands.order[roots])
	if drag.CommandID != "layout.resize" || drag.Status != "completed" || len(drag.Receipts) != 1 {
		t.Fatal(drag)
	}
	percent := a.tabLayouts[p.kind].DiffSplit
	if state := a.UIState(); state.Repositories[0].Pages[0].DiffSplitPercent != percent {
		t.Fatal("resize missing from public state")
	}
	readRun(t, a, wait, "file.select", cmdexec.Args{Path: "other.txt"})
	tt.Frame()
	tt.Frame()
	if next := divider(tt); next.X < x+90 {
		t.Fatal("switching files lost the page split", next, line)
	}

	r := a.ExecuteUICommand(a.pageExportRequest("layout.resize", cmdexec.Args{Panel: "diff-sides", Value: "42"}))
	if a.tabLayouts[p.kind].DiffSplit != 42 || r.Status != "completed" || len(r.Receipts) != 1 {
		t.Fatal("stable command did not set split", r)
	}
	tt.Frame()
	tt.Frame()
	if next := divider(tt); next.X >= line.X {
		t.Fatal("stable command did not change the mounted divider", next, line)
	}
	r = a.ExecuteUICommand(a.pageExportRequest("layout.resize", cmdexec.Args{Panel: "diff-sides", Value: "100"}))
	if r.Status != "rejected" || a.tabLayouts[p.kind].DiffSplit != 42 {
		t.Fatal("invalid ratio changed state", r)
	}

	roots = len(a.commands.order)
	saved := readTabLayoutFixtureWorkspace(t)
	other := newPage(p.repo, "new history", "history")
	comparison := newPage(p.repo, "new comparison", "compare")
	restarted := &App{}
	restarted.restoreTabLayouts(saved.TabLayouts, saved.ActiveRepo, saved.Sessions, saved.SourceReadings)
	if restarted.layoutSize("diff-sides", other) != 42 || restarted.layoutSize("diff-sides", comparison) != 50 || saved.Sessions[0].Pages[0].Reading.DiffSplitPercent != 0 || len(a.commands.order) != roots {
		t.Fatal("workspace restore lost the shared split, changed another tab kind, or replayed a command")
	}
}

func readTabLayoutFixtureWorkspace(t *testing.T) workspaceState {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(workspacePath(), "session.json"))
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	return saved
}

func TestLayoutResizeRejectsInvalidAndFailedPersistence(t *testing.T) {
	a, _, _ := operationFixture(t)
	for _, value := range []string{"NaN", "Inf", "-1", "99", "10001", "bad"} {
		r := a.ExecuteUICommand(a.pageCommandRequest("layout.resize", string(cmdexec.EncodeArgs(cmdexec.Args{Panel: "sidebar", Value: value}))))
		if r.Status != "rejected" {
			t.Fatal(value, r)
		}
	}
	blocked := filepath.Join(t.TempDir(), "blocked")
	if err := os.WriteFile(blocked, []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XGGIT_STATE_DIR", blocked)
	before := a.prefs.Sidebar
	r := a.ExecuteUICommand(a.pageCommandRequest("layout.resize", `{"panel":"sidebar","value":"350"}`))
	if r.Status != "failed" || len(r.Receipts) != 0 || a.prefs.Sidebar != before {
		t.Fatal("save failure published resize", r, a.prefs.Sidebar)
	}
}

func TestLayoutDragOnlyCommitsAtReleaseAndKeyboardIsACommand(t *testing.T) {
	a, _, _ := operationFixture(t)
	tt := ui.NewTester(func(c *ui.Context) { a.shellView(c) }, 800, 300)
	settleKeyboard(tt)
	divider, ok := tt.Find("Divider")
	if !ok {
		t.Fatal("missing actual shell divider")
	}
	x, y := divider.X+divider.W/2, divider.Y+divider.H/2
	before := a.prefs.Sidebar
	tt.Press(x, y)
	tt.Move(x+30, y)
	settleKeyboard(tt)
	tt.Move(x+60, y)
	settleKeyboard(tt)
	if a.prefs.Sidebar != before || len(a.commands.order) != 0 {
		t.Fatal("drag frames committed", a.prefs.Sidebar, a.commands.order)
	}
	divider, _ = tt.Find("Divider")
	if divider.X <= before {
		t.Fatal("drag did not preview", divider)
	}
	tt.Release(x+60, y)
	settleKeyboard(tt)
	if len(a.commands.order) != 1 || a.prefs.Sidebar <= before {
		t.Fatal("release did not produce one resize", a.prefs.Sidebar, a.commands.order, a.error)
	}
	r, _ := a.UICommandResult(a.commands.order[0])
	if r.CommandID != "layout.resize" || len(r.Receipts) != 1 {
		t.Fatal(r)
	}
	before = a.prefs.Sidebar
	tt.Key(0, ui.KeyRight)
	settleKeyboard(tt)
	if a.prefs.Sidebar <= before || len(a.commands.order) != 2 {
		t.Fatal("keyboard resize bypassed", a.prefs.Sidebar, a.commands.order, a.error)
	}
	count := len(a.commands.order)
	saved := a.prefs.Sidebar
	tt.SetSize(220, 300)
	settleKeyboard(tt)
	if a.prefs.Sidebar != saved || len(a.commands.order) != count {
		t.Fatal("window fitting became preference change")
	}
}
