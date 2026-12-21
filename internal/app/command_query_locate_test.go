package app

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"xggit/internal/automation"
)

// The status endpoint and the frame must describe the same instant. Do not
// drain pending callback(s) between reading them, especially during debounce.
func (f queryFixture) locateState(t *testing.T) cliUIView {
	t.Helper()
	data := cliUICall(t, f.app, f.req, "state", automation.UIRequest{Include: []string{"search", "find", "actions"}}, "")
	var v cliUIView
	if err := json.Unmarshal(data, &v); err != nil || v.Find == nil || v.Search == nil {
		t.Fatalf("missing state: %s (%v)", data, err)
	}
	return v
}

func (f queryFixture) find(t *testing.T, request automation.UIFindRequest) cliUIFindView {
	t.Helper()
	v := f.locateState(t)
	before := len(f.app.commands.order)
	r := f.call(t, "cli.ui.find", automation.UIRequest{View: v.Find.ViewToken, Find: &request}, 5000, "")
	f.command(t, before, "history.find")
	var result cliUIFindView
	if err := json.Unmarshal(r.Data, &result); err != nil || !r.Ready {
		t.Fatalf("incomplete find response %s: %v", r.Data, err)
	}
	return result
}

// The list result can be observed before the detail requested by the same
// command arrives. Control those deliveries without relying on Git latency.
func TestCommandQueryFilterDetailDelivery(t *testing.T) {
	f := newQueryFixture(t)
	a, p := f.app, f.page
	readRun(t, a, f.wait, "history.filters.clear", uiCommandArgs{})
	first := p.commit.Parents[0]
	hit := f.find(t, automation.UIFindRequest{Action: "set", Expr: uiText("/message First")})
	before, ticket := len(a.commands.order), automation.NewCallID()
	cliUICall(t, a, f.req, "find", automation.UIRequest{
		View: hit.ViewToken, Operation: ticket, Find: &automation.UIFindRequest{Action: "convert"},
	}, "")
	for p.historyJob.busy {
		fileSelectionApply(t, f.queue)
	}
	var receipt cliUIFindView
	data := cliUICall(t, a, f.req, "find.result", automation.UIRequest{Operation: ticket}, "")
	pending := f.locateState(t)
	if json.Unmarshal(data, &receipt) != nil || receipt.Scope != "filter" || receipt.Status != "complete" || receipt.Count != 1 ||
		pending.Readiness != "loading" || pending.Selected == nil || pending.Selected.Commit != first ||
		receipt.ViewToken != pending.Find.ViewToken || !p.detailJob.busy || len(a.commands.order) != before+1 ||
		mustUICommandResult(t, a, a.commands.order[before]).Status != "accepted" {
		t.Fatalf("filter and detail readiness were conflated: %s, page %s", data, pending.Readiness)
	}
	// Freeze the next edit exactly as the local adapter does without an
	// explicit guard, then deliver the previous detail before admission.
	req := f.req
	req.Method = "cli.ui.find"
	req.Arguments = mustJSON(automation.UIRequest{Find: &automation.UIFindRequest{Scope: "filter", Action: "set", Expr: uiText("/message Second")}})
	if failure := a.prepareLocalRequest(&req); failure.Error != nil {
		t.Fatal(failure.Error)
	}
	edit, err := automation.DecodeUIRequest(req)
	if err != nil || edit.View == "" || edit.View != receipt.ViewToken {
		t.Fatal("implicit search token differs from the observed one", err)
	}
	index := p.historyIndex
	f.command(t, before, "history.search")
	ready := f.locateState(t)
	if ready.Readiness != "ready" || ready.Displayed == nil || ready.Displayed.Commit != first ||
		p.historyIndex != index || ready.Find.ViewToken == edit.View {
		t.Fatal("detail delivery lost the filtered list or left its old view valid")
	}
	checkpoint := queryCheckpoint(p)
	if r := a.executeCLIUI(req, edit); r.Error == nil || r.Error.Code != "view_changed" ||
		len(a.commands.order) != before+1 || queryCheckpoint(p) != checkpoint {
		t.Fatal("stale filter edit must stop before execution", r.Error)
	}
}

