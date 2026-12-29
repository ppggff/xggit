package operations

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdexec"
	"xggit/internal/diagnostic"
	"xggit/internal/operation"
	"xggit/internal/operationsui"
	"xggit/internal/operationsview"
	"xggit/internal/stdwidgets"
)

// drawn is a window with one finished record that is open.
func drawn(t *testing.T) (*fakeHost, string, Panel) {
	t.Helper()
	h := newHost()
	id := h.record("search", "main", "failed")
	h.store.Command(id, "history.search", "button", "r1", []byte(`{"query":"a"}`), 0)
	h.store.Capture(id, "run-1", "history.search", "dedicated")
	h.store.Task(id, "file", "run", 3)
	h.show(SavedHistory{ActionExpanded: id})
	f := h.frame()
	f.Undo = operationsview.Inverse{Label: "back", Token: "u1", Identity: "undo", Enabled: true}
	f.Redo = operationsview.Inverse{Label: "forward", Token: "u1", Identity: "redo"}
	return h, id, h.engine.Panel(h, f)
}

func (p Panel) used(kind operationsview.ActionKind) operationsui.Action {
	v := p.Model.Values()
	return operationsui.Action{Kind: kind, Scene: v.Scene, Token: v.Token, Source: "button"}
}

func TestControlsOfTheHistoryResolveToCommands(t *testing.T) {
	h, id, p := drawn(t)
	for _, tc := range []struct {
		name    string
		kind    operationsview.ActionKind
		change  func(*operationsui.Action)
		command string
		args    string
	}{
		{"query", operationsview.Filter, func(a *operationsui.Action) { a.Name, a.Value = "query", "x" }, filterCommand, `{"projectionToken":"TOKEN","query":"x"}`},
		{"scope", operationsview.Filter, func(a *operationsui.Action) { a.Name, a.Value = "scope", "repository" }, filterCommand, `{"projectionToken":"TOKEN","scope":"repository"}`},
		{"result", operationsview.Filter, func(a *operationsui.Action) { a.Name, a.Value = "result", "running" }, filterCommand, `{"projectionToken":"TOKEN","result":"running"}`},
		{"reset", operationsview.ResetFilters, nil, filterCommand, `{"projectionToken":"TOKEN","query":"","result":"all","scope":"all"}`},
		{"clear", operationsview.Clear, func(a *operationsui.Action) { a.Source = "menu" }, clearCommand, `{"projectionToken":"TOKEN"}`},
		{"close", operationsview.Close, nil, "panel.close", `{"panel":"operations"}`},
		{"undo", operationsview.Undo, func(a *operationsui.Action) { a.Inverse = "u1" }, "history.undo", `{"projectionToken":"u1"}`},
		{"select", operationsview.Select, func(a *operationsui.Action) { a.Target, a.Enabled = id, true }, selectCommand, `{"projectionToken":"TOKEN","target":"ID","visible":true}`},
		{"copy", operationsview.Copy, func(a *operationsui.Action) { a.Target = id }, "clipboard.copy", `{"kind":"operation","target":"ID"}`},
		{"logs", operationsview.Diagnostics, func(a *operationsui.Action) { a.Target = id }, diagnosticsCommand, `{"projectionToken":"TOKEN","target":"ID","task":""}`},
		{"logs of a task", operationsview.Diagnostics, func(a *operationsui.Action) { a.Target, a.Task = id, "run/3" }, diagnosticsCommand, `{"projectionToken":"TOKEN","target":"ID","task":"run/3"}`},
		{"command", operationsview.Inspect, func(a *operationsui.Action) { a.Target = id }, "commands.open", `{"operation":"ID"}`},
	} {
		a := p.used(tc.kind)
		if tc.change != nil {
			tc.change(&a)
		}
		got, err := h.engine.Resolve(h, p, a)
		if err != nil {
			t.Error(tc.name, err)
			continue
		}
		expect(t, tc.name, got.Command, tc.command)
		want := strings.NewReplacer("TOKEN", h.engine.Token(h), "ID", id).Replace(tc.args)
		expect(t, tc.name+" arguments", string(got.Arguments), want)
		expect(t, tc.name+" continues", got.Continues, tc.kind == operationsview.Filter)
		expect(t, tc.name+" step", got.Step, map[bool]string{true: "back"}[tc.kind == operationsview.Undo])
	}
	a := p.used(operationsview.Receipts)
	a.Target = id
	got, err := h.engine.Resolve(h, p, a)
	if err != nil {
		t.Fatal(err)
	}
	var args struct {
		Target string              `json:"target"`
		Fields []cmdexec.FormField `json:"fields"`
	}
	if err := json.Unmarshal(got.Arguments, &args); err != nil || got.Command != "commands.open" || args.Target != receiptsCommand || len(args.Fields) != 1 || args.Fields[0] != (cmdexec.FormField{Name: "target", Value: id}) {
		t.Error("receipts", got.Command, string(got.Arguments), err)
	}
}

