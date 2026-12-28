package cli

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/workspacesnapshot"
)

func TestFindCommandAndReceiptAreSeparate(t *testing.T) {
	no := func() bool { return false }
	site := FindSite{Repository: func() string { return "r" }, Page: "page", Availability: "available", Token: "v", History: true}
	find := automation.UIFindRequest{Action: "next"}
	r := automation.UIRequest{Find: &find, View: "v", Operation: "o"}
	history := func(f *automation.UIFindRequest) (string, HistoryInput, error) {
		return HistoryCommand("r", "page", f, 42, func() string { return "cancel" }, func() HistoryInput { return HistoryInput{Job: "job", Generation: "9"} })
	}
	check := func(id, key, want string) {
		t.Helper()
		p, failure := site.PlanFind(r, true, no, history)
		var args map[string]any
		if failure.Error != nil || p.ID != id || json.Unmarshal(p.Arguments, &args) != nil || args[key] != want {
			t.Fatal(find, p.ID, string(p.Arguments), failure.Error)
		}
	}
	check("history.find", "mode", "step")
	receipt := AcceptedSearch(true, r, true, false, 1, 2, func() int { return 3 })
	if !receipt.Accepts(true, true, "o") || receipt.Accepts(false, true, "o") || receipt.Accepts(true, false, "o") || receipt.Accepts(true, true, "other") {
		t.Fatal(receipt)
	}
	if v, ok := receipt.Result(1, 2, 3, true, false); !ok || v.Action != "next" {
		t.Fatal(v)
	}
	if _, ok := receipt.Result(1, 2, 4, true, false); ok {
		t.Fatal("left and returned")
	}
	if got := AcceptedSearch[int](true, r, true, true, 1, 2, nil); got.Accepts(true, true, "o") {
		t.Fatal(got)
	}
	for _, c := range []struct{ scope, action, id, key, value string }{
		{"background", "pause", "history.background", "generation", "42"},
		{"filter", "cancel", "task.cancel", "job", "job"},
		{"filter", "clear", "history.filters.clear", "page", "page"},
		{"filter", "retry", "page.query.retry", "page", "page"},
		{"filter", "add", "history.search", "mode", "append"},
		{"", "convert", "history.search", "mode", "convert"},
		{"", "mode", "history.find", "mode", "locate"},
		{"", "clear", "history.find", "mode", "clear"},
		{"", "cancel", "history.find", "mode", "cancel"},
		{"", "set", "history.find", "mode", "expression"},
		{"filter", "set", "history.search", "mode", "set"},
	} {
		find = automation.UIFindRequest{Action: c.action, Scope: c.scope, Mode: "locate", Expr: cmdexec.Text("text")}
		check(c.id, c.key, c.value)
	}
	if _, _, err := HistoryCommand("r", "page", &automation.UIFindRequest{Scope: "filter", Action: "cancel"}, 0, func() string { return "" }, nil); err == nil {
		t.Fatal("inactive filter")
	}
	find = automation.UIFindRequest{Action: "set", Query: cmdexec.Text("text")}
	check("history.find", "query", "text")
	site.Comparison = true
	site.Enabled = true
	for _, item := range []struct{ action, field, value, kind string }{{"set", "query", "text", "find-query"}, {"mode", "mode", "locate", "find-mode"}, {"next", "direction", "next", "find-move"}} {
		find.Action, find.Mode = item.action, "locate"
		check("history.find", item.field, item.value)
		site.Todo = true
		check("collaboration.view", "kind", item.kind)
		site.Todo = false
	}
	fail := func(code string, pending func() bool) {
		t.Helper()
		if plan, res := site.PlanFind(r, false, pending, nil); plan.ID != "" || res.Error == nil || res.Error.Code != code {
			t.Fatal(code, plan, res.Error)
		}
	}
	site.Enabled = false
	fail("locate_disabled", no)
	fail("input_in_progress", func() bool { return true })
	site.Token = "old"
	fail("view_changed", nil)
	site.Availability = "not_ready"
	fail("not_ready", nil)
	find.Scope = "filter"
	fail("unsupported_page", nil)
	site = FindSite{History: true, Availability: "available", Token: "v"}
	if _, res := site.PlanFind(r, false, no, func(*automation.UIFindRequest) (string, HistoryInput, error) {
		return "", HistoryInput{}, errors.New("invalid")
	}); res.Error == nil || res.Error.Code != "invalid_arguments" {
		t.Fatal(res.Error)
	}
	if FindFailure(cmdexec.Result{Status: "accepted"}).Error != nil || FindFailure(cmdexec.Result{Status: "completed"}).Error != nil || FindFailure(cmdexec.Result{}).Error.Code != "execution_failed" || FindFailure(cmdexec.Result{Error: &cmdkernel.Error{Code: "invalid_arguments"}}).Error.Code != "invalid_arguments" {
		t.Fatal("outcome")
	}
}

