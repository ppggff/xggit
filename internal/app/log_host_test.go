package app

import "xggit/internal/stdreader"

import "xggit/internal/stdwidgets"

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/diagnostic"
	"xggit/internal/logui"
	"xggit/internal/logview"
	"xggit/internal/readingcontrol"
)

func diagnosticReadingForTest(a *App) stdreader.ReadingState {
	return readingcontrol.CloneReading(a.diagnostic.detailReading[diagnosticSectionKey(a.diagnostic.detailSection)])
}
func diagnosticSelectionForTest(a *App) editor.Selection {
	reading := diagnosticReadingForTest(a)
	if len(reading.Selections) == 0 {
		return editor.Selection{}
	}
	return reading.Selections[0]
}

func logDetailTester(t *testing.T) (*App, *ui.Tester) {
	t.Helper()
	a := diagnosticCommandFixture(t)
	diagnosticExecute(t, a, "select", `{"target":"`+diagnostic.Default.Run()+`/2"}`)
	diagnosticExecute(t, a, "section", `{"section":"stdout"}`)
	tt := ui.NewTester(a.diagnosticsView, 1100, 800)
	return a, tt
}

func TestLogUIActualExportMenuWriteAndOwnedCancel(t *testing.T) {
	for _, cancel := range []bool{false, true} {
		t.Run(map[bool]string{false: "write", true: "cancel"}[cancel], func(t *testing.T) {
			a, _ := logDetailTester(t)
			_, wait := gitSettingQueue(t, a)
			path := filepath.Join(t.TempDir(), "stdout.txt")
			a.exportSave = func(mygo.SaveDialogOptions) (string, error) { return path, nil }
			tt := ui.NewTester(a.diagnosticDetailView, 1100, 800)
			if err := tt.Click("导出"); err != nil {
				t.Fatal(err)
			}
			if err := tt.ChooseMenuItem("导出当前分区原始内容"); err != nil {
				t.Fatal(err)
			}
			id := a.commands.order[len(a.commands.order)-1]
			if !a.exportJob.Busy || !a.diagnosticExportOwned() {
				t.Fatal("actual menu did not own export", a.error)
			}
			if cancel {
				a.activity.open = true
				activity := ui.NewTester(func(c *ui.Context) { a.activityPanel(c, a.activityJobs()) }, 420, 360)
				if err := activity.Click(a.tr("取消") + " · " + a.tr("正在导出…")); err != nil {
					t.Fatal(err)
				}
			}
			r := wait(id)
			if cancel {
				if r.Status != "canceled" || len(presentationFacts(r, "file.exported")) != 0 {
					t.Fatal("canceled menu export claimed write", r.Status, r.Error)
				}
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatal("canceled export installed file", err)
				}
			} else {
				body, err := os.ReadFile(path)
				if r.Status != "completed" || err != nil || string(body) != "Alpha alpha\nAlpha other\n" || len(presentationFacts(r, "file.exported")) != 1 {
					t.Fatal("menu export did not write actual original bytes", r.Status, r.Error, err)
				}
			}
		})
	}
}

