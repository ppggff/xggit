package app

import (
	"os"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/historyview"

	"github.com/egoist/mygo/ui"
)

func TestHistoryGraphCustomSpacingInput(t *testing.T) {
	a, p, _, _, _ := historyGraphFixture(t)
	s := a.current()
	tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, s, p) }, 1100, 650)
	open := func() {
		t.Helper()
		if err := tt.RightClick("提交 · " + a.short(p.commit.OID)); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem("分支图间距", "自定义间距…"); err != nil {
			t.Fatal(err)
		}
	}
	enter := func(value string) {
		t.Helper()
		if err := tt.Click("间距（点）"); err != nil {
			t.Fatal(err)
		}
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Type(value)
	}
	open()
	roots := len(a.commands.order)
	enter("49")
	if err := tt.Click("应用"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("分支图间距必须是 16–48 点之间的整数") || len(a.commands.order) != roots || a.prefs.GraphLaneSpacing != 24 {
		t.Fatal("invalid input closed the dialog or applied spacing", a.error)
	}
	enter("37")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if tt.HasText("自定义间距") || a.prefs.GraphLaneSpacing != 37 || len(a.commands.order) != roots+1 {
		t.Fatal("Enter did not apply the new spacing through the menu", a.error)
	}
	r := mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1])
	if r.CommandID != "history.graph.spacing" || r.Status != "completed" {
		t.Fatal(r.Status, r.Error)
	}
	open()
	enter("30")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if tt.HasText("自定义间距") || a.prefs.GraphLaneSpacing != 37 || len(a.commands.order) != roots+1 {
		t.Fatal("Escape applied the draft or left its dialog open", a.error)
	}
	restarted := &App{}
	restarted.load()
	if restarted.prefs.GraphLaneSpacing != 37 {
		t.Fatal("custom value did not survive restart")
	}
	open()
	enter("28")
	changed := a.ExecuteUICommand(a.pageExportRequest("history.graph.spacing", cmdexec.Args{Value: "32"}))
	if changed.Status != "completed" {
		t.Fatal(changed.Status, changed.Error)
	}
	roots = len(a.commands.order)
	if err := tt.Click("应用"); err != nil {
		t.Fatal(err)
	}
	if a.prefs.GraphLaneSpacing != 32 || len(a.commands.order) != roots {
		t.Fatal("an old custom dialog applied its value over a newer setting")
	}
}

func TestHistoryGraphMenuEnablesColumnDragging(t *testing.T) {
	a, p, _, _, _ := historyGraphFixture(t)
	s := a.current()
	ensureUndoStorage(t, a)
	tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, s, p) }, 1100, 650)
	if err := tt.RightClick("提交 · " + a.short(p.commit.OID)); err != nil {
		t.Fatal(err)
	}
	roots := len(a.commands.order)
	if err := tt.ChooseMenuItem("拖动调整列宽"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	graph, graphOK := tt.Find("分支图")
	next, nextOK := tt.Find("提交")
	if !graphOK || !nextOK || len(a.commands.order) != roots {
		t.Fatal("showing the column headers did not act as a local control", graph, next)
	}
	width := min(float32(160), max(float32(60), historyview.GraphCanvasWidth(p.timeline.Lanes(), a.prefs.GraphLaneSpacing)))
	x, y := next.X-12, graph.Y+graph.H/2
	tt.Press(x, y)
	tt.Move(x+30, y)
	if len(a.commands.order) != roots || a.tabLayouts[p.kind].Primary.Widths["graph"] != 0 {
		t.Fatal("column drag persisted its preview before mouse-up")
	}
	tt.Release(x+30, y)
	if len(a.commands.order) != roots+1 || a.tabLayouts[p.kind].Primary.Widths["graph"] != width+30 {
		t.Fatal("the graph header did not publish one width change on mouse-up", a.tabLayouts[p.kind].Primary, a.error)
	}
	r := mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1])
	if r.CommandID != "history.columns" || r.Status != "completed" || len(presentationFacts(r, "history.columns.saved")) != 1 {
		t.Fatal(r.Status, r.Error)
	}
}