func TestControlsOfTheHistoryRefuseWhatWasNotDrawn(t *testing.T) {
	for _, tc := range []struct {
		name   string
		kind   operationsview.ActionKind
		change func(*fakeHost, *Panel, *operationsui.Action, string)
	}{
		{"scene", operationsview.Close, func(_ *fakeHost, _ *Panel, a *operationsui.Action, _ string) { a.Scene = "other" }},
		{"token", operationsview.Close, func(_ *fakeHost, _ *Panel, a *operationsui.Action, _ string) { a.Token = "other" }},
		{"record", operationsview.Close, func(h *fakeHost, _ *Panel, _ *operationsui.Action, _ string) { h.record("search", "x", "failed") }},
		{"store", operationsview.Close, func(h *fakeHost, p *Panel, _ *operationsui.Action, _ string) { p.store = operation.New() }},
		{"session", operationsview.Close, func(_ *fakeHost, p *Panel, _ *operationsui.Action, _ string) { p.session++ }},
		{"unknown filter", operationsview.Filter, func(_ *fakeHost, _ *Panel, a *operationsui.Action, _ string) { a.Name = "target" }},
		{"clear without the menu", operationsview.Clear, func(*fakeHost, *Panel, *operationsui.Action, string) {}},
		{"undo of another state", operationsview.Undo, func(_ *fakeHost, _ *Panel, a *operationsui.Action, _ string) { a.Inverse = "u2" }},
		{"redo that is off", operationsview.Redo, func(_ *fakeHost, _ *Panel, a *operationsui.Action, _ string) { a.Inverse = "u1" }},
		{"row", operationsview.Copy, func(_ *fakeHost, _ *Panel, a *operationsui.Action, _ string) { a.Target = "gone" }},
		{"task", operationsview.Diagnostics, func(_ *fakeHost, _ *Panel, a *operationsui.Action, id string) { a.Target, a.Task = id, "run/4" }},
		{"unknown control", 0, func(*fakeHost, *Panel, *operationsui.Action, string) {}},
	} {
		h, id, p := drawn(t)
		a := p.used(tc.kind)
		tc.change(h, &p, &a, id)
		if got, err := h.engine.Resolve(h, p, a); err == nil {
			t.Error("accepted", tc.name, got)
		}
	}
	// A closed row, or one without the details, has no such controls.
	h := newHost()
	bare, closed := h.record("search", "bare", "failed"), h.record("search", "closed", "failed")
	h.store.Command(closed, "history.search", "button", "r1", nil, 0)
	h.store.Capture(closed, "run-1", "history.search", "dedicated")
	h.store.Task(closed, "file", "run", 3)
	h.show(SavedHistory{ActionExpanded: bare})
	p := h.engine.Panel(h, h.frame())
	for _, kind := range []operationsview.ActionKind{operationsview.Diagnostics, operationsview.Inspect, operationsview.Receipts} {
		for _, target := range []string{bare, closed} {
			a := p.used(kind)
			a.Target = target
			if got, err := h.engine.Resolve(h, p, a); err == nil {
				t.Error("accepted", kind, target == closed, got)
			}
		}
	}
	// Nothing can be cleared from a filtered list.
	h.show(SavedHistory{ActionFilter: "bare"})
	p = h.engine.Panel(h, h.frame())
	a := p.used(operationsview.Clear)
	a.Source = "menu"
	if _, err := h.engine.Resolve(h, p, a); err == nil {
		t.Error("cleared records that are not listed")
	}
}

