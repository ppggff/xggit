package discussion

import (
	"iter"
	"reflect"
	"slices"
	"strings"
	"testing"

	"xggit/internal/collaboration"
	"xggit/internal/feature"
	"xggit/internal/featuretest"
	"xggit/internal/gitread"
	"xggit/internal/listfind"
	"xggit/internal/pagekind"
	"xggit/internal/workspacesnapshot"
)

type testHost struct {
	featuretest.Host
	page     Page
	pageErr  error
	access   Environment
	editors  []Editor
	reading  PanelReading
	hits     []listfind.Hit
	handoffs []bool
	handoff  func(bool) error
	plans    []Plan
}

func (h *testHost) Resources() Environment { return h.access }
func (h *testHost) Page(command string, r collaboration.Request) (Page, error) {
	return h.page, h.pageErr
}
func (h *testHost) Editors(space string) iter.Seq[Editor] { return slices.Values(h.editors) }
func (h *testHost) Panel(target string) PanelReading      { return h.reading }
func (h *testHost) FindHits(v List) Matches               { return Matches{hits: h.hits} }
func (h *testHost) Lookup(id string, r collaboration.Request) Observation {
	if h.pageErr != nil || h.access.Store == nil {
		return Observation{}
	}
	return Observation{Ready: true, State: h.access.Store.NumberedSnapshot(), Space: h.page.Space, External: h.access.Actor != nil}
}
func (h *testHost) Handoff(active bool) error {
	h.handoffs = append(h.handoffs, active)
	if h.handoff != nil {
		return h.handoff(active)
	}
	return nil
}
func (h *testHost) Coordinate(v Plan) (feature.Intent[Host], error) {
	h.plans = append(h.plans, v)
	return nil, nil
}
func discussionPage() Page {
	return Page{ID: "p", Space: "s", Kind: pagekind.Todo, Notes: Todo(), Location: "work", Commit: "1", Content: Content{Anchor: collaboration.Anchor{Kind: "commit", OID: "1"}}, FindSerial: 7, Commits: func(yield func(int, gitread.Commit) bool) { yield(0, gitread.Commit{OID: "2"}) }}
}
func discussionData() collaboration.State {
	s := collaboration.NewState()
	s.Revision = 9
	s.Todos["one"] = collaboration.Todo{ID: "one", Space: "s", Title: "alpha", Body: "first body", Revision: 5, Status: "open", Anchor: collaboration.Anchor{Kind: "commit", OID: "1", Patch: "patch"}, Items: []collaboration.TodoItem{{ID: "ref", Note: "note"}}}
	s.Todos["two"] = collaboration.Todo{ID: "two", Space: "s", Title: "beta", Body: "second body", Status: "done", Revision: 8}
	s.Todos["foreign"] = collaboration.Todo{ID: "foreign", Space: "other", Title: "other"}
	s.Threads["t"] = collaboration.Thread{ID: "t", Space: "s", Root: "c", Anchor: collaboration.Anchor{Kind: "working", Worktree: "work", Source: "staged", Patch: "patch"}, Revision: 4}
	s.Threads["z"] = collaboration.Thread{ID: "z", Space: "other"}
	s.Comments["c"] = collaboration.Comment{ID: "c", Body: "root", Thread: "t", Revision: 7, History: []collaboration.Edit{{Body: "previous"}}}
	s.Comments["d"] = collaboration.Comment{ID: "d", Body: "removed", Thread: "t", Retracted: true}
	return s
}
func transform(h *testHost, state collaboration.State, r collaboration.Request) (View, *Change, error) {
	v := &Change{id: "collaboration.view", before: state, request: r}
	view := h.page.Notes.View()
	err := v.transform(h, h.access, h.page, &view)
	return view, v, err
}
func TestViewValidatesTargetsAndReadingCoordinates(t *testing.T) {
	h := &testHost{page: discussionPage()}
	state := discussionData()
	for _, r := range []collaboration.Request{
		{Kind: "split", Body: "79.9"}, {Kind: "split", Body: "4001"}, {Kind: "split", Body: "NaN"},
		{Kind: "expand", Status: "ok"}, {Kind: "tag", Target: "other"}, {Kind: "branch", Target: "absent"},
		{Kind: "scroll", Status: "0", Body: "-1"}, {Kind: "scroll", Status: "1e9", Body: "20"},
		{Kind: "scroll", Status: "nan", Body: "4"}, {Kind: "scroll", Status: "1", Body: "+Inf"},
		{Kind: "collapse", Target: "absent", Status: "true"}, {Kind: "collapse", Target: "c", Status: "ok"},
		{Kind: "select", Target: "foreign"}, {Kind: "select", Target: "thread:z"}, {Kind: "select", Target: "thread:none"},
		{Kind: "edit", Target: "drafts"}, {Kind: "edit", Target: "grants"}, {Kind: "?", Target: "no"},
		{Kind: "resume", Target: "none"}, {Kind: "rebase"}, {Kind: "history-toggle"}, {Kind: "history-confirm", Target: "t"},
	} {
		if _, _, err := transform(h, state, r); err == nil {
			t.Fatalf("accepted %+v", r)
		}
	}
	for _, text := range []string{"80", "4000"} {
		v, _, err := transform(h, state, collaboration.Request{Kind: "split", Body: text})
		if err != nil || v.Split != 80 && v.Split != 4000 {
			t.Fatal(text, err)
		}
	}
	apply := func(r collaboration.Request) View {
		got, c, err := transform(h, state, r)
		if err != nil || c.next.Version != 0 || c.changed {
			t.Fatal(r.Kind, err)
		}
		h.page.Notes = h.page.Notes.WithView(got)
		return got
	}
	if v := apply(collaboration.Request{Kind: "new"}); v.Editing != "new" || v.Selected != "" {
		t.Fatal(v)
	}
	if v := apply(collaboration.Request{Kind: "thread", Target: "t"}); v.Thread != "t" {
		t.Fatal(v)
	}
	if v := apply(collaboration.Request{Kind: "select", Target: "thread:t"}); v.Selected != "thread:t" || v.Editing != "" || v.Thread != "" {
		t.Fatal(v)
	}
	apply(collaboration.Request{Kind: "select", Target: "one"})
	if v := apply(collaboration.Request{Kind: "edit", Target: "todo:one"}); v.Editing != "todo:one" || !v.Expanded["todo:one"] {
		t.Fatal(v)
	}
	if v := apply(collaboration.Request{Kind: "filter", Status: "done", Title: "query"}); v.Filter != "done" || v.Query != "query" {
		t.Fatal(v)
	}
	if v := apply(collaboration.Request{Kind: "tag", Target: "composite"}); v.Tag != "composite" {
		t.Fatal(v)
	}
	if v := apply(collaboration.Request{Kind: "collapse", Target: "c", Status: "true"}); !v.Collapsed["c"] {
		t.Fatal(v)
	}
	if v := apply(collaboration.Request{Kind: "collapse", Target: "c", Status: "false"}); v.Collapsed != nil {
		t.Fatal(v)
	}
	if v := apply(collaboration.Request{Kind: "toggle"}); !v.Open {
		t.Fatal(v)
	}
	if v := apply(collaboration.Request{Kind: "close"}); v.Editing != "" || v.Open {
		t.Fatal(v)
	}
	apply(collaboration.Request{Kind: "scroll", Body: "14", Status: "9"})
	r := collaboration.Request{Kind: "scroll", Body: "2.5", Status: "18", Source: "todo:one", Reading: &collaboration.DiscussionAnchor{RowKey: "comment/c", Ordinal: 3}}
	if v := apply(r); v.DiscussionReading["todo:one"].Offset != 2.5 || v.DiscussionReading["todo:one"].Ordinal != 3 || v.ListScroll != 18 || v.Scroll != 14 {
		t.Fatal(v)
	}
	for _, bad := range []collaboration.DiscussionAnchor{{RowKey: ""}, {RowKey: strings.Repeat("a", 513)}, {RowKey: "c", Ordinal: -1}, {RowKey: "c", Ordinal: 100000001}} {
		r.Reading = &bad
		if _, _, err := transform(h, state, r); err == nil {
			t.Fatal("bad row accepted")
		}
	}
	r.Reading = &collaboration.DiscussionAnchor{RowKey: "c"}
	r.Source = "todo:two"
	if _, _, err := transform(h, state, r); err == nil {
		t.Fatal("stale selection accepted")
	}
	r.Target = "wrong"
	r.Source = "todo:one"
	if _, _, err := transform(h, state, r); err == nil {
		t.Fatal("foreign panel accepted")
	}
}
func TestViewWorkingHistoryAndInlinePositions(t *testing.T) {
	h := &testHost{page: discussionPage()}
	h.page.Kind, h.page.Notes = pagekind.Working, State{}
	s := discussionData()
	apply := func(r collaboration.Request) View {
		v, _, err := transform(h, s, r)
		if err != nil {
			t.Fatal(r.Kind, err)
		}
		h.page.Notes = h.page.Notes.WithView(v)
		return v
	}
	if v := apply(collaboration.Request{Kind: "history-toggle"}); !v.HistoryOpen {
		t.Fatal(v)
	}
	if v := apply(collaboration.Request{Kind: "history-thread", Target: "t"}); v.HistoryThread != "t" {
		t.Fatal(v)
	}
	confirm := collaboration.Request{Kind: "history-confirm", Target: "t"}
	if _, _, err := transform(h, s, confirm); err == nil {
		t.Fatal("unverified position")
	}
	h.reading.Status = "history"
	if v := apply(confirm); v.HistoryConfirm != "t" || v.HistoryConfirmRevision != 4 {
		t.Fatal(v)
	}
	if v := apply(collaboration.Request{Kind: "history-cancel"}); v.HistoryConfirm != "" || v.HistoryConfirmRevision != 0 {
		t.Fatal(v)
	}
	if v := apply(collaboration.Request{Kind: "history-thread", Target: "t"}); v.HistoryThread != "" {
		t.Fatal(v)
	}
	h.page.Location = "other"
	if _, _, err := transform(h, s, confirm); err == nil {
		t.Fatal("another worktree accepted")
	}
	h.reading = PanelReading{Anchor: h.page.Content.Anchor}
	panel := collaboration.AnchorEditor(h.reading.Anchor)
	r := collaboration.Request{Kind: "scroll", Source: panel, Target: panel, Reading: &collaboration.DiscussionAnchor{RowKey: "top"}, Body: "4", Status: "7"}
	if _, _, err := transform(h, s, r); err == nil {
		t.Fatal("hidden panel accepted")
	}
	if v := apply(collaboration.Request{Kind: "expand", Target: panel, Status: "true"}); !v.Open {
		t.Fatal(v)
	}
	if v := apply(r); v.DiscussionReading[panel].Offset != 4 || v.ListScroll != 0 {
		t.Fatal(v)
	}
	r.Source, r.Target = "line", "line"
	if _, _, err := transform(h, s, r); err == nil {
		t.Fatal("unmounted line accepted")
	}
	h.reading.Line = true
	if v := apply(r); v.DiscussionReading["line"].RowKey != "top" {
		t.Fatal(v)
	}
	r.Reading = nil
	if v := apply(r); v.Positions["line"] != 4 {
		t.Fatal(v)
	}
}
func TestViewResumePreservesAnchorAndRejectsCollisions(t *testing.T) {
	h := &testHost{page: discussionPage()}
	s := discussionData()
	old := collaboration.Draft{ID: "old/reply:t", Page: "old", Kind: "reply:t", Space: "s", Body: "saved"}
	s.Drafts[old.ID] = old
	r := collaboration.Request{Kind: "resume", Target: old.ID}
	d := old
	d.Body = "pending"
	h.access.Local = h.access.Local.WithPending(d)
	v, c, err := transform(h, s, r)
	next := c.next.Drafts["p/reply:t"]
	if err != nil || next.ID != "p/reply:t" || !next.Recovered || next.Body != "pending" || next.Page != "p" || v.Selected != "thread:t" || v.Thread != "t" || !v.Expanded["todo:thread:t"] || !v.Open || v.Editing != "reply:t" || s.Drafts[old.ID] != old || len(c.next.Drafts) != 1 {
		t.Fatal(v, next, err)
	}
	c.view = &v
	applied := c.Applied("p", pagekind.Todo, h.page.Notes, h.access.Local)
	if applied.PreviousEditor != old.Kind || applied.PreviousPage != "old" || applied.Local.Count() != 0 || !applied.ShowDetails || !reflect.DeepEqual(applied.State.View(), v) {
		t.Fatal("wrong source handoff")
	}
	h.editors = []Editor{{Page: old.Page, Editing: old.Kind}}
	if _, _, err := transform(h, s, r); err == nil {
		t.Fatal("cross-source editor migrated")
	}
	h.editors[0].SameSource = true
	h.access.Local = h.access.Local.WithPending(next)
	if _, _, err := transform(h, s, r); err == nil {
		t.Fatal("overwrote pending destination")
	}
	h.access.Local = h.access.Local.WithoutPending(next.ID)
	s.Drafts[next.ID] = next
	if _, _, err := transform(h, s, r); err == nil {
		t.Fatal("overwrote stored destination")
	}
	delete(s.Drafts, next.ID)
	h.page.Kind = pagekind.History
	if _, _, err := transform(h, s, r); err == nil {
		t.Fatal("resumed into unrelated history")
	}
	h.page = discussionPage()
	h.page.Notes = h.page.Notes.WithView(View{Editing: "todo:one"})
	draft := collaboration.Draft{ID: "p/todo:one", Kind: "todo:one", Page: "p", Space: "s", BaseRevision: 1, Body: "mine"}
	s.Drafts[draft.ID] = draft
	_, c, err = transform(h, s, collaboration.Request{Kind: "rebase"})
	if err != nil || c.next.Drafts[draft.ID].BaseRevision != 5 || c.next.Drafts[draft.ID].Body != "mine" || s.Drafts[draft.ID].BaseRevision != 1 {
		t.Fatal("rebase overwrote body or original", err)
	}
}
func TestFindStepsFollowCurrentRowsAndClearOnlyMatchingReveal(t *testing.T) {
	h := &testHost{page: discussionPage(), hits: []listfind.Hit{{ID: "first", Row: 0}, {ID: "last", Row: 2}}}
	v := View{Query: "filter"}
	for _, r := range []collaboration.Request{{Kind: "find-query", Title: "no"}, {Kind: "find-mode", Target: "?"}, {Kind: "find-query", Target: "?"}, {Kind: "find-move", Target: "next"}} {
		if err := prepareFind(h, h.page, &v, r); err == nil {
			t.Fatal(r)
		}
	}
	run := func(kind, target, q string) {
		if err := prepareFind(h, h.page, &v, collaboration.Request{Kind: kind, Target: target, Title: q}); err != nil {
			t.Fatal(err)
		}
	}
	run("find-query", "locate", "word")
	run("find-move", "previous", "")
	if v.Find.Current != "last" || v.FindReveal != 8 || v.List().ListQuery() != "" {
		t.Fatal(v)
	}
	run("find-query", "", "word")
	if v.Find.Current != "last" || v.FindReveal != 8 {
		t.Fatal("same query reset")
	}
	run("find-move", "next", "")
	if v.Find.Current != "first" {
		t.Fatal(v)
	}
	h.page.Notes = h.page.Notes.WithView(v)
	for _, rev := range []uint64{7, 8, 9} {
		next, _, err := transform(h, discussionData(), collaboration.Request{Kind: "scroll", Body: "0", Status: "0", ExpectedRevision: rev})
		if err != nil || (next.FindReveal == 0) != (rev == 8) {
			t.Fatal(rev, next, err)
		}
	}
	run("find-query", "", "other")
	if v.Find != (workspacesnapshot.AppListFind{Enabled: true, Query: "other"}) || v.FindReveal != 0 {
		t.Fatal(v)
	}
	h.hits = nil
	run("find-move", "next", "")
	if v.Find.Current != "" || v.FindReveal != 0 {
		t.Fatal(v)
	}
	run("find-mode", "filter", "")
	if v.Find.Enabled || v.List().ListQuery() != "filter" {
		t.Fatal(v)
	}
}