func TestHistoryGraphOptionDragsColumnWithoutHeader(t *testing.T) {
	a, p, _, _, _ := historyGraphFixture(t)
	tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, a.current(), p) }, 1100, 600)
	tt.Frame()
	roots := len(a.commands.order)
	if _, ok := tt.Find("调整分支图列宽"); ok {
		t.Fatal("resize edge active without Option")
	}
	tt.Move(110, 320)
	tt.HoldModifiers(ui.Alt)
	tt.Frame()
	handle, ok := tt.Find("调整分支图列宽")
	header, _ := tt.Find("分支图")
	if !ok || handle.Y+1 < header.Y+header.H {
		t.Fatal("Option must expose the edge starting below the header", handle, header)
	}
	x, y := handle.X+handle.W/2, handle.Y+handle.H/2
	tt.Press(x, y)
	tt.Move(x+30, y)
	tt.Frame()
	if a.tabLayouts[p.kind].Primary.Widths["graph"] != 0 || len(a.commands.order) != roots {
		t.Fatal("graph drag published while held")
	}
	tt.HoldModifiers(0)
	tt.Release(x+30, y)
	tt.Frame()
	width := min(float32(160), max(float32(60), historyview.GraphCanvasWidth(p.timeline.Lanes(), a.prefs.GraphLaneSpacing)))
	if a.tabLayouts[p.kind].Primary.Widths["graph"] != width+30 || len(a.commands.order) != roots+1 {
		t.Fatal("graph edge did not commit one resize", a.tabLayouts[p.kind].Primary, a.error)
	}
	if r := mustUICommandResult(t, a, a.commands.order[roots]); r.CommandID != "history.columns" || r.Status != "completed" {
		t.Fatal(r)
	}
	if _, exists := tt.Find("调整分支图列宽"); exists {
		t.Fatal("edge remained active after releasing Option and the pointer")
	}
}

func TestHistoryOptionResizesOtherVisibleColumns(t *testing.T) {
	for _, tc := range []struct {
		id, label string
		delta     float32
	}{
		{"subject", "调整「提交」列宽", -30},
		{"author", "调整「作者」列宽", 30},
		{"date", "调整「日期」列宽", 30},
		{"id", "调整「ID」列宽", -30},
	} {
		t.Run(tc.id, func(t *testing.T) {
			a, p, _, _, _ := historyGraphFixture(t)
			ensureUndoStorage(t, a)
			s := a.current()
			tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, s, p) }, 1100, 600)
			tt.Move(110, 320)
			tt.HoldModifiers(ui.Alt)
			tt.Frame()
			edge, ok := tt.Find(tc.label)
			if !ok {
				t.Fatal("Option did not expose the column edge", tc.label)
			}
			x, y := edge.X+edge.W/2, edge.Y+edge.H/2
			roots, selected := len(a.commands.order), p.commit.OID
			tt.Press(x, y)
			tt.Move(x+tc.delta, y)
			tt.Frame()
			preview, ok := tt.Find(tc.label)
			if !ok || preview.X == edge.X || len(a.commands.order) != roots {
				t.Fatal("the edge did not follow the drag within a local preview", edge, preview)
			}
			tt.CancelPress()
			tt.Frame()
			reset, ok := tt.Find(tc.label)
			if !ok || reset != edge || len(a.commands.order) != roots {
				t.Fatal("cancel did not return the edge to its applied width", edge, reset)
			}
			tt.Press(x, y)
			tt.Move(x+tc.delta, y)
			tt.HoldModifiers(0)
			tt.Release(x+tc.delta, y)
			tt.Frame()
			applied := a.tabLayouts[p.kind].Primary.Widths[tc.id]
			if applied <= 0 || len(a.commands.order) != roots+1 || p.commit.OID != selected {
				t.Fatal("release did not apply one column resize", a.tabLayouts[p.kind].Primary, a.error)
			}
			if r := mustUICommandResult(t, a, a.commands.order[roots]); r.CommandID != "history.columns" || r.Status != "completed" {
				t.Fatal(r)
			}
			a.resume.store.Close()
			restarted := &App{}
			restarted.load()
			ensureUndoStorage(t, restarted)
			if got := restarted.tabLayouts[p.kind].Primary.Widths[tc.id]; got != applied {
				t.Fatal("restart did not restore the column width", got, applied)
			}
		})
	}
}