func TestCommandQueryLocateTransitions(t *testing.T) {
	f := newQueryFixture(t)
	a, p := f.app, f.page
	readRun(t, a, f.wait, "history.filters.clear", uiCommandArgs{})
	newest, oldest := p.repo.Head, p.commit.Parents[0]
	selection := p.displayedReading()
	var frame historyFrame
	model := ui.NewTester(func(c *ui.Context) { frame = a.projectHistory(c, a.current(), p) }, 1100, 500)
	check := func(status string, count, index int, target string, canStep bool) {
		t.Helper()
		model.Frame()
		roots, before := len(a.commands.order), queryCheckpoint(p)
		view := f.locateState(t)
		native := frame.model.Values()
		find := view.Find
		locate := view.Search["locate"].(map[string]any)
		core := f.pageState(t).HistorySearch
		if find.Mode != "locate" || !native.LocateMode || find.Status != status || locate["status"] != status || locate["complete"] != (status == "complete") ||
			core == nil || find.Incomplete != core.Incomplete || find.Incomplete != (status != "complete") ||
			(core.SyntaxHint != "") != (status == "invalid") || core.Stopped != (status == "canceled") ||
			(core.Failure != "") != (status == "failed") {
			t.Fatalf("expected %s, find=%+v search=%v core=%+v", status, find, locate, core)
		}
		if find.Count != count || find.Index != index || locate["matchCount"] != float64(count) || locate["currentIndex"] != float64(index) || native.FindTarget != target ||
			(find.Target != nil) != (target != "") || find.Target != nil && find.Target.Commit != target {
			t.Fatalf("%s: expected %d/%d target=%q, got %+v and %q", status, index, count, target, find, native.FindTarget)
		}
		searchTarget, _ := locate["currentTarget"].(map[string]any)
		if target == "" && locate["currentTarget"] != nil || target != "" && searchTarget["commit"] != target {
			t.Fatalf("search.locate.currentTarget = %v, want %q", locate["currentTarget"], target)
		}
		if len(native.Navigation) != 1 || native.Search.Disabled == canStep || native.Navigation[0].Disabled == canStep {
			t.Fatalf("%s: wrong next/previous availability", status)
		}
		if status == "complete" && index > 0 && native.FindStatus != fmt.Sprintf("%d / %d", index, count) {
			t.Fatalf("wrong displayed count %q", native.FindStatus)
		}
		if status == "running" && native.ProgressAction.Label != frame.tr("取消定位") ||
			(status == "canceled" || status == "failed") && native.ProgressAction.Label != frame.tr("重试") {
			t.Fatalf("%s: missing progress control %q", status, native.ProgressAction.Label)
		}
		if len(a.commands.order) != roots || before != queryCheckpoint(p) || p.displayedReading() != selection || p.commit.OID != newest {
			t.Fatal("locating or observing changed the selected commit, detail, or recorded another command")
		}
	}
	readRun(t, a, f.wait, "history.find", uiCommandArgs{Mode: "locate", Query: uiText("Reading Fixture")})
	check("running", 2, 0, "", true)
	readRun(t, a, f.wait, "history.find", uiCommandArgs{Mode: "cancel"})
	check("canceled", 2, 0, "", false)
	blocked := func(code string) {
		t.Helper()
		v := f.locateState(t)
		before, roots := queryCheckpoint(p), len(a.commands.order)
		f.call(t, "cli.ui.find", automation.UIRequest{View: v.Find.ViewToken, Find: &automation.UIFindRequest{Action: "next"}}, 0, code)
		if before != queryCheckpoint(p) || len(a.commands.order) != roots {
			t.Fatalf("%s changed the page", code)
		}
	}
	blocked("search_canceled")
	if result := f.find(t, automation.UIFindRequest{Action: "retry"}); result.Count != 2 || result.Status != "complete" {
		t.Fatal(result)
	}
	check("complete", 2, 0, "", true)
	tt := ui.NewTester(a.view, 1100, 740)
	settleKeyboard(tt)
	before := len(a.commands.order)
	if err := tt.Click("下一个命中"); err != nil {
		t.Fatal(err)
	}
	f.command(t, before, "history.find")
	check("complete", 2, 1, newest, true)
	for _, key := range []struct {
		mods  ui.Modifiers
		index int
		id    string
	}{{ui.Shift, 2, oldest}, {0, 1, newest}} {
		before = len(a.commands.order)
		tt.Key(key.mods, ui.KeyF3)
		settleKeyboard(tt)
		f.command(t, before, "history.find")
		check("complete", 2, key.index, key.id, true)
	}
	for _, step := range []struct {
		direction string
		index     int
		id        string
	}{
		{"previous", 2, oldest}, {"next", 1, newest},
	} {
		r := f.find(t, automation.UIFindRequest{Action: step.direction})
		if r.Target == nil || r.Target.Commit != step.id || r.Index != step.index {
			t.Fatalf("%s: %+v", step.direction, r)
		}
		check("complete", 2, step.index, step.id, true)
	}
	readRun(t, a, f.wait, "history.find", uiCommandArgs{Mode: "locate", Query: uiText("/message Second AND")})
	check("invalid", 2, 1, newest, false)
	blocked("search_invalid")
	readRun(t, a, f.wait, "history.find", uiCommandArgs{Mode: "locate", Query: uiText("/message Second")})
	deadline := time.After(5 * time.Second)
	for f.locateState(t).Find.Status == "running" {
		select {
		case fn := <-f.queue:
			fn()
		case <-deadline:
			t.Fatal("locate did not finish")
		}
	}
	check("complete", 1, 0, "", true)
	f.find(t, automation.UIFindRequest{Action: "set", Expr: uiText("/message absent")})
	check("complete", 0, 0, "", false)
	f.find(t, automation.UIFindRequest{Action: "set", Expr: uiText("/regex /hash [")})
	check("failed", 0, 0, "", false)
	blocked("search_failed")
}

