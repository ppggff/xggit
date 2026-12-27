package app

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
)

func TestCLIUIFindSharesHistoryAndTodoListState(t *testing.T) {
	a, history, wait, req, second := cliUIFixture(t)
	readRun(t, a, wait, "history.search", historyMenuInput{Query: cmdexec.Text("")})
	state := func(r automation.Request, page string) cliUIView {
		t.Helper()
		var out cliUIView
		data := cliUICall(t, a, r, "state", automation.UIRequest{Page: page, Include: []string{"find", "actions"}}, "")
		if err := json.Unmarshal(data, &out); err != nil || out.Find == nil {
			t.Fatalf("missing find projection: %s, %v", data, err)
		}
		return out
	}
	find := func(r automation.Request, token, action string, query *string, mode, code string) cliUIFindView {
		t.Helper()
		var out cliUIFindView
		data := cliUICall(t, a, r, "find", automation.UIRequest{View: token, Find: &automation.UIFindRequest{Action: action, Query: query, Mode: mode}}, code)
		if code == "" {
			if err := json.Unmarshal(data, &out); err != nil || out.ViewToken == "" || out.Page == "" {
				t.Fatalf("missing find response: %s, %v", data, err)
			}
			if query != nil && *query != "" && strings.Contains(string(data), *query) {
				t.Fatal("find response disclosed search input")
			}
		}
		return out
	}
	start := state(req, "")
	if start.Find.Mode != "filter" || start.Actions["ui.find"] != "available" {
		t.Fatal(start)
	}
	noAuthor := req
	noAuthor.Author = ""
	if v := state(noAuthor, "").Find; v.Availability != "collaboration_access_required" || v.ViewToken != "" {
		t.Fatal(v)
	}
	find(noAuthor, start.Find.ViewToken, "set", cmdexec.Text("Reading Fixture"), "", "permission_denied")
	find(req, start.View, "set", cmdexec.Text("Reading Fixture"), "", "view_changed")
	a.prefs.AutomationContentRead = false
	find(req, start.Find.ViewToken, "set", cmdexec.Text("Reading Fixture"), "", "content_read_disabled")
	a.prefs.AutomationContentRead = true

	queue := make(chan func(), 32)
	a.uiPost = func(fn func()) { queue <- fn }
	t.Cleanup(a.stopHistoryWake)
	beforeQuery, beforeSelection := cloneUIQuery(history.timeline.Query()), historySelectionToken(history)
	set := find(req, start.Find.ViewToken, "set", cmdexec.Text("Reading Fixture"), "", "")
	if set.Count != 2 || set.Mode != "locate" || set.Index != 0 || history.timeline.Find().Query != "Reading Fixture" {
		t.Fatal(set)
	}
	find(second, start.Find.ViewToken, "next", nil, "", "view_changed")
	next := find(req, set.ViewToken, "next", nil, "", "")
	if !next.Incomplete || next.Target != nil {
		t.Fatal("the provisional count must not select a target", next)
	}
	deadline := time.After(5 * time.Second)
	for history.historyLocate().status == "running" {
		select {
		case fn := <-queue:
			fn()
		case <-deadline:
			t.Fatal("queued CLI next did not settle")
		}
	}
	next = *state(req, "").Find
	if next.Incomplete || next.Index != 1 {
		t.Fatal(next)
	}
	prev := find(req, next.ViewToken, "previous", nil, "", "")
	if prev.Index != 2 || prev.Target == nil || prev.Target.Commit != history.timeline.VisibleID(1) ||
		!reflect.DeepEqual(beforeQuery, history.timeline.Query()) || beforeSelection != historySelectionToken(history) {
		t.Fatal(prev)
	}

	readRun(t, a, waitReadQueue(a, queue, t), "todo.open", cmdexec.Empty{})
	todo := a.current().current()
	if v := state(req, history.id).Find; v.Availability != "view_not_foreground" || v.ViewToken != "" {
		t.Fatal(v)
	}
	find(req, prev.ViewToken, "next", nil, "", "view_changed")
	target := collabRun(t, a, todo, "todo.create", collaboration.Request{Title: "Read fixture", Body: "TodoBodyNeedle"}).Data.(collaboration.Result).ID
	collabRun(t, a, todo, "todo.create", collaboration.Request{Title: "Filtered"})
	collabRun(t, a, todo, "collaboration.view", collaboration.Request{Kind: "filter", Title: "Filtered"})
	original := todo.notes.List().Selected
	originalStore := a.collaboration.store.Snapshot()
	a.prefs.AutomationContentRead = false
	set = find(second, state(second, "").Find.ViewToken, "set", cmdexec.Text("TodoBodyNeedle"), "", "")
	next = find(second, set.ViewToken, "next", nil, "", "")
	if next.Count != 1 || next.Target == nil || next.Target.Kind != "todo" || next.Target.Ref == "" || todo.notes.List().Find.Current != target ||
		todo.notes.List().Selected != original || !reflect.DeepEqual(a.collaboration.store.Snapshot(), originalStore) {
		t.Fatal(next)
	}
	cleared := find(req, next.ViewToken, "set", cmdexec.Text(""), "", "")
	if cleared.Count != 0 || cleared.Index != 0 || cleared.Target != nil {
		t.Fatal(cleared)
	}
	filter := find(req, cleared.ViewToken, "mode", nil, "filter", "")
	if filter.Mode != "filter" || todo.notes.List().Query != "Filtered" {
		t.Fatal(filter)
	}
	find(req, filter.ViewToken, "next", nil, "", "locate_disabled")
	collabRun(t, a, todo, "collaboration.view", collaboration.Request{Kind: "find-mode", Target: "locate"})
	find(req, filter.ViewToken, "set", cmdexec.Text("stale"), "", "view_changed")
	grant, _, err := a.collaboration.store.AuthenticateCLI(req.Grant, req.Author)
	if err != nil {
		t.Fatal(err)
	}
	latest := state(req, "").Find.ViewToken
	managementRun(t, a, "collaboration.client", collaboration.Request{Kind: "scope", Target: grant.ID, Status: "selected",
		Body: a.collaborationSpace(a.current()), Source: "read", ExpectedRevision: grant.Revision})
	find(req, latest, "next", nil, "", "permission_denied")
	if v := state(req, "").Find; v.Availability != "collaboration_access_required" || v.ViewToken != "" {
		t.Fatal(v)
	}
}