func TestHistoryGraphSpacingFromNativeMenu(t *testing.T) {
	a, p, _, _, _ := historyGraphFixture(t)
	s := a.current()
	selected, detail, projection := p.commit.OID, p.detailJob.Seq, historyProjectionToken(p)
	tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, s, p) }, 1100, 650)
	for _, step := range []struct {
		menu  string
		value int
	}{{"40 点", 40}, {"增大 1 点", 41}, {"缩小 1 点", 40}} {
		if err := tt.RightClick("提交 · " + a.short(selected)); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem("分支图间距", step.menu); err != nil {
			t.Fatal(err)
		}
		last := mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1])
		if a.UIState().Layout.GraphLaneSpacing != step.value || a.settings.State.Open() || a.error != "" ||
			last.CommandID != "history.graph.spacing" || last.Status != "completed" {
			t.Fatal("native menu did not save spacing through the command", last.Status, last.Error, a.error)
		}
		if p.commit.OID != selected || p.detailJob.Seq != detail || historyProjectionToken(p) != projection {
			t.Fatal("spacing menu replaced history selection, details or layout data")
		}
	}
	restarted := &App{}
	restarted.load()
	if restarted.UIState().Layout.GraphLaneSpacing != 40 {
		t.Fatal("menu spacing did not survive restart")
	}
	if err := tt.RightClick("提交 · " + a.short(selected)); err != nil {
		t.Fatal(err)
	}
	if result := a.ExecuteUICommand(a.pageExportRequest("history.graph.spacing", cmdexec.Args{Value: "32"})); result.Status != "completed" {
		t.Fatal("could not change spacing while the menu was open", result.Error)
	}
	commands := len(a.commands.order)
	if err := tt.ChooseMenuItem("分支图间距", "增大 1 点"); err != nil {
		t.Fatal(err)
	}
	if len(a.commands.order) != commands || a.UIState().Layout.GraphLaneSpacing != 32 {
		t.Fatal("stale menu applied a step based on the previous spacing")
	}
}

func TestHistoryGraphSpacingQuickApplyRebasesOnlyCleanDraft(t *testing.T) {
	a, _, _ := operationFixture(t)
	auxiliaryRun(t, a, "settings.open", cmdexec.Args{})
	auxiliaryRun(t, a, "settings.edit", cmdexec.Args{Fields: []cmdexec.FormField{{Name: "font", Value: "Unsubmitted font"}}})
	set := func(value string) cmdexec.Result {
		return a.ExecuteUICommand(a.pageExportRequest("history.graph.spacing", cmdexec.Args{Value: value}))
	}
	if result := set("40"); result.Status != "completed" || settingsForm(a).GraphLaneSpacing != 40 ||
		a.settings.State.Numbers(a.tr)["graphLaneSpacing"].Text != "40" || settingsForm(a).Font != "Unsubmitted font" {
		t.Fatal("quick apply did not rebase only the clean spacing field", result)
	}
	for _, text := range []string{"-", "17"} {
		auxiliaryRun(t, a, "settings.edit", cmdexec.Args{Fields: []cmdexec.FormField{{Name: "graphLaneSpacing", Value: text}}})
		draft := a.settings.State.Numbers(a.tr)["graphLaneSpacing"]
		spacing := settingsForm(a).GraphLaneSpacing
		value, want := "44", 44
		if text == "17" {
			value, want = "32", 32
		}
		if result := set(value); result.Status != "completed" || a.UIState().Layout.GraphLaneSpacing != want ||
			settingsForm(a).GraphLaneSpacing != spacing || a.settings.State.Numbers(a.tr)["graphLaneSpacing"] != draft {
			t.Fatal("quick apply replaced an in-progress spacing edit", result, draft)
		}
	}
	if result := set("49"); result.Status != "rejected" || a.UIState().Layout.GraphLaneSpacing != 32 {
		t.Fatal("quick command accepted an out-of-range spacing", result)
	}
}

func TestHistoryGraphSpacingSaveFailureKeepsAppliedValue(t *testing.T) {
	a, _, _ := operationFixture(t)
	auxiliaryRun(t, a, "settings.open", cmdexec.Args{})
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	if err := os.Mkdir(prefPath(), 0700); err != nil {
		t.Fatal(err)
	}
	result := a.ExecuteUICommand(a.pageExportRequest("history.graph.spacing", cmdexec.Args{Value: "40"}))
	if result.Status != "failed" || a.UIState().Layout.GraphLaneSpacing != 24 || settingsForm(a).GraphLaneSpacing != 24 ||
		len(result.Receipts) != 0 {
		t.Fatal("failed save published a new spacing or changed its draft", result)
	}
}