func TestLogUIActualReaderShortcutsPublishBusinessAndRestore(t *testing.T) {
	a, tt := logDetailTester(t)
	if err := tt.Click("命令输出内容"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyHome)
	tt.Key(ui.Cmd, ui.KeyA)
	before := len(a.commands.order)
	tt.Key(ui.Cmd, ui.KeyE)
	if len(a.commands.order) != before+1 {
		t.Fatal("selection seed did not publish", a.error)
	}
	result, _ := a.UICommandResult(a.commands.order[len(a.commands.order)-1])
	reading := diagnosticReadingForTest(a)
	if reading.Find != "Alpha alpha\nAlpha other\n" || reading.FindOpen || result.CommandID != "reader.control" || len(presentationFacts(result, "reader.changed")) != 1 {
		t.Fatal("native seed bypassed business", reading, result.Status, result.Error)
	}
	tt.Key(ui.Cmd|ui.Alt, ui.KeyL)
	reading = diagnosticReadingForTest(a)
	if !reading.FindOpen || !reading.InSelection {
		t.Fatal("selection find missing", reading, a.error)
	}
	if err := tt.Click("查找文本"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("[")
	if err := tt.Click("正则表达式"); err != nil {
		t.Fatal(err)
	}
	if got := a.UIState().Diagnostics.Detail.Find; got.Query != "[" || got.Error == "" {
		t.Fatal("invalid draft not published", got, a.error)
	}
	saved := a.snapshotLogView()
	if saved.Reading["stdout"].Find != "[" || !saved.Reading["stdout"].Regex {
		t.Fatal("saved old UI find", saved.Reading)
	}
	b := diagnosticCommandFixture(t)
	b.restoreLogView(saved)
	b.resolveDiagnosticDetail()
	roots := len(b.commands.order)
	_ = ui.NewTester(b.diagnosticsView, 1100, 800)
	if got := b.UIState().Diagnostics.Detail.Find; got.Query != "[" || got.Error == "" || len(b.commands.order) != roots || b.diagnostic.bodyFocusSerial != 0 {
		t.Fatal("restore replayed find or lost draft", got, b.error)
	}
}

func TestLogUIPendingSectionCopyCannotAdoptReplacement(t *testing.T) {
	a, tt := logDetailTester(t)
	r, ok := tt.Find("复制当前分区")
	if !ok {
		t.Fatal("no copy")
	}
	tt.Press(r.X+r.W/2, r.Y+r.H/2)
	diagnosticExecute(t, a, "section", `{"section":"stderr"}`)
	tt.Release(r.X+r.W/2, r.Y+r.H/2)
	before := len(a.commands.order)
	tt.Frame()
	if tt.Clipboard() != "" || len(a.commands.order) != before {
		t.Fatal("pending stdout copy redirected to stderr", tt.Clipboard(), a.error)
	}
	if err := tt.Click("复制当前分区"); err != nil {
		t.Fatal(err)
	}
	if tt.Clipboard() != diagnosticPayload([]byte{'e', 0, 255}) {
		t.Fatal("fresh section copy lost actual content", tt.Clipboard(), a.error)
	}
}

func TestLogComponentReportCannotWriteBusinessReadingOrCrossRecord(t *testing.T) {
	a, tt := logDetailTester(t)
	_ = tt
	var frame logFrame
	_ = ui.NewTester(func(c *ui.Context) { frame = a.logProjection(c) }, 1100, 800)
	d := frame.model.Detail()
	before := diagnosticReadingForTest(a)
	forged := before
	forged.Find = "smuggled"
	forged.FindOpen = true
	forged.GoToOpen = true
	forged.GoToText = "999"
	forged.InSelection = true
	forged.Selections = []editor.Selection{{Anchor: 1, Head: 3}}
	forged.Y = 14
	report := logui.Report{HasBody: true, Body: logui.BodyReading{Identity: d.ReaderToken, Version: d.ReaderVersion, Reading: forged}}
	if err := a.consumeLogReport(frame, report, true); err != nil {
		t.Fatal(err)
	}
	after := diagnosticReadingForTest(a)
	if after.Find != before.Find || after.FindOpen != before.FindOpen || after.GoToText != before.GoToText || after.InSelection != before.InSelection || after.Selections[0].Head != 3 || after.Y != 14 {
		t.Fatal("component report changed semantics", after)
	}
	forged.Selections[0].Head = 900
	if err := a.consumeLogReport(frame, report, true); err == nil {
		t.Fatal("out of range native selection accepted")
	}
	diagnosticExecute(t, a, "select", `{"target":"`+diagnostic.Default.Run()+`/3"}`)
	if err := a.consumeLogReport(frame, report, true); err == nil {
		t.Fatal("old reading crossed record")
	}
}

func TestLogUIAssociationClearOneRootAndStaleStoreRejected(t *testing.T) {
	a := diagnosticCommandFixture(t)
	diagnosticExecute(t, a, "filter", `{"action":"action-A","task":"`+diagnostic.Default.Run()+`/1"}`)
	tt := ui.NewTester(a.diagnosticsView, 1100, 800)
	before := len(a.commands.order)
	label := "移除筛选条件：#1 @" + shortRun(diagnostic.Default.Run())
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	if a.diagnostic.actionID != "" || a.diagnostic.taskID != 0 || len(a.commands.order) != before+1 {
		t.Fatal("association clear did not publish one complete intent", a.error)
	}
	var frame logFrame
	_ = ui.NewTester(func(c *ui.Context) { frame = a.logProjection(c) }, 1100, 800)
	v := frame.model.Values()
	old := diagnostic.Default
	diagnostic.Default = diagnostic.New()
	defer func() { diagnostic.Default = old }()
	state := a.diagnosticConsoleState()
	if err := a.consumeLogReport(frame, logui.Report{Actions: []logui.Action{{Kind: logview.Filter, Scene: v.Scene, Token: v.Token, Source: "button", Name: "query", Value: "wrong"}}}, false); err == nil || !reflect.DeepEqual(state, a.diagnosticConsoleState()) {
		t.Fatal("old Store frame changed console")
	}
}

func TestLogNativeReadingSavedOnlyForItsSection(t *testing.T) {
	a, tt := logDetailTester(t)
	if err := tt.Click("命令输出内容"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	stdout := a.snapshotLogView().Reading["stdout"]
	if len(stdout.Selections) != 1 || stdout.Selections[0].Head != a.diagnosticText().Len() {
		t.Fatal("latest native selection not captured", stdout)
	}
	if err := tt.Click("stderr"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("命令输出内容"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	saved := a.snapshotLogView()
	if !reflect.DeepEqual(saved.Reading["stdout"].Selections, stdout.Selections) || saved.Reading["stderr"].Selections[0].Head == stdout.Selections[0].Head {
		t.Fatal("active native reading leaked across sections", saved.Reading)
	}
}

func TestLogUIRestoreWaitsForRowsAndKeepsUnloadedBodyDraft(t *testing.T) {
	a := diagnosticCommandFixture(t)
	entries := a.diagnostic.entries
	for i := 4; i <= 100; i++ {
		entries = append(entries, diagnostic.Entry{Run: diagnostic.Default.Run(), ID: uint64(i), Operation: "log", Result: "ok"})
	}
	draft := stdreader.ReadingState{Selections: []editor.Selection{{Anchor: 2, Head: 5}}, FindScope: []editor.Selection{{Anchor: 1, Head: 8}}, FindOpen: true, Find: "unsubmitted", GoToOpen: true, GoToText: "-"}
	a.restoreLogView(savedLogView{Present: true, Position: stdwidgets.ListPosition{Row: 49, Offset: 7}, Anchor: diagnosticKey(entries[49]), DetailOpen: true, DetailRun: "missing", DetailID: 999, Section: "stdout", Reading: map[string]stdreader.ReadingState{"stdout": draft}})
	a.diagnostic.entries = nil
	a.diagnostic.job.Busy = true
	tt := ui.NewTester(a.diagnosticsView, 1100, 800)
	tt.Frame()
	if got := a.snapshotLogView(); !reflect.DeepEqual(got.Reading["stdout"].Selections, draft.Selections) || !reflect.DeepEqual(got.Reading["stdout"].FindScope, draft.FindScope) || got.Position.Offset != 7 || got.Reading["stdout"].Find != "unsubmitted" || len(a.commands.order) != 0 || a.error != "" {
		t.Fatal("waiting layout destroyed saved reading", got.Position, a.error)
	}
	a.diagnostic.job.Busy = false
	a.diagnostic.entries = entries
	tt.Frame()
	tt.Frame()
	if got := a.diagnosticConsoleReadingValue(); got.Anchor != diagnosticKey(entries[49]) {
		t.Fatal("lost pending row anchor", got)
	}
	if a.snapshotLogView().Reading["stdout"].GoToText != "-" || a.diagnostic.bodyFocusSerial != 0 {
		t.Fatal("unloaded restore submitted or discarded raw draft")
	}
}

func TestLogUIActualGoToInvalidDraftAndApply(t *testing.T) {
	a, tt := logDetailTester(t)
	if err := tt.Click("命令输出内容"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Ctrl, ui.KeyG)
	if err := tt.Click("跳转到行"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("-")
	before := diagnosticSelectionForTest(a)
	tt.Key(0, ui.KeyEnter)
	if diagnosticSelectionForTest(a) != before || !diagnosticReadingForTest(a).GoToOpen || a.snapshotLogView().Reading["stdout"].GoToText != "-" {
		t.Fatal("invalid goto executed or lost", a.error)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("2")
	tt.Key(0, ui.KeyEnter)
	if diagnosticReadingForTest(a).GoToOpen || diagnosticSelectionForTest(a).Head != 12 {
		t.Fatal("goto did not apply line 2", diagnosticReadingForTest(a), a.error)
	}
}

func TestLogLevelMenuFiltersAndShowsItsChoice(t *testing.T) {
	a := diagnosticCommandFixture(t)
	tt := ui.NewTester(a.diagnosticsView, 1100, 800)
	for _, level := range []string{"WARN", "ERROR", "INFO"} {
		if err := tt.Click("筛选"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem("显示级别 · 全部级别", level); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if got := a.UIState().Diagnostics.Level; got != level {
			t.Fatalf("choosing %s left %s: %s", level, got, a.error)
		}
		if err := tt.Click("移除筛选条件：显示级别 · " + level); err != nil {
			t.Fatal("the condition does not name its level", err)
		}
		tt.Frame()
		if got := a.UIState().Diagnostics.Level; got != "all" {
			t.Fatal("removing the condition left", got, a.error)
		}
	}
}
