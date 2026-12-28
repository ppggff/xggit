package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/pagekind"

	"github.com/egoist/mygo/ui"
)

func TestHistoryColumnsCommandActualFactsRestoreAndSaveFailure(t *testing.T) {
	a, _, p := selectionFixture(t, 4, 40)
	a.refreshTheme()
	args := rectExample{Page: p.ID(), ColumnOrder: []string{"subject", "graph", "author", "date", "id"}, ColumnWidths: []cmdexec.ColumnWidth{{ID: "subject", Width: "310"}, {ID: "author", Width: "140"}}, ProjectionToken: a.historyColumnsState(p).Token}
	r := a.ExecuteUICommand(a.pageCommandRequest("history.columns", string(cmdexec.EncodeArgs(args))))
	if r.Status != "completed" || a.tabLayouts[p.Kind()].Primary.Widths["author"] != 140 || len(presentationFacts(r, "reading.presentation.applied")) != 1 {
		t.Fatal("missing actual columns", r.Status, r.Error, a.tabLayouts[p.Kind()].Primary)
	}
	frozen := capturePage(p)
	raw, err := json.Marshal(frozen)
	if err != nil {
		t.Fatal(err)
	}
	var decoded savedPage
	if err = json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	next := newPage(p.repo, "restored", "history")
	applyPageInputs(next, decoded)
	restorePageReading(next, decoded.Reading)
	if !reflect.DeepEqual(a.historyColumnsState(next), a.historyColumnsState(p)) || next.timeline.ConditionFocus() != "" || next.historyRevealIndex != -1 {
		t.Fatal("columns restore replayed request or lost layout", a.historyColumnsState(next))
	}
	state := a.historyColumnsState(p)
	state.Order[0] = "changed"
	state.Widths[0].Width = "1"
	if a.tabLayouts[p.Kind()].Primary.Order[0] != "subject" || a.tabLayouts[p.Kind()].Primary.Widths["author"] != 140 {
		t.Fatal("query leaked writable columns")
	}
	before := cmdkernel.Key(capturePage(p))
	roots := a.commands.Len()
	args.ProjectionToken = "stale"
	if r = a.ExecuteUICommand(a.pageCommandRequest("history.columns", string(cmdexec.EncodeArgs(args)))); r.Status != "rejected" || cmdkernel.Key(capturePage(p)) != before || a.commands.Len() != roots {
		t.Fatal("stale column write", r)
	}
	for _, width := range []string{"NaN", "+Inf", "0", "-1", "10001", "bad"} {
		args.ProjectionToken = ""
		args.ColumnWidths = []cmdexec.ColumnWidth{{ID: "author", Width: width}}
		if r = a.ExecuteUICommand(a.pageCommandRequest("history.columns", string(cmdexec.EncodeArgs(args)))); r.Status != "rejected" || cmdkernel.Key(capturePage(p)) != before {
			t.Fatal("bad width installed", width, r)
		}
	}
	blocker := filepath.Join(t.TempDir(), "blocker")
	if err = os.WriteFile(blocker, []byte("retained"), 0600); err != nil {
		t.Fatal(err)
	}
	a.resume = &workspaceRuntime{blocked: true}
	args.ColumnWidths = []cmdexec.ColumnWidth{{ID: "author", Width: "180"}}
	r = a.ExecuteUICommand(a.pageCommandRequest("history.columns", string(cmdexec.EncodeArgs(args))))
	if r.Status != "failed" || a.tabLayouts[p.Kind()].Primary.Widths["author"] != 180 || len(presentationFacts(r, "reading.presentation.applied")) != 1 || len(presentationFacts(r, "history.columns.saved")) != 0 {
		t.Fatal("save failure discarded actual prefix", r.Status, r.Error, a.tabLayouts[p.Kind()].Primary)
	}
	body, _ := os.ReadFile(blocker)
	if string(body) != "retained" {
		t.Fatal("unrelated durable data changed")
	}
}
func TestHistoryColumnsInstalledCurrentTitleKeysWithoutCommands(t *testing.T) {
	for _, layout := range []ui.TableLayout{{Order: []string{"提交", "", "作者", "日期", "ID"}, Widths: map[string]float32{"提交": 333, "作者": 144}}, {Order: []string{"Commit", "", "Author", "Date", "ID"}, Widths: map[string]float32{"Commit": 333, "Author": 144}}} {
		a := &App{tabLayouts: make(map[pagekind.Kind]tabLayout)}
		a.restoreTabLayouts(nil, "", []savedSession{{Pages: []savedPage{savedPage{Kind: "history", Reading: &pageReading{Columns: layout}}}}}, nil)
		columns := a.tabLayouts["history"].Primary
		if columns.Order[0] != "subject" || columns.Order[1] != "graph" || columns.Widths["author"] != 144 {
			t.Fatal("current column layout lost", columns)
		}
	}
}
func TestHistoryNativeColumnsPreviewDoesNotPublishUntilRelease(t *testing.T) {
	a, s, p := selectionFixture(t, 4, 40)
	a.refreshTheme()
	tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, s, p) }, 1100, 600)
	if err := tt.Click("更多"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("调整列布局"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	header, ok := tt.Find("作者")
	if !ok {
		t.Fatal("missing header")
	}
	next, _ := tt.Find("日期")
	x, y := next.X-12, header.Y+header.H/2
	before := a.commands.Len()
	tt.Press(x, y)
	tt.Move(x+30, y)
	if a.commands.Len() != before || len(a.tabLayouts[p.Kind()].Primary.Widths) != 0 || len(captureReading(p).Columns.Widths) != 0 {
		t.Fatal("native drag preview wrote business preference")
	}
	tt.Release(x+30, y)
	if a.commands.Len() != before+1 || a.tabLayouts[p.Kind()].Primary.Widths["author"] != 135 {
		t.Fatal("native resize did not publish single real command", a.error, a.tabLayouts[p.Kind()].Primary, a.commands.Len()-before, header)
	}
	r := mustUICommandResult(t, a, a.commands.LatestID())
	if r.CommandID != "history.columns" || r.Status != "completed" {
		t.Fatal(r)
	}
}

func TestHistoryColumnsRealSaveFailureRetainsDurableSnapshotAndRetries(t *testing.T) {
	a, p, _ := readingFixture(t)
	ensureUndoStorage(t, a)
	args := rectExample{ColumnWidths: []cmdexec.ColumnWidth{{ID: "author", Width: "140"}}}
	first := a.ExecuteUICommand(a.pageCommandRequest("history.columns", string(cmdexec.EncodeArgs(args))))
	if first.Status != "completed" {
		t.Fatal(first)
	}
	path := filepath.Join(workspacePath(), "session.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Chmod(workspacePath(), 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(workspacePath(), 0700) })
	args.ColumnWidths[0].Width = "180"
	failed := a.ExecuteUICommand(a.pageCommandRequest("history.columns", string(cmdexec.EncodeArgs(args))))
	after, err := os.ReadFile(path)
	if failed.Status != "failed" || a.tabLayouts[p.Kind()].Primary.Widths["author"] != 180 || len(presentationFacts(failed, "reading.presentation.applied")) != 1 || err != nil || !bytes.Equal(before, after) {
		t.Fatal("real save failure lost actual prefix or old durable data", failed.Status, failed.Error, err)
	}
	if err = os.Chmod(workspacePath(), 0700); err != nil {
		t.Fatal(err)
	}
	retried := a.ExecuteUICommand(a.pageCommandRequest("history.columns", string(cmdexec.EncodeArgs(args))))
	if retried.Status != "completed" || len(presentationFacts(retried, "reading.presentation.applied")) != 0 || len(presentationFacts(retried, "history.columns.saved")) != 1 {
		t.Fatal("explicit same-value retry did not persist", retried.Status, retried.Error)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err = json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	next := newPage(p.repo, "restored", "history")
	restorePageReading(next, saved.Sessions[0].Pages[0].Reading)
	restarted := &App{}
	restarted.restoreTabLayouts(saved.TabLayouts, saved.ActiveRepo, saved.Sessions, saved.SourceReadings)
	if restarted.tabLayouts[next.Kind()].Primary.Widths["author"] != 180 || next.timeline.ConditionFocus() != "" {
		t.Fatal("retry snapshot did not install actual columns")
	}
}
