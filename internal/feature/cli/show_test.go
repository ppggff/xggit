package cli

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/gitread"
	"xggit/internal/sourceread"
)

func TestShowAdmissionSharesSavedItemChecksWithNativeNavigation(t *testing.T) {
	c, repo := sourceCatalog(t)
	var book ReferenceBook
	g := Scope{write: true, revision: 3, allows: func(string) bool { return true }}
	actor := collaboration.Actor{ClientID: "ext", ID: "author"}
	store := &accessStore{state: collaboration.NewState()}
	h := ReadAccess{Sources: book.Sources(c, gitread.Executor{}), ContentRead: true, Store: store, Authorize: func(automation.Request) (Scope, *collaboration.CLIAuthorIdentity, error) { return g, nil, nil }}
	binding, err := h.Sources.Default(repo)
	if err != nil {
		t.Fatal(err)
	}
	item := collaboration.TodoItem{ID: "i", Kind: "git", PublicNumber: 4, Source: collaboration.TodoSource{Identity: binding.Identity, Path: "f"}}
	todo := collaboration.Todo{ID: "a", Space: repo, PublicNumber: 2, Revision: 9, Items: []collaboration.TodoItem{item, {ID: "t", Kind: "todo", Target: "b", PublicNumber: 5}}}
	store.state.Todos["a"] = todo
	store.state.Todos["b"] = collaboration.Todo{ID: "b", Space: repo, PublicNumber: 6}
	store.state.Threads["c"] = collaboration.Thread{ID: "c", Space: repo, PublicNumber: 7}
	key := "xggit:i:" + repo + ":"
	target := ViewTarget{Kind: "source", Side: "source", Start: 4}
	check := func(ref, want string) *ShowTicket {
		t.Helper()
		ticket, failure := h.PlanShow(automation.Request{Instance: "i"}, automation.UIRequest{Target: ref, View: "v"}, g, actor, repo, func() string { return "v" }, func() bool { return false }, func(string, string) (ViewTarget, bool) { return target, true })
		if (failure.Error != nil) != (want != "") || failure.Error != nil && failure.Error.Code != want || (ticket != nil) != (want == "") {
			t.Fatal(ref, want, ticket, failure.Error)
		}
		return ticket
	}
	deny := g
	deny.allows = func(string) bool { return false }
	if g.ShowAvailability(false, nil) != "collaboration_access_required" || g.ShowAvailability(true, func() bool { return true }) != "view_not_ready" {
		t.Fatal("availability")
	}
	if _, res := h.PlanShow(automation.Request{}, automation.UIRequest{}, g, actor, repo, func() string { return "outdated" }, nil, nil); res.Error.Code != "view_changed" {
		t.Fatal(res)
	}
	if _, res := h.PlanShow(automation.Request{}, automation.UIRequest{}, Scope{}, actor, repo, func() string { return "" }, nil, nil); res.Error.Code != "collaboration_access_required" {
		t.Fatal(res)
	}
	check("xggit:old:"+repo+":todo-item:4", "instance_mismatch")
	check(key+"todo-item:99", "not_found")
	check("99", "not_found")
	other, ok := c.Snapshot().Resolve("/b")
	if !ok {
		t.Fatal("missing b")
	}
	for _, kind := range []string{"todo", "todo-item"} {
		check("xggit:i:"+other.EntryID+":"+kind+":1", "different_repository")
		before := g
		g = deny
		check(key+kind+":1", "permission_denied")
		g = before
	}
	d := check("2", "")
	if route, err := d.Begin(true); err != nil || !route.Todo || route.Reuse || route.Entry != "a" || d.View() != "v" || d.WithView("next").View() != "next" {
		t.Fatal(route, err)
	}
	if got := check(key+"thread:7", ""); got.todoEntry != "thread:c" {
		t.Fatal(got)
	}
	d = check(key+"todo-item:5", "")
	if route, err := d.Begin(true); err != nil || !route.Reuse || route.Entry != "b" {
		t.Fatal(route, err)
	}
	d = d.ArrivedAtEntry("page", "other", true)
	if d.arrived != "" {
		t.Fatal("wrong entry")
	}
	d = d.ArrivedAtEntry("page", "b", true)
	if d.arrived != "page" {
		t.Fatal(d)
	}
	h.ContentRead = false
	check(key+"todo-item:4", "permission_denied")
	h.ContentRead = true
	d = check(key+"todo-item:4", "")
	local, failure := h.Sources.LocalItem(repo, "v", store.state, todo, item)
	if failure != nil || !local.local || local.binding != d.binding || d.target.Path != local.target.Path || d.grantRevision != 3 {
		t.Fatal(local, d, failure)
	}
	if _, needed := d.Executor(); !needed {
		t.Fatal("binding")
	}
	if route, err := d.Begin(false); err != nil || route.Read.Location() != binding.Location {
		t.Fatal(route, err)
	}
	d = d.WithView("after")
	var args showInput
	if json.Unmarshal(local.Arguments("repo", "page"), &args) != nil || args.ProjectionToken != "v" || args.Repository != "repo" || args.Page != "page" {
		t.Fatal(args)
	}
	live := func(a collaboration.Actor, r string, rev uint64, nav bool) bool {
		return SameActor(a, actor) && r == repo && rev == 3 && nav
	}
	valid := func(r, id, key string, rev uint64, source bool, entry, comment string) bool {
		return r == repo && id == "a" && key == "i" && rev == 9 && source
	}
	if !local.Current("v", false, false, nil, h.Sources.Current, valid) || !d.Current("after", true, true, live, h.Sources.Current, valid) || d.Current("v", true, true, nil, nil, nil) || d.Current("after", true, false, live, nil, nil) {
		t.Fatal("wrong grant or address")
	}
	item.Source.Identity = "changed"
	if _, e := h.Sources.LocalItem(repo, "v", store.state, todo, item); e == nil || e.Code != "source_changed" {
		t.Fatal(e)
	}
	if e := d.prepareItem(Sources{}, store.state, todo, item, true); e == nil || e.Code != "repository_unavailable" {
		t.Fatal(e)
	}
	if e := d.prepareItem(h.Sources, store.state, todo, collaboration.TodoItem{}, true); e == nil || e.Code != "target_unavailable" {
		t.Fatal(e)
	}
	anchor := collaboration.Anchor{Kind: "line", Side: "old", Old: strings.Repeat("a", 40), New: strings.Repeat("b", 40), Line: 4, EndLine: 4, Path: "f"}
	ref := book.Remember("i", repo, binding, &sourceread.Reference{Anchor: anchor})
	d = check(ref, "")
	if d.line.Start != 0 {
		t.Fatal("strict diff cannot reuse a source line")
	}
	target.Side = "old"
	d = check(ref, "")
	if route, err := d.Begin(false); err != nil || route.Line.Start != 4 {
		t.Fatal(route, err)
	}
	h.ContentRead = false
	check(ref, "permission_denied")
	d.line = ViewTarget{}
	d.target.Path = ""
	d.target.Scope = "worktree"
	if _, e := d.Begin(false); e == nil {
		t.Fatal("unbounded working view")
	}
	if (*ShowTicket)(nil).View() != "" {
		t.Fatal("missing admission")
	}
}