// A control may follow another one of the same frame, but nothing is cleared
// after the list has changed.
func TestControlsThatFollowAFilter(t *testing.T) {
	h, id, p := drawn(t)
	h.commands().Run(t, filterCommand, `{"query":"main"}`)
	a := p.used(operationsview.Select)
	a.Target = id
	if _, err := h.engine.Resolve(h, p, a); err == nil {
		t.Error("used a frame that is no longer shown")
	}
	h.engine.Next(h, &p)
	got, err := h.engine.Resolve(h, p, a)
	if err != nil || !strings.Contains(string(got.Arguments), h.engine.Token(h)) {
		t.Error(string(got.Arguments), err)
	}
	a = p.used(operationsview.Clear)
	a.Source = "menu"
	if _, err := h.engine.Resolve(h, p, a); err == nil {
		t.Error("cleared another list")
	}
}

func TestReportBelongsToTheWindowAndItsPosition(t *testing.T) {
	h, _, p := drawn(t)
	if err := h.engine.Check(h, p); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*fakeHost, *Panel){
		"quit":    func(h *fakeHost, _ *Panel) { h.Closes = true },
		"closed":  func(h *fakeHost, _ *Panel) { h.engine.State.open = false },
		"run":     func(_ *fakeHost, p *Panel) { p.run = "older" },
		"store":   func(h *fakeHost, p *Panel) { p.store = operation.New() },
		"session": func(_ *fakeHost, p *Panel) { p.session++ },
		"record":  func(h *fakeHost, _ *Panel) { h.record("search", "x", "failed") },
	} {
		h, _, p := drawn(t)
		change(h, &p)
		if h.engine.Check(h, p) == nil {
			t.Error("accepted", name)
		}
	}
	version := h.engine.State.version
	for name, r := range map[string]operationsview.Reading{
		"older":    {Version: version - 1},
		"row":      {Version: version, Position: stdwidgets.ListPosition{Row: -1}},
		"offset":   {Version: version, Position: stdwidgets.ListPosition{Offset: -1}},
		"nan":      {Version: version, Position: stdwidgets.ListPosition{Offset: math.NaN()}},
		"infinite": {Version: version, Position: stdwidgets.ListPosition{Offset: math.Inf(1)}},
	} {
		if h.engine.Install(r) == nil {
			t.Error("installed", name)
		}
	}
	if err := h.engine.Install(operationsview.Reading{Version: version, Position: stdwidgets.ListPosition{Row: 2, Offset: 3}}); err != nil || h.engine.State.position.Row != 2 {
		t.Error(err, h.engine.State)
	}
}

func TestPanelSaysWhatIsListed(t *testing.T) {
	h, id, p := drawn(t)
	v := p.Model.Values()
	if v.Count != "1 条操作" || v.Filtered || v.ClearLabel != "清空全部 1 条…" || v.ConfirmLabel != "确认清空所有仓库的 1 条操作记录" || v.ResultLabel != "全部结果" || v.Running {
		t.Error("all", v)
	}
	if v.Undo.Identity != v.Scene+":undo" || v.Redo.Identity != v.Scene+":redo" {
		t.Error("the steps keep their identity in another window", v.Undo, v.Redo)
	}
	row := p.Model.Rows()[0]
	if !row.Expanded || !row.HasTasks || !row.HasCommand || !row.HasReceipts || row.Command != "history.search · button" || row.Arguments != `{"query":"a"}` || row.ReceiptsLabel != "实际收据 · 0" || row.AfterLabel != "操作后" || len(row.Tasks) != 1 || row.Tasks[0].Key != "run/3" {
		t.Error("row", row)
	}
	running := h.record("filter", "dev", "running")
	h.show(SavedHistory{ActionFilter: "dev", ActionExpanded: running})
	p = h.engine.Panel(h, h.frame())
	v = p.Model.Values()
	if v.Count != "显示 1 / 2 条操作" || !v.Filtered || v.ClearLabel != "" || !v.Running {
		t.Error("filtered", v)
	}
	expect(t, "state of a running operation", p.Model.Rows()[0].AfterLabel, "请求或中间状态")
	h.show(SavedHistory{})
	expect(t, "closed row", h.engine.Panel(h, h.frame()).Model.Rows()[1].HasCommand, false)
	_ = id
}

