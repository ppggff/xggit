package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"xggit/internal/feature/history"

	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/searchterm"

	"github.com/egoist/mygo/ui"
)

func TestCLIHistorySearchRoundTrip(t *testing.T) {
	t.Run("visible", func(t *testing.T) { testCLIHistorySearchRoundTrip(t, true) })
	t.Run("no frames", func(t *testing.T) { testCLIHistorySearchRoundTrip(t, false) })
}

func testCLIHistorySearchRoundTrip(t *testing.T, frames bool) {
	a, p, wait, original, _ := cliUIFixture(t)
	readRun(t, a, wait, "history.filters.clear", cmdexec.Empty{})
	readRun(t, a, wait, "history.find", historyMenuInput{Mode: "locate", Kind: "author", Query: cmdexec.Text("old")})
	readRun(t, a, wait, "history.find", historyMenuInput{Mode: "pin"})
	readRun(t, a, wait, "history.find", historyMenuInput{Mode: "filter"})
	req := original
	req.Local, req.Grant, req.Author = true, "", ""
	queue := make(chan func(), 128)
	a.uiPost = func(fn func()) { queue <- fn }
	t.Cleanup(a.stopHistoryWake)
	var tt *ui.Tester
	if frames {
		tt = ui.NewTester(func(c *ui.Context) { a.advanceHistoryWorkers(c) }, 900, 500)
	}
	call := func(method string, r any, ms int, want string) automation.Response {
		t.Helper()
		request := req
		request.Method, request.WaitMillis = method, ms
		request.Arguments, _ = json.Marshal(r)
		result := make(chan automation.Response, 1)
		go func() { result <- a.queryAutomation(t.Context(), request) }()
		tick := time.NewTicker(10 * time.Millisecond)
		defer tick.Stop()
		deadline := time.After(8 * time.Second)
		for {
			select {
			case f := <-queue:
				f()
			case <-tick.C:
				if frames {
					tt.Frame()
				}
			case <-deadline:
				t.Fatal("stalled", method, r)
			case v := <-result:
				if v.Error != nil && v.Error.Code != want || v.Error == nil && want != "" {
					t.Fatalf("%s %+v want %q error %+v data %s", method, r, want, v.Error, v.Data)
				}
				return v
			}
		}
	}
	run := func(scope, action, expr, target, join string) cliUIFindView {
		t.Helper()
		f := &automation.UIFindRequest{Scope: scope, Action: action, Target: target, Join: join}
		if expr != "" {
			f.Expr = &expr
		}
		roots := a.commands.Len()
		res := call("cli.ui.find", automation.UIRequest{Find: f}, 5000, "")
		var view cliUIFindView
		if !res.Ready || json.Unmarshal(res.Data, &view) != nil || action != "cancel" && view.Incomplete {
			t.Fatalf("%s %s: %s", scope, action, res.Data)
		}
		// A completed filter can still be loading its first commit's detail.
		// Settle the original execution before the next independent edit.
		// TestCommandQueryFilterDetailDelivery covers the intervening frame.
		if view.Scope == "filter" && view.Status == "complete" {
			if a.commands.Len() != roots+1 {
				t.Fatalf("%s: expected a single filter execution", action)
			}
			result := waitReadLifecycle(t, a, queue, mustUICommandResult(t, a, a.commands.RequestID(roots)))
			if result.Status != "completed" {
				t.Fatalf("%s: filter delivery %s %v", action, result.Status, result.Error)
			}
		}
		return view
	}
	expr := "/message First OR /message Second"
	// A short wait returns the partial result, then a new search invalidates its observer.
	pending := &automation.UIFindRequest{Action: "set", Query: cmdexec.Text("/message literal")}
	ticket := automation.NewCallID()
	early := call("cli.ui.find", automation.UIRequest{Find: pending, Operation: ticket}, 1, "")
	if early.Ready || searchterm.Of(p.timeline.Find())[0].Kind != "提交" {
		t.Fatal("literal or deadline", string(early.Data))
	}
	snapshot := call("cli.ui.find.result", automation.UIRequest{Operation: ticket}, 5000, "")
	if !snapshot.Ready || searchterm.Of(p.timeline.Find())[0].Kind != "提交" {
		t.Fatal(string(snapshot.Data))
	}
	first := run("", "set", expr, "", "")
	call("cli.ui.find.result", automation.UIRequest{Operation: ticket}, 0, "view_changed")
	if first.Count != 2 || first.Status != "complete" || len(searchterm.Of(p.timeline.Find())) != 2 {
		t.Fatal(first, p.timeline.Find())
	}
	// Discarding a filter must also restart locate on the still applied list.
	// Pump only owner callbacks here, without rendering or polling the CLI.
	if !frames {
		for _, status := range []string{"canceled", "failed"} {
			expr := "/message First"
			if status == "failed" {
				expr = "/regex /message ["
			}
			start := call("cli.ui.find", automation.UIRequest{Find: &automation.UIFindRequest{Scope: "filter", Action: "set", Expr: &expr}}, 0, "")
			if start.Ready || !p.primaryJob.Busy {
				t.Fatal("filter did not start", string(start.Data))
			}
			if status == "canceled" {
				run("filter", "cancel", "", "", "")
			}
			deadline := time.After(5 * time.Second)
			for p.primaryJob.Busy || p.historyLocate().Status == "running" {
				select {
				case f := <-queue:
					f()
				case <-deadline:
					t.Fatal("locate stalled after filter", status, p.historyLocate().Status)
				}
			}
			if p.historyFilter().Status != status || p.historyLocate().Status != "complete" || p.scan.tracking.Result().Len() != 2 || p.timeline.Len() != 2 || a.historyWake != nil {
				t.Fatal(status, p.historyFilter().Status, p.historyLocate().Status, p.scan.tracking.Result().Len(), p.timeline.Len())
			}
		}
	}
	filtered := run("filter", "set", "/author Reading", "", "")
	if filtered.Mode != "locate" || filtered.Scope != "filter" || filtered.LocateStatus != "complete" || !p.timeline.Find().Enabled || p.scan.tracking.Result() == nil || filtered.Count != 2 {
		t.Fatal("filter must preserve and wait for active locate", filtered, p.scan.tracking.Result() != nil)
	}
	afterFilter := call("cli.object", automation.ObjectRequest{Action: "read", URI: "xggit://ui/current", Include: []string{"search"}}, 0, "")
	if !strings.Contains(string(afterFilter.Data), filtered.ViewToken) {
		t.Fatal("stale filter receipt", filtered, string(afterFilter.Data))
	}
	old := p.timeline.Find()
	call("cli.ui.find", automation.UIRequest{Find: &automation.UIFindRequest{Action: "set", Expr: cmdexec.Text("/( First /or")}}, 0, "invalid_target")
	if p.timeline.Find() != old {
		t.Fatal("invalid expression mutated search")
	}
	next := run("", "next", "", "", "")
	if next.Index != 1 || next.Target == nil {
		t.Fatal(next)
	}
	call("cli.ui.find", automation.UIRequest{Find: &automation.UIFindRequest{Action: "next"}, View: first.ViewToken}, 0, "view_changed")
	v := call("cli.ui.find", automation.UIRequest{Find: &automation.UIFindRequest{Action: "set", Query: cmdexec.Text("Second")}}, 0, "")
	if v.Ready || !strings.Contains(string(v.Data), `"incomplete":true`) || len(searchterm.Of(p.timeline.Find())) != 1 || p.timeline.Find().Pinned != "" {
		t.Fatal(string(v.Data), p.timeline.Find())
	}
	checkCanceled := func(literal bool) {
		t.Helper()
		stop := run("", "cancel", "", "", "")
		if !p.scan.tracking.Stopped() || stop.Status != "canceled" || stop.Index != 0 || stop.Target != nil || literal && stop.Count != 1 {
			t.Fatal("missing canceled state", stop)
		}
		original, serial, row, receipt, roots := p.timeline.Find(), p.historyRevealSerial, p.historyRevealIndex, a.automation.ui.Search(), a.commands.Len()
		for _, direction := range []string{"next", "previous"} {
			for _, ms := range []int{0, 5000} {
				call("cli.ui.find", automation.UIRequest{View: stop.ViewToken, Find: &automation.UIFindRequest{Action: direction}}, ms, "search_canceled")
			}
			r := a.ExecuteUICommand(a.pageCommandRequest("history.find", string(cmdexec.EncodeArgs(tabExample{Direction: direction}))))
			if r.Status != "rejected" || r.Error == nil || r.Error.Code != "search_canceled" {
				t.Fatal("direct movement was not rejected", r.Status, r.Error)
			}
		}
		if p.timeline.Find() != original || p.historyRevealSerial != serial || p.historyRevealIndex != row || a.automation.ui.Search() != receipt || a.commands.Len() != roots || a.historyWake != nil || p.scan.task.Busy {
			t.Fatal("rejected navigation changed the cursor, scroll, receipt or task")
		}
		retry := run("", "retry", "", "", "")
		if retry.Status != "complete" || retry.Index != 0 || retry.Target != nil || retry.Count != 1 {
			t.Fatal("retry", retry)
		}
		if step := run("", "next", "", "", ""); step.Index != 1 || step.Target == nil {
			t.Fatal("retry did not enable navigation", step)
		}
	}
	checkCanceled(true)
	call("cli.ui.find", automation.UIRequest{Find: &automation.UIFindRequest{Action: "set", Expr: cmdexec.Text("/message Second")}}, 0, "")
	checkCanceled(false)
	if run("", "add", "/message First", "", "or").Count != 2 || len(searchterm.Of(p.timeline.Find())) != 2 {
		t.Fatal("replayed append")
	}
	if run("", "add", "/message First", "", "and").Count != 1 {
		t.Fatal("lost grouping")
	}
	run("", "group", "", "0:2", "")
	state := call("cli.object", automation.ObjectRequest{Action: "read", URI: "xggit://ui/current", Include: []string{"find", "search"}}, 0, "")
	if !strings.Contains(string(state.Data), `"target":"0:1:1"`) || !strings.Contains(string(state.Data), `"matchCount":1`) {
		t.Fatal(string(state.Data))
	}
	run("", "ungroup", "", "0:2:0", "")
	run("", "negate-group", "", "0:1:0", "")
	if run("", "remove-group", "", "0:1:0", "").Count != 1 {
		t.Fatal("remove-group")
	}
	if run("", "replace", "/message Second", "0", "").Count != 1 {
		t.Fatal("replace")
	}
	run("", "clear", "", "", "")
	if len(searchterm.Of(p.timeline.Find())) != 0 {
		t.Fatal("clear")
	}
	bad := call("cli.ui.find", automation.UIRequest{Find: &automation.UIFindRequest{Action: "set", Expr: cmdexec.Text("/regex /hash [")}}, 5000, "")
	if !bad.Ready || !strings.Contains(string(bad.Data), `"status":"failed"`) || !strings.Contains(string(bad.Data), `"canRetry":true`) {
		t.Fatal("failed scan", string(bad.Data))
	}
	failedReceipt := a.automation.ui.Search()
	for _, direction := range []string{"previous", "next"} {
		call("cli.ui.find", automation.UIRequest{Find: &automation.UIFindRequest{Action: direction}}, 5000, "search_failed")
	}
	if a.automation.ui.Search() != failedReceipt || p.historyLocate().Status != "failed" {
		t.Fatal("movement replaced failed search")
	}
	run("", "set", "/message First", "", "")
	run("", "convert", "", "", "")
	if p.timeline.Find().Enabled || p.timeline.Len() != 1 || p.timeline.Commits()[0].Subject() != "First" {
		t.Fatal("convert", p.timeline.Query())
	}
	run("filter", "set", "/message Second", "", "")
	if p.timeline.Len() != 1 || p.timeline.Commits()[0].Subject() != "Second" {
		t.Fatal("filter set", p.timeline.Query())
	}
	run("filter", "add", "/message First", "", "or")
	if p.timeline.Len() != 2 || len(p.timeline.Query().Terms()) != 2 {
		t.Fatal("filter add", p.timeline.Query())
	}
	run("filter", "join", "", "1", "and")
	if p.timeline.Len() != 0 {
		t.Fatal("join")
	}
	run("filter", "exclude", "", "1", "")
	if p.timeline.Len() != 1 {
		t.Fatal("exclude")
	}
	run("filter", "remove", "", "1", "")
	if len(p.timeline.Query().Terms()) != 1 {
		t.Fatal("remove")
	}
	run("filter", "clear", "", "", "")
	if p.timeline.Query().Text != "" || p.timeline.Len() != 2 {
		t.Fatal("filter clear", p.timeline.Query())
	}
	// Cancel an admitted filter before dispatching its Git completion.
	v = call("cli.ui.find", automation.UIRequest{Find: &automation.UIFindRequest{Scope: "filter", Action: "set", Expr: cmdexec.Text("/message First")}}, 0, "")
	if v.Ready || !p.primaryJob.Busy {
		t.Fatal("expected pending filter", string(v.Data))
	}
	run("filter", "cancel", "", "", "")
	if p.queries.Failed() == nil || p.queries.Failed().Status != "interrupted" {
		t.Fatal("missing interrupted query", p.queries.Failed())
	}
	run("filter", "retry", "", "", "")
	if p.timeline.Len() != 1 || p.timeline.Commits()[0].Subject() != "First" {
		t.Fatal("wrong retry", p.timeline.Query())
	}
	// Background actions control the same page generation as the floating status.
	frames = false
	p.enrich = historyEnrichment{state: history.Enrich(p.historyIndex, history.Background{Started: time.Now(), Generation: 5, Total: 1}, history.Messages{})}
	for _, action := range []string{"pause", "hide", "resume"} {
		v = call("cli.ui.find", automation.UIRequest{Find: &automation.UIFindRequest{Scope: "background", Action: action}}, 0, "")
		if !v.Ready || !strings.Contains(string(v.Data), `"background"`) {
			t.Fatal(string(v.Data))
		}
	}
	p.enrich.state = p.enrich.state.Failed(context.DeadlineExceeded, time.Now())
	call("cli.ui.find", automation.UIRequest{Find: &automation.UIFindRequest{Scope: "background", Action: "retry"}}, 0, "")
	if p.enrich.state.Progress().Failure != "" || !p.enrich.state.Progress().Retry.IsZero() {
		t.Fatal("retry failed")
	}
	if a.current().suspension.Paused() {
		t.Fatal("did not resume")
	}

}

