package discussion

import (
	"errors"
	"slices"
	"testing"

	"xggit/internal/collaboration"
	"xggit/internal/pagekind"
	"xggit/internal/repocatalog"
)

func TestBoundaryDraftInputOnlyBlocksOverwritingTheSameEditor(t *testing.T) {
	h := storeHost(t)
	r := collaboration.Request{Kind: "todo:new", DraftID: "p/todo:new", RequestID: "save", Page: "p", Repository: "s", Title: "new title", Body: "new body"}
	h.page.Notes = Todo().WithView(View{Editing: r.Kind})
	input := Input{Request: r, Editing: r.Kind, BeforeBody: "old", BeforeTitle: "old"}
	check := func(v Input, target, allowed bool) {
		t.Helper()
		h.editors = []Editor{{Target: target, Input: &v}}
		change, err := Resolve(h, "collaboration.draft", r)
		if (err == nil) != allowed {
			t.Fatalf("unexpected handoff for %+v, allowed %t, error %v", v, allowed, err)
		}
		if allowed && change.next.Drafts[r.DraftID].Body != "new body" {
			t.Fatal("missing candidate")
		}
	}
	check(input, true, true)
	for _, field := range []string{"title", "body"} {
		next := input
		if field == "title" {
			next.Request.Title = "before"
		} else {
			next.Request.Body = "before"
		}
		check(next, true, false)
		check(next, false, true)
		other := next
		other.Request.DraftID = "other"
		check(other, true, true)
		other = next
		other.Editing = "other"
		check(other, true, true)
		next.BeforeTitle, next.BeforeBody = next.Request.Title, next.Request.Body
		check(next, true, true)
		next.Composing = true
		check(next, true, false)
	}
	h.editors = []Editor{{Target: true}}
	resolve(t, h, "collaboration.draft", r)
}
func TestBoundaryHandoffRevalidatesTheSourceBeforeMovingTheDraft(t *testing.T) {
	h := storeHost(t)
	s := discussionData()
	d := collaboration.Draft{ID: "old/todo:one", Kind: "todo:one", Space: "s", Page: "old", Body: "before"}
	s.Drafts[d.ID] = d
	if err := h.access.Store.Commit(0, s); err != nil {
		t.Fatal(err)
	}
	r := collaboration.Request{Kind: "resume", Target: d.ID, Repository: "s", Page: "p"}
	h.editors = []Editor{{Page: d.Page, Editing: d.Kind, Active: true, SameSource: true}}
	stop := errors.New("still typing")
	h.handoff = func(active bool) error {
		if !active {
			t.Error("destination handed off first")
		}
		return stop
	}
	if _, err := Resolve(h, "collaboration.view", r); !errors.Is(err, stop) {
		t.Fatal(err)
	}
	h.handoffs = nil
	h.handoff = func(active bool) error {
		if !active {
			t.Error("source handoff skipped")
		}
		h.handoff = nil
		next := h.access.Store.Snapshot()
		d.Body = "after"
		next.Drafts[d.ID] = d
		return h.access.Store.Commit(next.Revision, next)
	}
	v := resolve(t, h, "collaboration.view", r)
	if !slices.Equal(h.handoffs, []bool{true, true, false}) || v.view.Selected != "one" || v.view.Editing != d.Kind || v.next.Drafts["p/todo:one"].Body != "after" || !v.changed {
		t.Fatal("migrated stale draft", h.handoffs)
	}
	for _, other := range []Editor{{Page: "other", Editing: d.Kind}, {Page: d.Page, Editing: "different"}} {
		h.editors = []Editor{other}
		resolve(t, h, "collaboration.view", r)
	}
	h.editors = nil
	h.page.Kind = pagekind.History
	h.page.Notes = State{}
	h.page.ID = "old"
	d.Anchor = collaboration.Anchor{Kind: "line", Path: "file.go", Line: 3, EndLine: 3}
	h.access.Local = Local{}.WithPending(d)
	if change := resolve(t, h, "collaboration.view", r); change.view.Open || !change.view.Expanded[collaboration.AnchorEditor(d.Anchor)] || change.next.Drafts[d.ID].Recovered {
		t.Fatal("inline editor moved or opened a whole panel")
	}
	d.Space = "other"
	h.access.Local = h.access.Local.WithPending(d)
	rejected(t, h, "collaboration.view", r, "不存在")
}
func TestBoundaryContentOnlyTodoUsesCatalogWithoutAnOpenPage(t *testing.T) {
	h := storeHost(t)
	catalog, err := repocatalog.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(catalog.Close)
	h.access.Catalog = catalog
	path := t.TempDir()
	err = catalog.Update(catalog.Revision(), nil, func(c *repocatalog.Catalog) error {
		return c.ImportLegacy(repocatalog.LegacySnapshot{GitExecutable: "git", Repositories: []repocatalog.LegacyRepository{{Location: path, Path: path}}})
	})
	if err != nil {
		t.Fatal(err)
	}
	ref, ok := catalog.Snapshot().Resolve(path)
	if !ok {
		t.Fatal("missing test entry")
	}
	h.page.Space = ref.EntryID
	created := resolve(t, h, "todo.create", collaboration.Request{Repository: path, Page: "p", RequestID: "first", Title: "before"})
	commitChange(t, created)
	h.pageErr = errors.New("no open page")
	edit := collaboration.Request{Repository: path, RequestID: "update", Target: created.result.ID, ExpectedRevision: created.result.Revision, Title: "after"}
	v := resolve(t, h, "todo.update", edit)
	if !v.local || !v.changed || v.Target().Path != ref.EntryID || v.next.Todos[edit.Target].Title != "after" {
		t.Fatal("did not bind catalog entry")
	}
	for _, change := range []func(*collaboration.Request){func(r *collaboration.Request) { r.Page = "live" }, func(r *collaboration.Request) { r.DraftID = "live/edit" }, func(r *collaboration.Request) { r.Repository = "" }} {
		other := edit
		change(&other)
		rejected(t, h, "todo.update", other, "no open page")
	}
	other := edit
	other.Repository = "unknown"
	rejected(t, h, "todo.update", other, "登记")
	h.access.Actor = &collaboration.Actor{ID: "client", Kind: "agent"}
	rejected(t, h, "todo.update", edit, "no open page")
}
func TestBoundaryItemNoteCannotCarryAnotherItemEdit(t *testing.T) {
	h := storeHost(t)
	s := discussionData()
	item := s.Todos["one"]
	item.Type = collaboration.TodoComposite
	item.Actor = collaboration.Actor{ID: "local-user", Kind: "user", Name: "你"}
	item.Items[0].Kind, item.Items[0].Target = "todo", "two"
	item.Items[0].ProposedBy = item.Actor
	s.Todos[item.ID] = item
	kind := "item-note:one:ref"
	r := collaboration.Request{Kind: kind, Repository: "s", Page: "p", DraftID: "p/" + kind, RequestID: "note", Body: "updated", Target: "one", ExpectedRevision: item.Revision}
	s.Drafts[r.DraftID] = collaboration.Draft{ID: r.DraftID, Space: "s", Kind: kind, Page: "p", Target: "one", Body: r.Body, BaseRevision: item.Revision}
	if err := h.access.Store.Commit(0, s); err != nil {
		t.Fatal(err)
	}
	rejected(t, h, "todo.update", r, "引用说明")
	h.page.Notes = Todo().WithView(View{Editing: kind})
	for _, change := range []func(*collaboration.Request){
		func(r *collaboration.Request) { r.Kind = "item-note:one" }, func(r *collaboration.Request) { r.Target = "two" },
		func(r *collaboration.Request) { r.DraftID = "q/" + kind }, func(r *collaboration.Request) {
			r.ItemChanges = []collaboration.TodoItemChange{{Action: "remove", ID: "ref"}}
		},
	} {
		other := r
		change(&other)
		rejected(t, h, "todo.update", other, "引用说明")
	}
	v := resolve(t, h, "todo.update", r)
	if got := v.next.Todos["one"].Items[0].Note; got != "updated" || s.Todos["one"].Items[0].Note != "note" {
		t.Fatal("reference update lost or shared")
	}
}
