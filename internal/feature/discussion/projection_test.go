package discussion

import (
	"reflect"
	"strings"
	"testing"

	"xggit/internal/collaboration"
	"xggit/internal/collaborationview"
	"xggit/internal/pagekind"
	"xggit/internal/workingcommentread"
	"xggit/internal/workspacesnapshot"
)

func projectionFixture() (Published, *Projection) {
	s := discussionData()
	delete(s.Todos, "foreign")
	delete(s.Threads, "z")
	t := s.Todos["one"]
	t.ThreadIDs = []string{"t"}
	s.Todos[t.ID] = t
	th := s.Threads["t"]
	th.TodoIDs = []string{"one"}
	s.Threads["t"] = th
	return Published{state: s}, &Projection{space: "s", state: s, generation: 2}
}
func sameText(s string) string { return s }

func TestPublishedNeverLendsPrivateMapsToReaderOrList(t *testing.T) {
	published, p := projectionFixture()
	a := collaboration.Anchor{Kind: "line", Path: "a.go", Worktree: "work", Line: 1, EndLine: 2}
	p.state.Threads["line"] = collaboration.Thread{ID: "line", Space: "s", Anchor: a}
	p.state.Threads["foreign"] = collaboration.Thread{ID: "foreign", Space: "other", Anchor: collaboration.Anchor{Kind: "line", Path: "foreign", Worktree: "other"}}
	for _, v := range []any{published, Matches{}} {
		for _, f := range reflect.VisibleFields(reflect.TypeOf(v)) {
			if f.IsExported() {
				t.Fatalf("%s exposes %s", reflect.TypeOf(v), f.Name)
			}
		}
	}
	anchors := published.WorkingAnchors("work")
	if len(anchors) != 2 || anchors["line"] != a {
		t.Fatal(anchors)
	}
	delete(anchors, "line")
	anchors["t"] = collaboration.Anchor{}
	if again := published.WorkingAnchors("work"); again["line"] != a || again["t"].Kind != "working" {
		t.Fatal("mutable worker input escaped")
	}
	count := 0
	for id, anchor := range published.LineAnchors("s") {
		count++
		if id != "line" || anchor != a {
			t.Fatal(id, anchor)
		}
		anchor.Path = "changed"
	}
	if count != 1 || p.state.Threads["line"].Anchor != a {
		t.Fatal("foreign line or alias")
	}
	if p.HasCommentsIndex() || p.HasEntries() {
		t.Fatal("eager body or list")
	}
	got := p.CurrentLine(a, WorkingRows{byID: map[string]workingcommentread.Location{"line": {Status: "current", Line: 12}}})
	if got.Line != 12 || p.HasCommentsIndex() {
		t.Fatal("line lookup built the body index")
	}
	var list ListCache
	var rows RowsCache
	render := func() collaborationview.Model {
		notes := Todo().WithView(View{Selected: "one", Expanded: map[string]bool{"todo:one": true}})
		m := collaborationview.Model{Selected: "one", Page: "p", Filter: "all"}
		p.Render(&m, published, &RenderInput{Notes: notes, Kind: pagekind.Todo, Split: 220, HashLength: 8}, &list, &rows, sameText)
		return m
	}
	view := render()
	if len(view.Entries) < 2 || view.SelectedEntry == nil || view.SelectedTodo == nil || len(view.Comments) != 2 || len(view.Threads) != 1 || view.Split != 220 || view.SelectedTodo.Anchor.Patch != "" || view.SelectedTodo.Items != nil || view.Threads[0].Anchor.Patch != "" || len(view.Threads[0].TodoIDs) != 1 || !p.HasCommentsIndex() || p.IndexedComments("t") != 2 {
		t.Fatalf("invalid list: entries %d comments %d threads %d", len(view.Entries), len(view.Comments), len(view.Threads))
	}
	view.SelectedEntry.Title = "changed"
	view.SelectedTodo.ThreadIDs[0] = "changed"
	view.Threads[0].TodoIDs[0] = "changed"
	view.Entries[0].Title = "changed"
	view.Comments[0].Body = "changed"
	view.TodoTitles["one"] = "changed"
	again := render()
	if list.Builds() != 1 || rows.Builds() != 1 || again.SelectedEntry.Title == "changed" || again.SelectedTodo.ThreadIDs[0] != "t" || again.Threads[0].TodoIDs[0] != "one" || again.Entries[0].Title == "changed" || again.Comments[0].Body == "changed" || again.TodoTitles["one"] != "alpha" {
		t.Fatal("list cache shared mutable values")
	}
	if p.state.Threads["t"].TodoIDs[0] != "one" || p.state.Todos["one"].ThreadIDs[0] != "t" || p.state.Threads["t"].Anchor.Patch == "" {
		t.Fatal("render modified published state")
	}
}
func TestFindCacheKeepsRangesPrivateAndBranchKeysSeparate(t *testing.T) {
	raw := []collaboration.Entry{
		{ID: "one", Kind: "todo", Title: "Needle text", Status: "open", PublicNumber: 3},
		{ID: "two", Kind: "thread", Title: "other", Status: "open", Body: "has needle", Anchor: collaboration.Anchor{OID: "1"}},
		{ID: "three", Kind: "thread", Title: "third", Status: "open", Anchor: collaboration.Anchor{OID: "2"}},
	}
	p := FromEntries(raw)
	raw[0].Title = "changed"
	var find FindCache
	var rows RowsCache
	v := List{Query: "filter", Filter: "all", Find: workspacesnapshot.AppListFind{Enabled: true, Query: " needle "}}
	entries, issue := rows.Filtered(p, v, BranchIndex{}, "")
	if len(entries) != 3 || issue != "" || entries[0].Title != "Needle text" {
		t.Fatal(entries, issue)
	}
	match := find.Results(p, entries, v, BranchIndex{}, "")
	title := match.Highlights()
	if len(title) != 2 || len(title["one"].Title) != 1 || len(title["two"].Excerpt) != 1 {
		t.Fatal(title)
	}
	title["one"].Title[0].End = 99
	title["two"].Excerpt[0].End = 88
	delete(title, "two")
	entries[0].Title = "changed"
	entries, _ = rows.Filtered(p, v, BranchIndex{}, "")
	again := find.Results(p, entries, v, BranchIndex{}, "")
	copied := again.Highlights()
	if copied["one"].Title[0].End != 6 || copied["two"].Excerpt[0].End == 88 || entries[0].Title == "changed" || rows.Builds() != 1 {
		t.Fatal("caller modified cached rows or ranges")
	}
	if i, n := again.Count("two"); i != 2 || n != 2 || again.Row(1) != 1 || again.Step("two", "next").ID != "one" {
		t.Fatal(i, n)
	}
	v.Branch = "main"
	pending := PendingIndex("key")
	if got, issue := rows.Filtered(p, v, pending, "key"); len(got) != 0 || issue == "" || pending.Ready() || pending.Key() != "key" {
		t.Fatal("pending branch exposed rows")
	}
	b := BranchIndex{ready: true, key: "key", matches: map[string]bool{"1": true}, err: "partial"}
	if got, issue := rows.Filtered(p, v, b, "key"); len(got) != 2 || got[1].ID != "two" || issue != b.Issue() || !b.Matches("1") || b.Matches("2") {
		t.Fatal(got, issue)
	}
	if got, issue := rows.Filtered(p, v, b, "other"); len(got) != 0 || !strings.Contains(issue, "partial") {
		t.Fatal("stale branch exposed rows")
	}
	if hits := find.Results(p, nil, List{}, b, ""); hits.Highlights() != nil {
		t.Fatal("stale matches")
	}
	if m := SearchMatch(entries[0], "#3"); len(m.Number) != 1 || m.Number[0].End != 2 {
		t.Fatal("public number search")
	}
	if m := MatchRanges("Kk", "k", -1); len(m) != 2 || m[0].End != 3 || m[1].Start != 3 || m[1].End != 4 {
		t.Fatal("wrong original byte offsets", m)
	}
	if m := MatchRanges("aba", "a", 1); len(m) != 1 || m[0].Start != 0 {
		t.Fatal(m)
	}
	if m := SearchMatch(collaboration.Entry{Title: strings.Repeat("a", 39) + "word"}, "word"); m.Snippet == "" || len(m.Excerpt) == 0 {
		t.Fatal("far match lost")
	}
}
func TestWorkingProjectionDefersBodiesAndTracksConfirmedRevision(t *testing.T) {
	published, p := projectionFixture()
	notes := State{}.WithView(View{Open: true, HistoryOpen: true, HistoryThread: "t", HistoryConfirm: "t", HistoryConfirmRevision: 4})
	anchor := collaboration.Anchor{Kind: "working", Worktree: "work", Source: "all"}
	rows := map[string]workingcommentread.Location{"t": {Status: "history", Path: "old.go", Line: 8}}
	v := p.WorkingSummary(notes, anchor, "work", rows, 8, true)
	if !v.Overview || v.Revision != 8 || v.Thread != "t" || v.ConfirmedRevision != 4 || v.History != 1 || v.Locations["t"].Path != "old.go" || p.HasCommentsIndex() {
		t.Fatal(v)
	}
	v = p.WorkingSummary(notes, anchor, "work", nil, 8, false)
	if v.Pending != 1 || v.History != 0 || v.Locations != nil || v.Revision != 0 {
		t.Fatal(v)
	}
	in := RenderInput{Notes: notes, Kind: pagekind.Working, Worktree: "work", Anchor: anchor, Locations: WorkingRows{byID: rows}, LocationRevision: 8}
	render := func() collaborationview.Model {
		m := collaborationview.Model{Page: "p", Compact: true}
		p.Render(&m, published, &in, &ListCache{}, &RowsCache{}, sameText)
		return m
	}
	view := render()
	if !view.WorkingHistory || !view.HistoryOpen || view.HistoryCount != 1 || len(view.History) != 1 || !view.History[0].Confirm || !view.History[0].Open || len(view.History[0].Comments) != 2 || view.History[0].Replies != 1 || view.WorkingLocationRevision != 8 || p.HasEntries() {
		t.Fatal("history body not bound to current record")
	}
	rows["t"] = workingcommentread.Location{Status: "current"}
	if current := render(); len(current.Threads) != 1 || len(current.History) != 0 || current.WorkingOrigins["t"] == "" {
		t.Fatal("overview lost original scope")
	}
	if label := Origin(collaboration.Anchor{Side: "old", Source: "staged", Path: "a", Line: 1, EndLine: 5}, sameText); !strings.Contains(label, "旧版") || !strings.Contains(label, "L1–5") {
		t.Fatal(label)
	}
}