func TestPanelTellsConditionsAndFailuresApart(t *testing.T) {
	h := newHost()
	h.repository = "/repo"
	h.record("search", "main", "failed")
	for name, tc := range map[string]struct {
		saved SavedHistory
		want  bool
	}{"none": {SavedHistory{}, false}, "text": {SavedHistory{ActionFilter: "main"}, true}, "repository": {SavedHistory{ActionRepoOnly: true}, true}, "result": {SavedHistory{ActionResult: "仅异常"}, true}} {
		h.show(tc.saved)
		v := h.engine.Panel(h, h.frame()).Model.Values()
		if v.Filtered != tc.want || (v.ClearLabel == "") != tc.want || v.SaveFailure || !v.Recording {
			t.Error(name, v)
		}
	}
	h = newHost()
	h.show(SavedHistory{})
	expect(t, "an empty history cannot be cleared", h.engine.Panel(h, h.frame()).Model.Values().ClearLabel, "")
	h.store = unsaved(t)
	v := h.engine.Panel(h, h.frame()).Model.Values()
	if !v.SaveFailure || v.ClearLabel != "清空全部 0 条…" {
		t.Error("a failure cannot be cleared", v)
	}
}

func TestRowOfARecord(t *testing.T) {
	started := time.Date(2026, 3, 4, 5, 6, 7, 0, time.Local)
	r := operation.Record{ID: "one", Kind: "search", Target: "main", Repository: "xggit", Status: "succeeded", Started: started, Finished: started.Add(2 * time.Second), AfterApplied: true, TaskOverflow: true,
		Tasks:    []operation.Task{{Kind: "file", Run: "run", ID: 3, Result: "canceled"}},
		Receipts: &operation.ReceiptHistory{Untracked: true, Executions: []operation.ReceiptExecution{{Omitted: 2}}}}
	f := Frame{Text: plain}
	row := line(f, r, true)
	if row.Label != Kind("search", plain)+" · "+Status("succeeded", plain) || row.Started != "03-04 05:06:07" || row.Duration != diagnostic.DurationText(2*time.Second) || row.DetailTarget != "main" || row.Repository != "xggit" {
		t.Error("row", row)
	}
	if row.Omitted != "未保留 2 条收据" || !row.Untracked || !row.TaskOverflow || row.StateOmitted || row.HasCommand || row.Tasks[0].Label != "#3 "+Task("file", plain)+" · "+Outcome("canceled", plain) {
		t.Error("details", row)
	}
	r.Receipts.Executions[0].Omitted = 0
	expect(t, "nothing omitted", line(f, r, true).Omitted, "")
	// A running operation counts from its start until now.
	r.Status, r.Finished, r.Started = "running", time.Time{}, time.Now().Add(-time.Hour)
	if got := line(f, r, false).Duration; got == diagnostic.DurationText(0) {
		t.Error("duration", got)
	}
}

func TestTopOfTheListIsAPosition(t *testing.T) {
	h, _, _ := drawn(t)
	h.engine.State = h.engine.State.withPosition(stdwidgets.ListPosition{Row: 3})
	if err := h.engine.Install(operationsview.Reading{Version: h.engine.State.version}); err != nil || h.engine.State.position.Row != 0 {
		t.Error(err, h.engine.State)
	}
}

func TestRedoIsACommandOfItsOwn(t *testing.T) {
	h, _, _ := drawn(t)
	f := h.frame()
	f.Redo = operationsview.Inverse{Label: "forward", Token: "u1", Enabled: true}
	p := h.engine.Panel(h, f)
	a := p.used(operationsview.Redo)
	a.Inverse = "u1"
	if got, err := h.engine.Resolve(h, p, a); err != nil || got.Command != "history.redo" || got.Step != "forward" {
		t.Error(got, err)
	}
}