func TestCLIHistoryReadExpression(t *testing.T) {
	a, p, _, original, _ := cliUIFixture(t)
	a.uiPost = func(f func()) { f() }
	original.Local, original.Grant, original.Author, original.Method = true, "", "", "cli.object"
	before := p.timeline.Query().Text
	query := func(uri string) automation.Response {
		original.Arguments, _ = json.Marshal(automation.ObjectRequest{Action: "read", URI: uri})
		return a.queryAutomation(t.Context(), original)
	}
	v := query("xggit://git/commits?expr=%28%2Fmessage%20First%20OR%20%2Fmessage%20Second%29%20AND%20NOT%20%2Fmessage%20Second")
	if v.Error != nil || !strings.Contains(string(v.Data), `"subject":"First"`) || strings.Contains(string(v.Data), `"subject":"Second"`) || !strings.Contains(string(v.Data), `"field":"message"`) || p.timeline.Query().Text != before {
		t.Fatal(v.Error, string(v.Data), p.timeline.Query())
	}
	for _, uri := range []string{"xggit://git/commits?expr=foo&query=bar", "xggit://git/commits?expr=%28foo"} {
		if v := query(uri); v.Error == nil {
			t.Fatal(uri, string(v.Data))
		}
	}
}

func TestCLIHistoryReplacementAndAccess(t *testing.T) {
	a, p, wait, remote, _ := cliUIFixture(t)
	readRun(t, a, wait, "history.filter.add", historyMenuInput{Path: "other.txt"})
	readRun(t, a, wait, "history.search", historyMenuInput{Mode: "set", Query: cmdexec.Text("/message First")})
	if len(p.timeline.Query().Filters) != 0 || p.timeline.Query().Path != "" || p.timeline.Len() != 1 || p.timeline.Commits()[0].Subject() != "First" {
		t.Fatal("inherited filters", p.timeline.Query())
	}
	readRun(t, a, wait, "history.find", historyMenuInput{Mode: "expression", Query: cmdexec.Text("/author Reading")})
	loaded := roundTripFindPage(t, capturePage(p))
	if loaded.Inputs.Find != p.timeline.Find() || loaded.Query.Text != p.timeline.Query().Text {
		t.Fatal("restore changed search")
	}
	view := automation.UIRequest{Include: []string{"search"}}
	if strings.Contains(string(cliUICall(t, a, remote, "state", view, "")), `"search":`) {
		t.Fatal("exposed search to remote grant")
	}
	local := remote
	local.Local, local.Grant, local.Author = true, "", ""
	a.prefs.AutomationContentRead = false
	if strings.Contains(string(cliUICall(t, a, local, "state", view, "")), `"search":`) {
		t.Fatal("exposed search with content disabled")
	}
	cliUICall(t, a, local, "find", automation.UIRequest{Find: &automation.UIFindRequest{Scope: "filter", Action: "clear"}}, "content_read_disabled")
	if p.timeline.Query().Text != loaded.Query.Text {
		t.Fatal("denied request replaced filter")
	}
}

