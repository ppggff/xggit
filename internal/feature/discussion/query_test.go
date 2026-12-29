package discussion

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"xggit/internal/collaboration"
	"xggit/internal/feature"
)

func TestObservationSeparatesLocalAndExternalReads(t *testing.T) {
	s := discussionData()
	for _, external := range []bool{true, false} {
		v := Observation{Ready: true, State: s, Space: "s", External: external}
		result, err := v.Answer("todo.get", collaboration.Request{Target: "one", Repository: "other"})
		if err != nil {
			t.Fatal(err)
		}
		todo := result.(map[string]any)["todo"].(collaboration.Todo)
		if todo.Body != "first body" || todo.Anchor.Patch != "" || (len(todo.Items) == 0) != external {
			t.Fatal("wrong item visibility")
		}
		if len(s.Todos["one"].Items) != 1 || s.Todos["one"].Anchor.Patch == "" {
			t.Fatal("redacted live data")
		}
		if _, err := v.Answer("todo.get", collaboration.Request{Target: "foreign"}); err == nil || err.Code != "not_found" {
			t.Fatal("foreign target", err)
		}
		if _, err := v.Answer("thread.get", collaboration.Request{Target: "z"}); err == nil || err.Code != "not_found" {
			t.Fatal("foreign thread", err)
		}
	}
	if _, err := (Observation{}).Answer("todo.get", collaboration.Request{}); err == nil || err.Code != "invalid_target" {
		t.Fatal("unbound lookup")
	}
}
func TestQueryCursorAndPrivateFields(t *testing.T) {
	s := discussionData()
	read := func(id string, r collaboration.Request) map[string]any {
		r.Repository = "s"
		out, err := Query(s, id, r)
		if err != nil {
			t.Fatal(id, err)
		}
		if out.(map[string]any)["revision"] != s.Revision {
			t.Fatal("wrong generation")
		}
		return out.(map[string]any)
	}
	list := read("todo.list", collaboration.Request{Limit: 1})
	first := list["items"].([]any)[0].(collaboration.Todo)
	if list["nextCursor"] != "one" || first.ID != "one" || first.Anchor.Patch != "" || first.Body != "" || first.Items != nil {
		t.Fatal(list)
	}
	list = read("todo.list", collaboration.Request{Cursor: "one", Status: "done"})
	if len(list["items"].([]any)) != 1 || list["items"].([]any)[0].(collaboration.Todo).ID != "two" || list["nextCursor"] != "" {
		t.Fatal(list)
	}
	list = read("todo.list", collaboration.Request{Kind: "all", Status: "all", Limit: 1})
	entries := list["items"].([]collaboration.Entry)
	if len(entries) != 1 || entries[0].Body != "" || entries[0].Anchor.Patch != "" || list["nextCursor"] != entries[0].ID {
		t.Fatal(list)
	}
	list = read("thread.list", collaboration.Request{OID: "none"})
	if len(list["items"].([]any)) != 0 {
		t.Fatal("foreign OID")
	}
	list = read("thread.list", collaboration.Request{})
	if items := list["items"].([]any); len(items) != 1 || items[0].(collaboration.Thread).Anchor.Patch != "" || items[0].(collaboration.Thread).Root != "c" {
		t.Fatal(list)
	}
	list = read("thread.get", collaboration.Request{Target: "t", Limit: 1})
	comments := list["comments"].([]collaboration.Comment)
	if len(comments) != 1 || comments[0].History != nil || comments[0].Body != "root" || list["nextCursor"] != "c" || list["thread"].(collaboration.Thread).Anchor.Patch != "" {
		t.Fatal(list)
	}
	list = read("thread.get", collaboration.Request{Target: "t", Cursor: "c"})
	last := list["comments"].([]collaboration.Comment)
	if len(last) != 1 || last[0].Body != "" || last[0].Parent != "c" || list["nextCursor"] != "" {
		t.Fatal(list)
	}
	c := s.Comments["c"]
	c.Body = strings.Repeat("x", 192<<10)
	s.Comments["c"] = c
	list = read("thread.get", collaboration.Request{Target: "t"})
	if len(list["comments"].([]collaboration.Comment)) != 1 || list["nextCursor"] != "c" {
		t.Fatal("missing response size boundary")
	}
	if len(s.Comments["c"].History) != 1 || s.Comments["d"].Body != "removed" || s.Comments["d"].Parent != "" {
		t.Fatal("live comments changed")
	}
}
func TestRegistrationKeepsQueriesAndWorkspaceRoutesOutOfStoreWrites(t *testing.T) {
	h := &testHost{}
	f := Feature()
	if len(f.Commands) != 28 || len(f.States) != 1 || len(f.Parts) != 1 || f.States[0].ID != string(StateID) {
		t.Fatal("incomplete registration")
	}
	if n := reflect.TypeFor[Host]().NumMethod(); n > 12 {
		t.Fatal("large interface", n)
	}
	seen := map[string]bool{}
	ids := WriteIDs()
	if len(ids) != 21 {
		t.Fatal(ids)
	}
	for _, cmd := range f.Commands {
		d := cmd.Definition()
		if seen[d.ID] {
			t.Fatal("duplicate", d.ID)
		}
		seen[d.ID] = true
		if cmd.Query() {
			if slices.Contains(ids, d.ID) || d.State != feature.StateObservation || d.Result != feature.ResultObservation || d.Admission != feature.AdmitResolved {
				t.Fatal("query writes", d)
			}
			if _, failure := cmd.Answer(h, json.RawMessage(`{"limit":-1}`)); failure == nil || failure.Code != "invalid_arguments" || failure.Message != "无效查询参数" {
				t.Fatal("malformed query detail leaked", d.ID, failure)
			}
			if _, failure := cmd.Answer(h, json.RawMessage(`{}`)); failure == nil || failure.Code != "invalid_target" {
				t.Fatal(d.ID, failure)
			}
			continue
		}
		if d.State == StateID {
			if !slices.Contains(ids, d.ID) || d.ArgumentLimit != 256<<10 || d.Result != feature.ResultCollaboration || !d.ApplicationControl || d.Async != (&Change{id: d.ID}).CanRead() {
				t.Fatal(d.ID)
			}
			if _, err := cmd.Prepare(h, json.RawMessage(`{}`)); err == nil || !strings.Contains(err.Error(), "存储不可用") {
				t.Fatal(d.ID, err)
			}
		} else {
			if d.State != feature.StateWorkspace || d.Needs != feature.NeedsPage || !d.Async || !d.Candidate || d.Result != feature.ResultRepository || slices.Contains(ids, d.ID) {
				t.Fatal("navigation changed", d.ID)
			}
			if _, err := cmd.Prepare(h, json.RawMessage(`{"repository":"r","page":"p","target":"entry"}`)); err != nil {
				t.Fatal(err)
			}
			got := h.plans[len(h.plans)-1]
			if got.Command != d.ID || got.Repository != "r" || got.Page != "p" || got.Target != "entry" || got.Change != nil {
				t.Fatal(got)
			}
		}
		if _, err := cmd.Prepare(h, json.RawMessage(`{"invalidArgument":true}`)); err == nil {
			t.Fatal("unknown input", d.ID)
		}
	}
	ids[0] = "todo.open"
	if slices.Contains(WriteIDs(), "todo.open") || len(h.plans) != 3 {
		t.Fatal("writable navigation")
	}
	if got := Summary(nil, "missing"); got["available"] != false || got["externalWriteDefault"] != false || got["error"] != "missing" {
		t.Fatal(got)
	}
}
func TestDraftOverviewOrdersAndRedactsClientDetails(t *testing.T) {
	drafts := map[string]collaboration.Draft{
		"b": {ID: "b", Space: "s", Updated: 30}, "a": {ID: "a", Space: "s", Updated: 30}, "older": {ID: "older", Space: "s", Updated: 2}, "other": {ID: "other", Space: "else", Updated: 40},
	}
	// A map supplies no order. Exercise both age directions independently
	// of the input permutation chosen for sorting the overview.
	if compareDrafts(drafts["b"], drafts["older"]) >= 0 || compareDrafts(drafts["older"], drafts["b"]) <= 0 ||
		compareDrafts(drafts["a"], drafts["b"]) >= 0 || compareDrafts(drafts["b"], drafts["a"]) <= 0 ||
		compareDrafts(drafts["b"], drafts["b"]) != 0 {
		t.Fatal("drafts must sort newest first, breaking ties by ID")
	}
	rows := OrderedDrafts(drafts, "s")
	if len(rows) != 3 || rows[0].ID != "a" || rows[1].ID != "b" || rows[2].ID != "older" || OrderedDrafts(drafts, "")[0].ID != "other" {
		t.Fatal(rows)
	}
	s := collaboration.NewState()
	s.Drafts = drafts
	s.Grants["0"] = collaboration.Grant{ID: "0", Name: "z", Revoked: true}
	s.Grants["1"] = collaboration.Grant{ID: "1", Name: "alpha", ScopeMode: "all", Scope: "except", Hash: "private-hash", CLIAccess: collaboration.CLIRead}
	s.Grants["2"] = collaboration.Grant{ID: "2", Name: "alpha", Space: "legacy", CLIAccess: "unrecognized"}
	s.Grants["3"] = collaboration.Grant{ID: "3", Name: "beta", Disabled: true}
	clients := VisibleGrants(s)
	b, _ := json.Marshal(clients)
	if len(clients) != 3 || clients[0].ID != "1" || clients[0].Permission != collaboration.CLIRead || clients[1].ID != "2" || clients[1].Mode != "selected" || clients[1].Repositories != "legacy" || clients[1].Permission != "none" || !clients[2].Disabled || strings.Contains(string(b), "private-hash") {
		t.Fatal("client projection")
	}
	v := Local{}.Issued("one", "transient")
	if v.DisplayedSecret("two") != "" || v.DisplayedSecret("one") != "transient" {
		t.Fatal("wrong one-time view")
	}
	wait := Opening{Draft: drafts["a"]}
	if _, ok := wait.LiveDraft(s, v); !ok {
		t.Fatal("lost draft")
	}
	if _, ok := wait.LiveDraft(s, v.WithPending(collaboration.Draft{ID: "a", Body: "newer"})); ok {
		t.Fatal("resumed over newer input")
	}
	delete(s.Drafts, "a")
	if _, ok := wait.LiveDraft(s, v); ok {
		t.Fatal("deleted draft resumed")
	}
}