func TestCommandQueryEmptyLocateDoesNotMove(t *testing.T) {
	f := newQueryFixture(t)
	a, p := f.app, f.page
	f.find(t, automation.UIFindRequest{Action: "set", Query: uiText("missing term")})
	var frame historyFrame
	tt := ui.NewTester(func(c *ui.Context) { frame = a.projectHistory(c, a.current(), p) }, 920, 480)
	tt.Frame()
	v := frame.model.Values()
	if !v.Search.Disabled || len(v.Navigation) != 1 || !v.Navigation[0].Disabled || v.FindTarget != "" {
		t.Fatal("enabled navigation without hits")
	}
	keys := ui.NewTester(a.view, 1100, 740)
	settleKeyboard(keys)
	before, serial, reader := queryCheckpoint(p), p.historyRevealSerial, p.displayedReading()
	for _, mod := range []ui.Modifiers{0, ui.Shift} {
		roots := len(a.commands.order)
		keys.Key(mod, ui.KeyF3)
		settleKeyboard(keys)
		if len(a.commands.order) != roots {
			f.command(t, roots, "history.find")
		}
		if queryCheckpoint(p) != before || p.historyRevealSerial != serial || p.displayedReading() != reader {
			t.Fatalf("zero-hit shortcut changed checkpoint=%t reveal=%t reader=%t", queryCheckpoint(p) != before, p.historyRevealSerial != serial, p.displayedReading() != reader)
		}
	}
	for _, direction := range []string{"next", "previous"} {
		r := f.find(t, automation.UIFindRequest{Action: direction})
		if r.Status != "complete" || r.Count != 0 || r.Index != 0 || r.Target != nil || queryCheckpoint(p) != before || p.historyRevealSerial != serial || p.displayedReading() != reader {
			t.Fatalf("zero-hit %s produced a destination or moved the reader: %+v", direction, r)
		}
	}
}