func TestCLILocateReceiptExpiresBeforeUnloadedTargetIsRevealed(t *testing.T) {
	t.Run("late success", func(t *testing.T) { testCLILocateReceiptExpiresBeforeReveal(t, false) })
	t.Run("late failure", func(t *testing.T) { testCLILocateReceiptExpiresBeforeReveal(t, true) })
}

func testCLILocateReceiptExpiresBeforeReveal(t *testing.T, failTarget bool) {
	a, p, wait, req, _ := cliUIFixture(t)
	a.prefs.HistoryBatch, a.prefs.AutoHistoryLimit = 1, 0
	var trigger string
	if failTarget {
		wrapper := appGitWrapper(t)
		body, err := os.ReadFile(wrapper)
		if err != nil {
			t.Fatal(err)
		}
		trigger = filepath.Join(t.TempDir(), "target-failure")
		t.Setenv("XGGIT_TEST_LOCATE_TARGET_FAILURE", trigger)
		inject := `for arg; do
    if [ "$arg" = "--no-walk=unsorted" ] && [ -f "$XGGIT_TEST_LOCATE_TARGET_FAILURE" ]; then
        echo "fixture: locate target read failed" >&2
        exit 128
    fi
done
`
		if err := os.WriteFile(wrapper, []byte(strings.Replace(string(body), "#!/bin/sh\n", "#!/bin/sh\n"+inject, 1)), 0700); err != nil {
			t.Fatal(err)
		}
		a.prefs.GitExecutable = wrapper
	}
	readRun(t, a, wait, "history.filters.clear", cmdexec.Empty{})
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	other := a.current().current()
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
	queue := make(chan func(), 32)
	a.uiPost = func(fn func()) { queue <- fn }
	t.Cleanup(a.stopHistoryWake)
	wait = waitReadQueue(a, queue, t)
	readRun(t, a, wait, "history.find", historyMenuInput{Mode: "locate", Query: cmdexec.Text("Reading Fixture")})
	deadline := time.After(8 * time.Second)
	for p.historyLocate().Status == "running" {
		select {
		case fn := <-queue:
			fn()
		case <-deadline:
			t.Fatal("match scan did not finish")
		}
	}
	if p.scan.tracking.Result() == nil || p.scan.tracking.Result().Len() != 2 || p.timeline.Len() != 1 || p.timeline.Find().Current != "" {
		t.Fatal("need two known matches with one visible commit")
	}
	req.Local, req.Grant, req.Author = true, "", ""
	var view cliUIView
	data := cliUICall(t, a, req, "state", automation.UIRequest{Include: []string{"find"}}, "")
	if err := json.Unmarshal(data, &view); err != nil || view.Find == nil {
		t.Fatalf("missing locate state: %s, %v", data, err)
	}
	op := automation.NewCallID()
	if trigger != "" {
		if err := os.WriteFile(trigger, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	data = cliUICall(t, a, req, "find", automation.UIRequest{
		Operation: op, View: view.Find.ViewToken, Find: &automation.UIFindRequest{Action: "previous"},
	}, "")
	var pending cliUIFindView
	oldest := p.scan.tracking.Result().ID(1)
	if err := json.Unmarshal(data, &pending); err != nil || pending.Status != "running" ||
		pending.Target != nil || p.scan.tracking.Pending() != oldest || !p.scan.task.Busy {
		t.Fatalf("unloaded jump installed prematurely: %s, %v", data, err)
	}
	var deliver func()
	select {
	case deliver = <-queue:
	case <-deadline:
		t.Fatal("target callback did not arrive")
	}
	reveal, selection := p.historyRevealSerial, historySelectionToken(p)
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: other.ID()})
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
	deliver()
	cliUICall(t, a, req, "find.result", automation.UIRequest{Operation: op}, "view_changed")
	if p.historyLocate().Status != "complete" || p.timeline.Find().Current != "" || p.scan.tracking.Pending() != "" || p.timeline.Len() != 1 ||
		p.historyRevealSerial != reveal || historySelectionToken(p) != selection {
		t.Fatal("stale jump changed the applied hit, history window or selection")
	}
}

