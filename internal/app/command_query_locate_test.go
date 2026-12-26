package app

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"
	"xggit/internal/feature/history"

	"github.com/egoist/mygo/ui"
	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
)

// The status endpoint and the frame must describe the same instant. Do not
// drain pending callback(s) between reading them, especially during debounce.
func (f queryFixture) locateState(t *testing.T) cliUIView {
	t.Helper()
	data := cliUICall(t, f.app, f.req, "state", automation.UIRequest{Include: []string{"search", "find", "actions"}}, "")
	var v cliUIView
	if err := json.Unmarshal(data, &v); err != nil || v.Find == nil || v.Search == nil ||
		v.Search["viewToken"] != v.Find.ViewToken || v.Find.ViewToken != "" && v.Find.ViewToken == v.View {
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
	for _, source := range []string{"implicit", "receipt", "search", "find"} {
		t.Run(source, func(t *testing.T) { checkFilterDetailDelivery(t, source) })
	}
}

func checkFilterDetailDelivery(t *testing.T, source string) {
	f := newQueryFixture(t)
	a, p := f.app, f.page
	readRun(t, a, f.wait, "history.filters.clear", cmdexec.Args{})
	first, second := p.commit.Parents[0], p.commit.OID
	hit := f.find(t, automation.UIFindRequest{Action: "set", Expr: cmdexec.Text("/message First")})
	before, ticket := len(a.commands.order), automation.NewCallID()
	cliUICall(t, a, f.req, "find", automation.UIRequest{
		View: hit.ViewToken, Operation: ticket, Find: &automation.UIFindRequest{Action: "convert"},
	}, "")
	for p.primaryJob.Busy {
		fileSelectionApply(t, f.queue)
	}
	var receipt cliUIFindView
	data := cliUICall(t, a, f.req, "find.result", automation.UIRequest{Operation: ticket}, "")
	pending := f.locateState(t)
	if json.Unmarshal(data, &receipt) != nil || receipt.Scope != "filter" || receipt.Status != "complete" || receipt.Count != 1 ||
		pending.Readiness != "loading" || pending.Selected == nil || pending.Selected.Commit != first ||
		receipt.ViewToken != pending.Find.ViewToken || !p.detailJob.Busy || len(a.commands.order) != before+1 ||
		mustUICommandResult(t, a, a.commands.order[before]).Status != "accepted" {
		t.Fatalf("filter and detail readiness were conflated: %s, page %s", data, pending.Readiness)
	}
	// Both local shorthand and the explicit guards are frozen before
	// delivery. No fresh token may be substituted at dispatch.
	var token string
	switch source {
	case "receipt":
		token = receipt.ViewToken
	case "search":
		token = pending.Search["viewToken"].(string)
	case "find":
		token = pending.Find.ViewToken
	}
	req := f.req
	req.Method = "cli.ui.find"
	req.Arguments = mustJSON(automation.UIRequest{View: token, Find: &automation.UIFindRequest{Scope: "filter", Action: "set", Expr: cmdexec.Text("/message Second")}})
	if failure := a.prepareLocalRequest(&req); failure.Error != nil {
		t.Fatal(failure.Error)
	}
	edit, err := automation.DecodeUIRequest(req)
	if err != nil || edit.View == "" || edit.View != receipt.ViewToken {
		t.Fatal("implicit search token differs from the observed one", err)
	}
	index, rows, selection := p.historyIndex, historyProjectionToken(p), historySelectionToken(p)
	f.command(t, before, "history.search")
	if source == "search" || source == "find" {
		// The first frame may initialize metadata for an already complete
		// list. Running the application without a window must agree.
		tt := ui.NewTester(func(c *ui.Context) { a.advanceHistoryWorkers(c); a.historyView(c, a.current(), p) }, 1100, 520)
		tt.Frame()
	}
	ready := f.locateState(t)
	if ready.Readiness != "ready" || ready.Displayed == nil || ready.Displayed.Commit != first ||
		p.historyIndex != index || historyProjectionToken(p) != rows || historySelectionToken(p) != selection ||
		ready.View == pending.View || ready.Find.ViewToken != edit.View {
		t.Fatalf("detail must change only the page guard: page changed=%t find changed=%t rows changed=%t selection changed=%t",
			ready.View != pending.View, ready.Find.ViewToken != edit.View, historyProjectionToken(p) != rows, historySelectionToken(p) != selection)
	}
	var settled cliUIFindView
	data = cliUICall(t, a, f.req, "find.result", automation.UIRequest{Operation: ticket}, "")
	if json.Unmarshal(data, &settled) != nil || settled.ViewToken != edit.View || settled.Count != receipt.Count || len(a.commands.order) != before+1 {
		t.Fatal("reading the original receipt changed or replayed the filter")
	}
	f.call(t, "cli.object", automation.ObjectRequest{Action: "open", URI: "xggit://ui/history/next", View: pending.View}, 0, "view_changed")
	r := a.executeCLIUI(req, edit)
	if r.Error != nil {
		t.Fatal("detail delivery invalidated an unchanged filter", r.Error)
	}
	f.command(t, before+1, "history.search")
	if p.timeline.Len() != 1 || p.timeline.ID(0) != second || p.commit.OID != second || f.locateState(t).Find.ViewToken == edit.View {
		t.Fatal("guarded edit did not replace the filtered list exactly once")
	}
	if stale := a.executeCLIUI(req, edit); stale.Error == nil || stale.Error.Code != "view_changed" || len(a.commands.order) != before+2 {
		t.Fatal("reusing the original guard after a real filter change must fail", stale.Error)
	}
}

func TestCommandQueryLocateTransitions(t *testing.T) {
	f := newQueryFixture(t)
	a, p := f.app, f.page
	readRun(t, a, f.wait, "history.filters.clear", cmdexec.Args{})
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
		action := map[string]string{"running": "cancel", "canceled": "retry", "failed": "retry"}[status]
		if find.Mode != "locate" || !native.LocateMode || find.Status != status || locate["status"] != status || locate["complete"] != (status == "complete") ||
			core == nil || core.LocateStatus != status || core.LocateAction != action || find.Incomplete != core.Incomplete || find.Incomplete != (status != "complete") ||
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
		// The command result outlives the projection. A caller must not be
		// able to edit a condition shared with a running Git task.
		if len(core.Locate) > 0 {
			original := core.Locate[0]
			core.Locate[0].Text = "changed by observer"
			if p.historyLocate().terms[0] != original {
				t.Fatal("the internal query exposed mutable search terms")
			}
		}
		retry := status == "canceled" || status == "failed"
		if find.CanRetry != retry || (locate["canRetry"] == true) != retry || find.Error != "" ||
			status == "running" && native.ProgressAction.Label != frame.tr("取消定位") ||
			retry && native.ProgressAction.Label != frame.tr("重试") ||
			!retry && status != "running" && native.ProgressAction.Key != "" {
			t.Fatalf("%s: progress control %q, find=%+v search=%v", status, native.ProgressAction.Label, find, locate)
		}
		if len(a.commands.order) != roots || before != queryCheckpoint(p) || p.displayedReading() != selection || p.commit.OID != newest {
			t.Fatal("locating or observing changed the selected commit, detail, or recorded another command")
		}
	}
	readRun(t, a, f.wait, "history.find", cmdexec.Args{Mode: "locate", Query: cmdexec.Text("Reading Fixture")})
	check("running", 2, 0, "", true)
	readRun(t, a, f.wait, "history.find", cmdexec.Args{Mode: "cancel"})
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
	readRun(t, a, f.wait, "history.find", cmdexec.Args{Mode: "locate", Query: cmdexec.Text("/message Second AND")})
	check("invalid", 2, 1, newest, false)
	blocked("search_invalid")
	readRun(t, a, f.wait, "history.find", cmdexec.Args{Mode: "locate", Query: cmdexec.Text("/message Second")})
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
	f.find(t, automation.UIFindRequest{Action: "set", Expr: cmdexec.Text("/message absent")})
	check("complete", 0, 0, "", false)
	f.find(t, automation.UIFindRequest{Action: "set", Expr: cmdexec.Text("/regex /hash [")})
	check("failed", 0, 0, "", false)
	blocked("search_failed")
	seq, serial := p.scan.task.Seq, p.historyRevealSerial
	if again := f.find(t, automation.UIFindRequest{Action: "retry"}); again.Status != "failed" || !again.CanRetry ||
		again.Error == "" || again.Target != nil || p.scan.task.Seq == seq || p.historyRevealSerial != serial {
		t.Fatalf("a failed retry must report its own failure without movement: %+v", again)
	}
	check("failed", 0, 0, "", false)
}