// Opening a record is an operation too. It must not push the opened one away.
func TestRecordsOfOpeningOnesGoLast(t *testing.T) {
	h := newHost()
	first := h.record("search", "main", "succeeded")
	look := h.record("operations-control", "", "succeeded")
	h.store.Command(look, selectCommand, "button", "r", nil, 0)
	last := h.record("search", "dev", "succeeded")
	h.show(SavedHistory{})
	expectList(t, "order", h.listed(), []string{last, first, look})
	h.show(SavedHistory{ActionFilter: " "})
	expectList(t, "order while searching", h.listed(), []string{last, look, first})
	failed := h.record("operations-control", "", "failed")
	h.store.Command(failed, selectCommand, "button", "r", nil, 0)
	h.show(SavedHistory{})
	expectList(t, "a failed one", h.listed(), []string{failed, last, first, look})
}

func TestNoticeOfAStepStaysUntilSomethingHappens(t *testing.T) {
	h, _, _ := drawn(t)
	f := h.frame()
	f.Owner = "xggit"
	notice := func() string { return h.engine.Panel(h, f).Model.Values().Notice }
	expect(t, "before", notice(), "")
	h.engine.Undone(h, "back")
	expect(t, "done", notice(), "已完成 · back")
	f.Notice = "why not"
	expect(t, "another notice", notice(), "why not")
	f.Notice, f.Owner = "", ""
	expect(t, "no repository", notice(), "")
	f.Owner = "xggit"
	h.record("search", "x", "failed")
	expect(t, "later", notice(), "")
}

func TestColorsFollowWhatBecameOfAnOperation(t *testing.T) {
	c := Colors{Running: ui.Hex("#000001"), Failed: ui.Hex("#000002"), Partial: ui.Hex("#000003"), Succeeded: ui.Hex("#000004"), Other: ui.Hex("#000005")}
	for status, want := range map[string]ui.Color{"running": c.Running, "failed": c.Failed, "partial": c.Partial, "interrupted": c.Partial, "succeeded": c.Succeeded, "canceled": c.Other} {
		expect(t, status, c.of(status), want)
	}
}

func TestInverseLabelsAndReasonsBelongToTheOfferedDirection(t *testing.T) {
	text := func(s string) string { return s }
	step := InverseStep{Kind: "favorite", Favorite: Favorite{Label: "main"}}
	added := step.View(false, "window:1", "token", "", text)
	step.WasStarred = true
	removed := step.View(true, "window:2", "other", "blocked", text)
	if !added.Enabled || added.Token != "token" || added.Identity != "window:1:undo" || removed.Identity != "window:2:redo" || removed.Enabled || removed.Reason != "blocked" ||
		added.Label != "撤销 · "+Kind("favorite-add", text)+" · main" || removed.Label != "重做 · "+Kind("favorite-remove", text)+" · main" {
		t.Fatal(added, removed)
	}
	step = InverseStep{Kind: "filter"}
	if v := step.View(false, "", "", "", text); v.Label != "撤销 · "+Kind("filter", text) {
		t.Fatal(v)
	}
	step.Grouped, step.Group, step.Remaining, step.Total = true, "batch", 2, 3
	if v := step.View(true, "", "", "", text); v.Label != "重做 · batch · 2/3" {
		t.Fatal(v)
	}
	ready := func(redo bool) (string, string) {
		if redo {
			return "filter", "redo blocked"
		}
		return "", "empty"
	}
	if UndoNotice("stopped", nil) != "stopped" || UndoNotice("", ready) != "redo blocked" || UndoNotice("", func(bool) (string, string) { return "", "empty" }) != "" {
		t.Fatal("notice precedence")
	}
}

func TestOperationsInputAndSourceChecksPrecedeInverseValidation(t *testing.T) {
	if err := CheckInput("operations/filter"); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"", "other", "diagnostic/query"} {
		if err := CheckInput(key); err == nil || err.Error() != "未知操作历史输入" {
			t.Fatal(key, err)
		}
	}
	for _, source := range []string{"button", "internal", "menu"} {
		if err := CheckSource(source); err != nil {
			t.Fatal(source, err)
		}
	}
	for _, source := range []string{"", "script", "shortcut"} {
		if err := CheckSource(source); err == nil || err.Error() != "未知操作历史事件来源" {
			t.Fatal(source, err)
		}
	}
}