func TestCLIHistoryStepWaitsForFullList(t *testing.T) {
	a, p, wait, req, _ := cliUIFixture(t)
	a.prefs.HistoryBatch = 1
	a.prefs.AutoHistoryLimit = 0
	readRun(t, a, wait, "history.filters.clear", cmdexec.Empty{})
	if !p.timeline.More() || p.timeline.Len() != 1 {
		t.Fatal("need a partial history")
	}
	selected := p.CommitID()
	readRun(t, a, wait, "history.find", historyMenuInput{Mode: "set", Query: cmdexec.Text("Reading Fixture")})
	req.Local, req.Grant, req.Author, req.Method, req.WaitMillis = true, "", "", "cli.ui.find", 5000
	req.Arguments, _ = json.Marshal(automation.UIRequest{Find: &automation.UIFindRequest{Action: "previous"}})
	q := make(chan func(), 32)
	a.uiPost = func(fn func()) { q <- fn }
	tt := ui.NewTester(func(c *ui.Context) { a.advanceHistoryWorkers(c) }, 880, 480)
	done := make(chan automation.Response, 1)
	go func() { done <- a.queryAutomation(t.Context(), req) }()
	tick := time.NewTicker(15 * time.Millisecond)
	defer tick.Stop()
	deadline := time.After(8 * time.Second)
	for {
		select {
		case f := <-q:
			f()
		case <-tick.C:
			tt.Frame()
		case <-deadline:
			t.Fatal("pending movement stalled")
		case v := <-done:
			var result cliUIFindView
			if v.Error != nil || !v.Ready || json.Unmarshal(v.Data, &result) != nil || result.Index != 2 || result.Count != 2 || result.Target == nil || p.timeline.Len() != 2 || result.Target.Commit != p.timeline.ID(1) || p.CommitID() != selected || p.scan.tracking.Pending() != "" {
				t.Fatal(v.Error, string(v.Data), p.scan.tracking.Pending())
			}
			return
		}
	}
}