func TestShowLogBindsReceiptAndReportsOnlyVisibleRows(t *testing.T) {
	var log ShowLog
	g := Scope{write: true}
	actor := collaboration.Actor{ID: "a", ClientID: collaboration.LocalCLI}
	ticket := &ShowTicket{showTarget: &showTarget{actor: actor, repo: "r", source: true, target: sourceread.Target{Anchor: collaboration.Anchor{Kind: "line", Side: "old", Line: 7, EndLine: 9}}}}
	ticketOf := func(id string) *ShowTicket { return ticket }
	var res automation.Response
	for n := range 97 {
		prev := log
		log, res = log.Record(cmdexec.Result{RequestID: strconv.Itoa(n)})
		if res.Error != nil || prev.Contains(strconv.Itoa(n)) || (n == 96 && !prev.Contains("0")) {
			t.Fatal(res.Error)
		}
	}
	if log.Contains("0") || !log.Contains("1") || len(log.ids) != 96 {
		t.Fatal("retention")
	}
	_, missing := log.Record(cmdexec.Result{})
	_, denied := log.Record(cmdexec.Result{Error: &cmdkernel.Error{Code: "denied"}})
	if missing.Error.Code != "target_unavailable" || denied.Error.Code != "denied" || log.Result("0", nil, g, actor, true, nil, nil, nil).Error == nil {
		t.Fatal("expired request")
	}
	valid := func(s string) bool { return s == "r" }
	if log.Result("1", ticketOf, g, actor, false, valid, nil, nil).Error == nil || log.Result("1", ticketOf, g, collaboration.Actor{}, true, nil, nil, nil).Error == nil || log.Result("1", ticketOf, g, actor, true, valid, func(string) (cmdexec.Result, bool) { return cmdexec.Result{}, false }, nil).Error == nil {
		t.Fatal("disclosed expired result")
	}
	result := cmdexec.Result{Status: "completed"}
	lookup := func(string) (cmdexec.Result, bool) { return result, true }
	project := func(page string, source bool, side string, rows []int) Data {
		t.Helper()
		res := log.Result("1", ticketOf, g, actor, true, valid, lookup, func() ShowPage {
			return ShowPage{Page: page, Source: source, Rows: func(got string) []int {
				if got != side {
					t.Fatal(got, side)
				}
				return rows
			}}
		})
		if !res.Ready {
			t.Fatal(string(res.Data))
		}
		return ObjectMap(res)
	}
	if got := project("p", false, "", nil); got["reason"] != "target_unavailable" {
		t.Fatal(got)
	}
	first := ticket
	ticket = ticket.Arrived("p")
	if first.arrived != "" {
		t.Fatal("mutated old ticket")
	}
	for _, c := range []struct {
		page   string
		source bool
		side   string
		rows   []int
		want   string
	}{
		// An arrived page can still be waiting for its first native viewport.
		{"p", true, "source", nil, "unverified"},
		{"p", true, "source", []int{6, 7}, "start_visible"}, {"p", false, "old", []int{9, 10}, "outside"}, {"other", false, "", nil, "unverified"},
	} {
		got := project(c.page, c.source, c.side, c.rows)
		if got["status"] != "completed" || got["requestedLines"].(map[string]any)["visibility"] != c.want {
			t.Fatal(got)
		}
	}
	ticket.target = sourceread.Target{}
	if project("p", true, "", nil)["requestedLines"] != nil {
		t.Fatal("not a range")
	}
	tr := func(v string) string { return v }
	if SettleShow(true, nil, nil) != nil || SettleShow(false, nil, tr).Code != "view_changed" || SettleShow(true, TodoError("source_changed", "old"), tr).Message != "原代码版本已变化" {
		t.Fatal("lost rejection")
	}
	ticket = ticket.Rejected("source_changed")
	result.Error = &cmdkernel.Error{Code: "execution_failed"}
	if got := project("p", false, "", nil); got["reason"] != "source_changed" {
		t.Fatal(got)
	}
	actor.ClientID = "agent"
	ticket.actor = actor
	result = cmdexec.Result{Status: "accepted"}
	if log.Result("1", ticketOf, g, actor, true, valid, lookup, nil).Ready {
		t.Fatal("early arrival")
	}
}