func TestFindAccessAndPositionOnlyReadActiveList(t *testing.T) {
	yes := func() bool { return true }
	no := func() bool { return false }
	scope := Scope{write: true}
	a := FindAccess{Editable: yes, Modal: no, Panel: no}
	check := func(want string) {
		t.Helper()
		if got := scope.FindAvailability(true, true, func() FindAccess { return a }); got != want {
			t.Fatal(want, got)
		}
	}
	if scope.FindAvailability(false, true, nil) != "collaboration_access_required" || scope.FindAvailability(true, false, nil) != "view_not_foreground" {
		t.Fatal("foreground")
	}
	check("unsupported_page")
	a.Table = true
	check("content_read_disabled")
	a.ContentRead = true
	a.Modal = yes
	check("view_not_ready")
	a.Modal = no
	check("available")
	a = FindAccess{Todo: true, Editable: yes, Panel: no, Modal: no, Branch: func() string { return "master" }, Index: func() (bool, string, string) { return true, "old", "current" }}
	check("view_not_ready")
	a.Index = func() (bool, string, string) { return true, "current", "current" }
	check("available")
	if !(FindSite{Todo: true}).InputPending(yes, nil) || (FindSite{}).InputPending(nil, no) {
		t.Fatal("pending")
	}
	var v FindView[int]
	find := workspacesnapshot.AppListFind{Current: "c"}
	if out := v.WithPosition("i", "p", find, false, false, LocateView{}, nil, nil); out.Page != "" {
		t.Fatal(out)
	}
	v.Availability = "available"
	if out := v.WithPosition("i", "p", find, false, false, LocateView{}, nil, nil); out.Mode != "filter" {
		t.Fatal(out)
	}
	find.Enabled = true
	out := v.WithPosition("i", "p", find, false, false, LocateView{Status: "failed", Action: "retry"}, func() (int, int) { return 1, 3 }, nil)
	if !out.CanRetry || out.Target.Commit != "c" || out.Count != 3 {
		t.Fatal(out)
	}
	out = v.WithPosition("i", "p", find, true, false, LocateView{}, nil, func() FindHits { return FindHits{1, 4, Object{Number: 2, Space: "r", Kind: "todo"}} })
	if out.Target.Ref != "xggit:i:r:todo:2" || out.Count != 4 {
		t.Fatal(out)
	}
	owner := FindOwner{Scene: "table"}
	table := CommitFindVersion{Owner: owner, Find: find}
	if table.CompareToken(false) == table.CompareToken(true) || owner.TodoToken(1, 2, "idx", 3, find, "q", "f", "t", "b", "s") != cmdkernel.Key([]any{owner, uint64(1), uint64(2), "idx", uint64(3), find, "q", "f", "t", "b", "s"}) {
		t.Fatal("wrong token")
	}
	version := HistoryFindVersion{Table: table, Index: "1"}
	old := version.Token()
	version.Index = "2"
	if old == version.Token() {
		t.Fatal("stale index")
	}
}

func TestSearchKeepsFilterLocateAndBackgroundDistinct(t *testing.T) {
	for _, c := range []struct{ action, status string }{{"resume", "paused"}, {"pause", "running"}, {"retry", "failed"}, {"", "idle"}} {
		b := BackgroundSearch{Current: true, Failure: "failed"}
		if got := b.Describe(func() string { return c.action }); got["status"] != c.status {
			t.Fatal(got)
		}
	}
	b := BackgroundSearch{Complete: true, Total: 10}
	if b.Describe(nil)["status"] != "idle" {
		t.Fatal("stale")
	}
	b.Current = true
	if b.Describe(nil)["loaded"] != 10 {
		t.Fatal("total")
	}
	b.Complete = false
	b.Retry = time.Now()
	if b.Describe(func() string { return "retry" })["status"] != "retrying" {
		t.Fatal("retry")
	}
	q := HistorySearch[int]{Enabled: true, Requested: &RequestedFilter{Kind: "history"}, Filter: FilterView[int]{Status: "complete", Known: true, Total: 6, Action: "cancel"}, Locate: LocateView{Status: "invalid"}, Invalid: errors.New("invalid expression")}
	v := FindView[int]{}
	if data := q.Describe(v, nil); data["mode"] != "locate" || data["filter"].(Data)["matchCount"] != 6 || data["filter"].(Data)["requested"] == nil || data["locate"].(Data)["error"] != "invalid expression" {
		t.Fatal(data)
	}
	unavailable := automation.UIFindRequest{}
	if v.SearchResponse(&unavailable, false, nil, nil, nil).Error == nil {
		t.Fatal("not ready")
	}
	v = FindView[int]{Availability: "available", Mode: "locate", Status: "running", Count: 2, CanRetry: true}
	if !v.SearchResponse(&unavailable, true, nil, nil, nil).Ready {
		t.Fatal("simple search")
	}
	filter := func() FilterView[int] { return q.Filter }
	req := automation.UIFindRequest{Scope: "filter"}
	if res := v.SearchResponse(&req, false, nil, filter, nil); res.Ready || ObjectMap(res)["matchCount"] != float64(-1) {
		t.Fatal(string(res.Data))
	}
	v.Status = "complete"
	if res := v.SearchResponse(&req, false, nil, filter, nil); !res.Ready || ObjectMap(res)["matchCount"] != float64(6) {
		t.Fatal(string(res.Data))
	}
	q.Filter = FilterView[int]{Status: "failed", Action: "retry", Failure: cmdexec.Text("filter failed")}
	q.Locate = LocateView{Status: "failed", Action: "retry", Failure: "locate failed"}
	if data := q.Describe(v, nil); data["filter"].(Data)["error"] != "filter failed" || data["locate"].(Data)["error"] != "locate failed" || data["locate"].(Data)["matchCount"] != 2 {
		t.Fatal(data)
	}
	if res := v.SearchResponse(&req, false, nil, filter, nil); ObjectMap(res)["error"] != "filter failed" {
		t.Fatal(string(res.Data))
	}
	req.Scope = ""
	if res := v.SearchResponse(&req, false, nil, nil, func() LocateView { return q.Locate }); ObjectMap(res)["error"] != "locate failed" {
		t.Fatal(string(res.Data))
	}
	req.Scope = "background"
	if res := v.SearchResponse(&req, false, func() Data { return Data{"status": "complete"} }, nil, nil); ObjectMap(res)["canRetry"] != nil || !res.Ready {
		t.Fatal(string(res.Data))
	}
}