func TestCLIUIFindDoesNotReplaceNativeComposition(t *testing.T) {
	a, p, wait, req, _ := cliUIFixture(t)
	for _, test := range []struct{ page, label string }{
		{"history", "历史搜索"},
		{"todo", "搜索 Todo 与评论"},
	} {
		t.Run(test.page, func(t *testing.T) {
			if test.page == "todo" {
				readRun(t, a, wait, "todo.open", cmdexec.Empty{})
				p = a.current().current()
			}
			tt := ui.NewTester(a.view, 1100, 740)
			if err := tt.Click(test.label); err != nil {
				t.Fatal(err)
			}
			tt.Compose("未确认", 2)
			var state cliUIView
			if err := json.Unmarshal(cliUICall(t, a, req, "state", automation.UIRequest{Include: []string{"find"}}, ""), &state); err != nil {
				t.Fatal(err)
			}
			intent := automation.UIRequest{View: state.Find.ViewToken, Find: &automation.UIFindRequest{Action: "set", Query: cmdexec.Text("replacement")}}
			cliUICall(t, a, req, "find", intent, "input_in_progress")
			if hasHistory(p) && p.timeline.Find().Enabled || p.notes.HasList() && p.notes.List().Find.Enabled {
				t.Fatal("find replaced an active search input")
			}
			tt.Compose("", 0)
			cliUICall(t, a, req, "find", intent, "")
			tt.Frame()
		})
	}
}

func TestCLIUIFindRejectsTokensAfterNativeListChanges(t *testing.T) {
	a, _, wait, req, _ := cliUIFixture(t)
	tt := ui.NewTester(a.view, 1100, 780)
	token := func() string {
		t.Helper()
		var state cliUIView
		data := cliUICall(t, a, req, "state", automation.UIRequest{Include: []string{"find"}}, "")
		if err := json.Unmarshal(data, &state); err != nil || state.Find == nil || state.Find.ViewToken == "" {
			t.Fatalf("missing find token: %v, %s", err, data)
		}
		return state.Find.ViewToken
	}
	set := func(view, code string) {
		t.Helper()
		cliUICall(t, a, req, "find", automation.UIRequest{View: view, Find: &automation.UIFindRequest{Action: "set", Query: cmdexec.Text("Second")}}, code)
	}
	selectMode := func(current, next string) {
		t.Helper()
		if !tt.HasText("搜索模式 · " + current) {
			t.Fatal("missing current mode", current)
		}
		if err := tt.Click("搜索模式 · " + next); err != nil {
			t.Fatal(err)
		}
	}
	old := token()
	selectMode("过滤", "定位")
	selectMode("定位", "过滤")
	set(old, "view_changed")

	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	s := a.current()
	p := s.current()
	for _, title := range []string{"First", "Second"} {
		collabRun(t, a, p, "todo.create", collaboration.Request{Title: title})
	}
	tt.Frame()
	old = token()
	if err := tt.Click("搜索 Todo 与评论"); err != nil {
		t.Fatal(err)
	}
	tt.Type("First")
	tt.Frame()
	if rows := a.collaborationModel(s, p, false, nil).Entries; len(rows) != 1 || rows[0].Title != "First" {
		t.Fatal("expected the native filter to narrow the list", rows)
	}
	set(old, "view_changed")
	if err := tt.Click("清除搜索"); err != nil {
		t.Fatal(err)
	}
	if p.notes.List().Query != "" {
		t.Fatal("native filter was not cleared")
	}
	set(old, "view_changed")
	old = token()
	selectMode("过滤", "定位")
	selectMode("定位", "过滤")
	set(old, "view_changed")
	set(token(), "")
}