func TestCLIInvalidLocatePreservesScrolledView(t *testing.T) {
	a, p, _, req, _ := cliUIFixture(t)
	for range 54 {
		creationGit(t, p.repo.Path, "commit", "--allow-empty", "-qm", "Sample")
	}
	refreshHistoryLoadFixture(t, a, p)
	q := make(chan func(), 64)
	a.uiPost = func(fn func()) { q <- fn }
	t.Cleanup(a.stopHistoryWake)
	wait := waitReadQueue(a, q, t)
	readRun(t, a, wait, "history.search", historyMenuInput{Kind: "message", Query: cmdexec.Text("")})
	readRun(t, a, wait, "history.find", historyMenuInput{Mode: "locate", Query: cmdexec.Text("/message Sample")})
	deadline := time.After(5 * time.Second)
	for p.historyLocate().Status == "running" {
		select {
		case fn := <-q:
			fn()
		case <-deadline:
			t.Fatal("initial scan stalled")
		}
	}
	if p.scan.tracking.Result().Len() != 54 {
		t.Fatal("missing fixture hits", p.scan.tracking.Result().Len())
	}
	readRun(t, a, wait, "history.find", historyMenuInput{Direction: "next"})
	tt := ui.NewTester(func(c *ui.Context) { a.registerGlobalShortcuts(c); a.historyView(c, a.current(), p) }, 1100, 400)
	tt.Frame()
	if err := tt.Click("定位历史匹配项"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyRight)
	tt.Type(" OR")
	tt.Frame()
	area, ok := tt.Find("历史列表")
	if !ok {
		t.Fatal("missing list")
	}
	tt.Scroll(area.X+area.W/2, area.Y+area.H/2, 0, 650)
	tt.Frame()
	find, pos := p.timeline.Find(), p.historyViewportPosition()
	if find.Query != "/message Sample OR" || find.Current == "" || pos.Row == 0 || p.historyLocate().Status != "invalid" {
		t.Fatal(find, pos)
	}
	serial, intent, count := p.historyRevealSerial, p.findVersions.Intent(), a.commands.Len()
	revision, receipt := a.automation.ui.FindRevision(), a.automation.ui.Search()
	assertStill := func() {
		t.Helper()
		tt.Frame()
		if p.timeline.Find() != find || p.historyViewportPosition() != pos || p.historyRevealSerial != serial || p.findVersions.Intent() != intent ||
			a.commands.Len() != count || a.automation.ui.FindRevision() != revision || a.automation.ui.Search() != receipt {
			t.Fatalf("invalid movement changed view: row %d to %d, reveal %d to %d", pos.Row, p.historyViewportPosition().Row, serial, p.historyRevealSerial)
		}
	}
	req.Local, req.Grant, req.Author, req.Method = true, "", "", "cli.ui.find"
	for _, dir := range []string{"previous", "next"} {
		for _, ms := range []int{0, 1500} {
			req.WaitMillis = ms
			req.Arguments, _ = json.Marshal(automation.UIRequest{Find: &automation.UIFindRequest{Action: dir}})
			done := make(chan automation.Response, 1)
			go func() { done <- a.queryAutomation(t.Context(), req) }()
			timer := time.After(4 * time.Second)
		loop:
			for {
				select {
				case fn := <-q:
					fn()
				case res := <-done:
					assertStill()
					if res.Error == nil || res.Error.Code != "search_invalid" {
						t.Fatal(dir, ms, res.Error, string(res.Data))
					}
					break loop
				case <-timer:
					t.Fatal("movement stalled")
				}
			}
		}
	}
	for _, k := range []ui.Key{ui.KeyEnter, ui.KeyF3} {
		tt.Key(0, k)
		assertStill()
		tt.Key(ui.Shift, k)
		assertStill()
	}
	var frame historyFrame
	_ = ui.NewTester(func(c *ui.Context) { frame = a.projectHistory(c, a.current(), p) }, 1100, 400)
	v := frame.model.Values()
	if v.SyntaxHint == "" || !v.Search.Disabled || len(v.Navigation) == 0 || !v.Navigation[0].Disabled || len(frame.model.Row(0).SubjectMatches) == 0 {
		t.Fatal("lost syntax hint, navigation guard or previous highlight", v.SyntaxHint, v.Search.Disabled)
	}
	for _, b := range a.shortcutFrame().entries {
		if b.Command == "history.find" {
			t.Fatal("F3 still bound")
		}
	}
	tt.Type(" First")
	tt.Frame()
	if p.historyLocate().Status == "invalid" {
		t.Fatal("corrected draft still invalid", p.timeline.Find())
	}
	readRun(t, a, wait, "history.find", historyMenuInput{Mode: "step", Direction: "next"})
	deadline = time.After(5 * time.Second)
	for p.historyLocate().Status == "running" {
		select {
		case fn := <-q:
			fn()
		case <-deadline:
			t.Fatal("corrected scan stalled")
		}
	}
	if p.historyLocate().Status != "complete" || p.timeline.Find().Current == "" || p.scan.tracking.Result().Len() != 55 {
		t.Fatal("did not resume", p.timeline.Find(), p.scan.tracking.Result().Len())
	}
}