func TestCommandQueryEmptyLocateDoesNotMove(t *testing.T) {
	f := newQueryFixture(t)
	a, p := f.app, f.page
	f.find(t, automation.UIFindRequest{Action: "set", Query: cmdexec.Text("missing term")})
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
			t.Fatal("zero-hit F3 issued a command while both buttons were disabled")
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

// Exercise the command without the CLI adapter as well. A rejected action
// must never supersede another client's receipt, a pending jump or a wake.
func (f queryFixture) rejectLocate(t *testing.T, action, code string) {
	t.Helper()
	a, p := f.app, f.page
	v := f.locateState(t)
	before, roots := queryCheckpoint(p), len(a.commands.order)
	revision, intent, seq := p.historyFindRevision, p.historyFindIntent, p.scan.task.Seq
	receipt, guard, wake := a.automation.ui.search, a.automation.ui.findRevision, a.historyWake
	step, pending, reveal := p.scan.tracking.Step(), p.scan.tracking.Pending(), p.historyRevealSerial
	cliUICall(t, a, f.req, "find", automation.UIRequest{
		View: v.Find.ViewToken, Find: &automation.UIFindRequest{Action: action},
	}, code)
	args := cmdexec.Args{Mode: action}
	if action == "next" || action == "previous" {
		args = cmdexec.Args{Direction: action}
	}
	r := a.ExecuteUICommand(a.pageCommandRequest("history.find", string(cmdexec.EncodeArgs(args))))
	if r.Status != "rejected" || r.Error == nil || r.Error.Code != code {
		t.Fatalf("%s in %v: expected %s, got %s %v", action, v.Search["locate"], code, r.Status, r.Error)
	}
	if before != queryCheckpoint(p) || roots != len(a.commands.order) || revision != p.historyFindRevision ||
		intent != p.historyFindIntent || seq != p.scan.task.Seq || receipt != a.automation.ui.search ||
		guard != a.automation.ui.findRevision || wake != a.historyWake || step != p.scan.tracking.Step() ||
		pending != p.scan.tracking.Pending() || reveal != p.historyRevealSerial {
		t.Fatalf("rejected %s changed the page, execution, receipt or scan", action)
	}
}

func TestCommandQueryLocateAdmission(t *testing.T) {
	for _, tc := range []struct{ state, action string }{
		{"inactive", "next"}, {"inactive", "cancel"}, {"inactive", "retry"},
		{"empty", "cancel"}, {"empty", "retry"}, {"complete", "cancel"}, {"complete", "retry"},
		{"running", "retry"}, {"canceled", "cancel"}, {"failed", "cancel"},
		{"invalid", "cancel"}, {"invalid", "retry"},
	} {
		t.Run(tc.state+"/"+tc.action, func(t *testing.T) {
			f := newQueryFixture(t)
			run := func(args cmdexec.Args) { readRun(t, f.app, f.wait, "history.find", args) }
			status := tc.state
			switch status {
			case "inactive":
				run(cmdexec.Args{Mode: "filter"})
			case "empty":
				run(cmdexec.Args{Mode: "clear"})
				status = "complete"
			case "complete":
				f.find(t, automation.UIFindRequest{Action: "set", Query: cmdexec.Text("Second")})
			case "failed":
				f.find(t, automation.UIFindRequest{Action: "set", Expr: cmdexec.Text("/regex /hash [")})
			default:
				run(cmdexec.Args{Mode: "locate", Query: cmdexec.Text("Second")})
				if status == "running" {
					run(cmdexec.Args{Direction: "next"})
				} else {
					run(cmdexec.Args{Mode: "cancel"})
					if status == "invalid" {
						run(cmdexec.Args{Mode: "locate", Query: cmdexec.Text("/message Second AND")})
					}
				}
			}
			if loc := f.locateState(t).Search["locate"].(map[string]any); loc["status"] != status {
				t.Fatalf("wanted %s, got %v", status, loc)
			}
			code := "invalid_arguments"
			if tc.action == "next" {
				code = "locate_disabled"
			}
			f.rejectLocate(t, tc.action, code)
		})
	}
}

func TestCommandQueryLocateDraftMasksOldActions(t *testing.T) {
	f := newQueryFixture(t)
	a, p := f.app, f.page
	var frame historyFrame
	tt := ui.NewTester(func(c *ui.Context) { frame = a.projectHistory(c, a.current(), p) }, 1100, 500)
	run := func(args cmdexec.Args) { readRun(t, a, f.wait, "history.find", args) }
	check := func() {
		t.Helper()
		tt.Frame()
		native, core, view := frame.model.Values(), f.pageState(t).HistorySearch, f.locateState(t)
		loc := view.Search["locate"].(map[string]any)
		if view.Find.Status != "invalid" || !view.Find.Incomplete || view.Find.CanRetry || loc["status"] != "invalid" ||
			!core.Incomplete || core.SyntaxHint == "" || loc["error"] != core.SyntaxHint || core.Stopped || core.Failure != "" ||
			native.ProgressAction.Key != "" || native.Progress != "" || !native.Search.Disabled || native.SyntaxHint == "" {
			t.Fatalf("old action visible behind invalid draft: %q %+v %v", native.ProgressAction.Label, core, loc)
		}
		f.rejectLocate(t, "next", "search_invalid")
	}
	run(cmdexec.Args{Mode: "locate", Query: cmdexec.Text("Second")})
	run(cmdexec.Args{Mode: "cancel"})
	run(cmdexec.Args{Query: cmdexec.Text("/message Second AND")})
	check()
	run(cmdexec.Args{Query: cmdexec.Text("Second")})
	if view := f.locateState(t); !view.Find.CanRetry || view.Find.Status != "canceled" {
		t.Fatal("returning to the same terms lost cancellation", view.Find)
	}
	f.find(t, automation.UIFindRequest{Action: "set", Expr: cmdexec.Text("/regex /hash [")})
	run(cmdexec.Args{Query: cmdexec.Text("/message Second AND")})
	check()
	run(cmdexec.Args{Mode: "clear"})
	run(cmdexec.Args{Query: cmdexec.Text("/message Second AND")})
	check()
}

// An index can be replaced by a page install before the next scheduler
// pass. Only user cancellation follows its terms across that boundary.
func TestCommandQueryLocateScanIdentity(t *testing.T) {
	f := newQueryFixture(t)
	a, p := f.app, f.page
	f.find(t, automation.UIFindRequest{Action: "set", Query: cmdexec.Text("Second")})
	var frame historyFrame
	tt := ui.NewTester(func(c *ui.Context) { frame = a.projectHistory(c, a.current(), p) }, 1100, 500)
	check := func(status, label string, step bool) {
		t.Helper()
		tt.Frame()
		native, core, v := frame.model.Values(), f.pageState(t).HistorySearch, f.locateState(t)
		loc := v.Search["locate"].(map[string]any)
		bound := 0
		for _, b := range a.shortcutFrame().entries {
			if b.Command == "history.find" {
				bound++
			}
		}
		if v.Find.Status != status || loc["status"] != status || !v.Find.Incomplete || !core.Incomplete ||
			native.ProgressAction.Label != frame.tr(label) || native.Search.Disabled == step || (bound == 2) != step ||
			core.Stopped != (status == "canceled") || (core.Failure != "") != (status == "failed") ||
			v.Find.CanRetry != (label == "重试") || loc["termsTotal"] != nil && status == "running" {
			t.Fatalf("want %s, got button=%q bindings=%d core=%+v find=%+v search=%v", status, native.ProgressAction.Label, bound, core, v.Find, loc)
		}
	}
	p.scan.task.Err = "target read failed"
	check("failed", "重试", false)
	f.rejectLocate(t, "previous", "search_failed")
	p.scan.tracking = p.scan.tracking.WithIndex(nil).WithProgress(gitread.NewHistoryProgress(3))
	check("running", "取消定位", true)
	p.scan.tracking = history.Canceled(p.scan.tracking.Key()).WithProgress(p.scan.tracking.Progress())
	check("canceled", "重试", false)
	p.scan.tracking = history.Canceled("different terms").WithProgress(p.scan.tracking.Progress())
	check("running", "取消定位", true)
	readRun(t, a, f.wait, "history.find", cmdexec.Args{Direction: "next"})
	if p.scan.tracking.Step() != "next" || p.timeline.Find().Current != "" || p.scan.task.Err != "" || p.scan.tracking.Stopped() {
		t.Fatal("a stale scan blocked or satisfied a new step")
	}
}

func TestCommandQueryLocateRetryDuringFilter(t *testing.T) {
	f := newQueryFixture(t)
	a, p := f.app, f.page
	readRun(t, a, f.wait, "history.find", cmdexec.Args{Mode: "set", Query: cmdexec.Text("First")})
	readRun(t, a, f.wait, "history.find", cmdexec.Args{Direction: "next"})
	readRun(t, a, f.wait, "history.find", cmdexec.Args{Mode: "cancel"})
	view := f.locateState(t)
	before, ticket := len(a.commands.order), automation.NewCallID()
	cliUICall(t, a, f.req, "find", automation.UIRequest{
		View: view.Find.ViewToken, Operation: ticket,
		Find: &automation.UIFindRequest{Scope: "filter", Action: "set", Expr: cmdexec.Text("/message First")},
	}, "")
	if !p.primaryJob.Busy || !p.filterRunning {
		t.Fatal("expected pending filter")
	}
	view = f.locateState(t)
	core := f.pageState(t).HistorySearch
	var frame historyFrame
	ui.NewTester(func(c *ui.Context) { frame = a.projectHistory(c, a.current(), p) }, 1100, 500)
	native := frame.model.Values()
	if core.LocateStatus != "canceled" || core.LocateAction != "" || native.ProgressAction.Key != "" ||
		!native.Search.Disabled || view.Find.CanRetry || view.Search["locate"].(map[string]any)["canRetry"] == true {
		t.Fatal("retry offered during filter", core, view.Find, native.ProgressAction)
	}
	f.rejectLocate(t, "retry", "view_not_ready")
	f.rejectLocate(t, "next", "view_not_ready")
	f.command(t, before, "history.search")
	data := cliUICall(t, a, f.req, "find.result", automation.UIRequest{Operation: ticket}, "")
	var filter cliUIFindView
	view = f.locateState(t)
	if json.Unmarshal(data, &filter) != nil || filter.Scope != "filter" || filter.Status != "complete" ||
		filter.LocateStatus != "canceled" || filter.CanRetry || !view.Find.CanRetry ||
		view.Search["locate"].(map[string]any)["canRetry"] != true || f.pageState(t).HistorySearch.LocateAction != "retry" {
		t.Fatalf("retry attributed to wrong search: %s %+v", data, view.Find)
	}
	serial, selected := p.historyRevealSerial, p.displayedReading()
	r := f.find(t, automation.UIFindRequest{Action: "retry"})
	if r.Status != "complete" || r.Count != 1 || r.Target != nil || p.timeline.Find().Current != "" ||
		p.historyRevealSerial != serial || p.displayedReading() != selected {
		t.Fatal("retry replayed the canceled step or used the old range", r)
	}
}

func TestCommandQueryLocateQueuedDirection(t *testing.T) {
	f := newQueryFixture(t)
	a, p := f.app, f.page
	readRun(t, a, f.wait, "history.filters.clear", cmdexec.Args{})
	reader, oldest := p.displayedReading(), p.commit.Parents[0]
	readRun(t, a, f.wait, "history.find", cmdexec.Args{Mode: "set", Query: cmdexec.Text("Reading Fixture")})
	serial := p.historyRevealSerial
	var last string
	for _, dir := range []string{"next", "previous"} {
		v := f.locateState(t)
		before, ticket := len(a.commands.order), automation.NewCallID()
		cliUICall(t, a, f.req, "find", automation.UIRequest{
			View: v.Find.ViewToken, Operation: ticket, Find: &automation.UIFindRequest{Action: dir},
		}, "")
		f.command(t, before, "history.find")
		if p.scan.tracking.Step() != dir || p.historyRevealSerial != serial || p.timeline.Find().Current != "" {
			t.Fatal("partial hits moved the reader", dir)
		}
		if last != "" {
			cliUICall(t, a, f.req, "find.result", automation.UIRequest{Operation: last}, "view_changed")
		}
		last = ticket
	}
	roots := len(a.commands.order)
	res := f.call(t, "cli.ui.find.result", automation.UIRequest{Operation: last}, 5000, "")
	var moved cliUIFindView
	if json.Unmarshal(res.Data, &moved) != nil || !res.Ready || moved.Index != 2 || moved.Target == nil || moved.Target.Commit != oldest ||
		p.historyRevealSerial != serial+1 || p.historyRevealIndex != 1 || p.displayedReading() != reader || len(a.commands.order) != roots {
		t.Fatalf("expected one deferred move to the last result: %s", res.Data)
	}
	// A complete result must use the same wrap order and current row lookup.
	f.find(t, automation.UIFindRequest{Action: "next"})
	now := f.find(t, automation.UIFindRequest{Action: "previous"})
	if now.Index != moved.Index || now.Target == nil || now.Target.Commit != oldest || p.historyRevealIndex != 1 || p.displayedReading() != reader {
		t.Fatal("immediate step disagrees with the queued step", now)
	}
}
