package discussion

import (
	"errors"
	"fmt"
	"iter"
	"slices"
	"testing"

	"xggit/internal/collaboration"
	"xggit/internal/collaborationview"
)

func TestOpenAliasesAndVisibleDraft(t *testing.T) {
	sessions := []int{1, 2, 3}
	tabs := map[int][]string{1: {"a"}, 2: {"b", "c"}, 3: {"d"}}
	w := Workspaces[int, string]{
		Sessions: func() iter.Seq2[int, int] { return slices.All(sessions) },
		Pages:    func(s int) iter.Seq2[int, string] { return slices.All(tabs[s]) },
		Key:      func(s int) string { return fmt.Sprint(s) }, Space: func(s int) string {
			if s == 3 {
				return "other"
			}
			return "shared"
		}, Identity: func(s int) string { return "repo" }, ID: func(p string) string { return p }}
	for _, v := range []struct {
		repo, page string
		owner      int
		target     string
	}{{"shared", "c", 2, "c"}, {"repo", "", 1, "a"}, {"2", "", 2, "b"}, {"", "", 0, ""}, {"2", "a", 0, ""}, {"missing", "", 0, ""}} {
		if s, p, err := w.Owner(v.repo, v.page, func(s int) string { return tabs[s][0] }); s != v.owner || p != v.target || (err != nil) != (v.owner == 0) {
			t.Fatalf("%v got %v %v %v", v, s, p, err)
		}
	}
	calls := 0
	editors := w.Editors("shared", 2, "c", func(s int, p string) bool { return s == 2 && p == "b" }, func(p string) string { return "draft/" + p }, func(s int, p string) *Input {
		calls++
		if s != 2 || p != "b" {
			t.Fatal(s, p)
		}
		return &Input{Composing: true}
	})
	for e := range editors {
		if e.Page != "a" {
			t.Fatal(e)
		}
		break
	}
	if calls != 0 {
		t.Fatal("read beyond first editor")
	}
	var out []Editor
	for e := range editors {
		out = append(out, e)
	}
	if calls != 1 || len(out) != 3 || out[0].SameSource || !out[1].Active || !out[1].Input.Composing || out[1].Target || !out[2].Target || out[2].Active || out[2].Editing != "draft/c" || !out[2].SameSource {
		t.Fatal(out)
	}
}

func TestResolveMarkBindsOnlySpaceAndLeavesOriginalRequest(t *testing.T) {
	r := collaboration.Request{Repository: "alias", MarkNumber: 2}
	if mark, err := ResolveMark("", r, nil); mark != nil || err != nil {
		t.Fatal(mark, err)
	}
	got, err := ResolveMark("s", r, func(v collaboration.Request) (collaboration.TodoItem, error) {
		if v.MarkNumber != 2 || v.Repository != "s" {
			t.Fatal(v)
		}
		return collaboration.TodoItem{ID: "ok"}, nil
	})
	if err != nil || got.ID != "ok" || r.Repository != "alias" {
		t.Fatal(got, err)
	}
	fail := errors.New("stale")
	if mark, err := ResolveMark("s", r, func(collaboration.Request) (collaboration.TodoItem, error) { return collaboration.TodoItem{}, fail }); mark != nil || err != fail {
		t.Fatal(mark, err)
	}
}
func TestSnapshotLookupAndReadAdmission(t *testing.T) {
	state := discussionData()
	state.Threads["one"] = collaboration.Thread{Space: "s", Anchor: collaboration.Anchor{Snapshot: "snap", Patch: "thread"}}
	space := func() string { return "s" }
	for _, id := range []string{"one", "thread:one"} {
		if got, err := SnapshotPatch(state, id, space); err != nil || got != "thread" {
			t.Fatal(got, err)
		}
	}
	delete(state.Threads, "one")
	if _, err := SnapshotPatch(state, "one", space); err == nil {
		t.Fatal("no snapshot")
	}
	todo := state.Todos["one"]
	todo.Anchor.Snapshot = "snap"
	state.Todos["one"] = todo
	if got, err := SnapshotPatch(state, "one", space); err != nil || got != "patch" {
		t.Fatal(got, err)
	}
	if _, err := SnapshotPatch(state, "one", func() string { return "other" }); err == nil {
		t.Fatal("foreign")
	}
	if _, err := SnapshotPatch(state, "missing", nil); err == nil {
		t.Fatal("missing")
	}
	h := storeHost(t)
	v := resolve(t, h, "todo.create", collaboration.Request{Repository: "s", Page: "p", Title: "first", RequestID: "new"})
	commitChange(t, v)
	id := v.Data().(collaboration.Result).ID
	for _, cmd := range []string{"todo.get", "todo.list"} {
		o := Observe(h.access.Store, "s", true, cmd, id)
		if o.Space != "s" || !o.Ready || !o.External || o.State.Todos[id].Title != "first" {
			t.Fatal(o)
		}
	}
	plan := Plan{Command: "todo.open", Target: id, Mode: "new"}
	if visit, err := plan.Visit(h.access.Store, space, nil); err != nil || !visit.NewTodo || visit.LocateComment {
		t.Fatal(visit, err)
	}
	if _, err := plan.Visit(nil, space, nil); err == nil {
		t.Fatal("store unavailable")
	}
	plan.Command = "comment.locate"
	if _, err := plan.Visit(nil, nil, func() bool { return true }); err == nil {
		t.Fatal("restoring")
	}
	if got, err := plan.Visit(nil, nil, func() bool { return false }); err != nil || !got.LocateComment || got.NewTodo {
		t.Fatal(got, err)
	}
	if _, err := (Plan{}).Visit(nil, nil, nil); err == nil {
		t.Fatal("unknown")
	}
	plan = Plan{Source: id, Target: "gone", Revision: "1"}
	if _, err := plan.ResolveItem(h.access.Store, false, nil, nil, nil); err == nil {
		t.Fatal("hidden")
	}
	if _, err := plan.ResolveItem(h.access.Store, true, func() string { return id }, func() bool { return false }, space); err == nil {
		t.Fatal("missing item")
	}
}
func TestListFindProjectsRowFromSameFilteredEntries(t *testing.T) {
	_, p := projectionFixture()
	p.IndexKey()
	var c FindCache
	var rows RowsCache
	var model collaborationview.Model
	v := List{FindReveal: 33}
	if v.FindIndex(nil) != "" {
		t.Fatal("index without branch")
	}
	v.Find.Enabled, v.Find.Query, v.Find.Current = true, "alpha", "one"
	for _, id := range []string{"one", "missing"} {
		got := c.Position(p, &rows, v, BranchIndex{}, "", id)
		match := id == "one"
		if got.Count != 1 || (got.Index == 1) != match || (got.Current.ID == "one") != match {
			t.Fatal("incorrect current match", id, got.Index, got.Current.ID)
		}
	}
	entries, m := c.FindRows(p, &rows, v, BranchIndex{}, "")
	m.ProjectFind(&model, v)
	if !model.LocateMode || model.LocateQuery != "alpha" || model.LocateReveal != 33 || model.LocateTarget != "one" || model.LocateCount != 1 || model.LocateIndex != 1 || entries[m.Row(0)].ID != "one" {
		t.Fatal(model.LocateTarget, model.LocateIndex, model.LocateCount)
	}
	v.Branch = "main"
	if v.FindIndex(func() string { return "key" }) != "key" {
		t.Fatal("wrong branch")
	}
}

func TestRetireEditorsByExactSpacePageAndDraft(t *testing.T) {
	pages := map[int][]string{1: {"p", "q"}, 2: {"p"}, 3: {"p"}}
	w := Workspaces[int, string]{Sessions: func() iter.Seq2[int, int] { return slices.All([]int{1, 2, 3}) }, Pages: func(s int) iter.Seq2[int, string] { return slices.All(pages[s]) }, Space: func(i int) string {
		if i == 2 {
			return "foreign"
		}
		return "mine"
	}, ID: func(p string) string { return p }}
	edited := func(p string) string { return "edit" }
	var closed []string
	retire := func(p string) { closed = append(closed, p) }
	w.Resumed(1, Update{}, nil, nil)
	w.Discarded(ManagementUpdate{}, nil, nil)
	w.Resumed(1, Update{PreviousPage: "p", PreviousEditor: "other"}, edited, retire)
	w.Resumed(1, Update{PreviousPage: "q", PreviousEditor: "edit"}, edited, retire)
	w.Discarded(ManagementUpdate{DiscardID: "p/edit", DiscardSpace: "mine"}, edited, retire)
	if !slices.Equal(closed, []string{"q", "p", "p"}) {
		t.Fatal(closed)
	}
}
func TestHandoffProtectsOnlyTheReplacedEditor(t *testing.T) {
	for _, v := range []struct {
		route, target, location, edit, dest string
		newTab, active                      bool
		want                                string
		handled                             bool
	}{
		{route: "history.main"}, {route: "todo.open", newTab: true},
		{route: "todo.open", target: "x", dest: "active", handled: true},
		{route: "todo.open", target: "x", dest: "active", edit: "reply", want: "active", handled: true},
		{route: "todo.open", target: "y", dest: "active", want: "active", handled: true},
		{route: "todo.open", dest: "other", want: "active", handled: true},
		{location: "x", dest: "active", handled: true},
		{location: "y", active: true, want: "origin", handled: true},
		{location: "y"},
	} {
		a := collaboration.Anchor{}
		if v.location != "" {
			a.Kind, a.Todo = "todo", v.location
		}
		got, handled := TodoHandoff(v.route, v.target, v.newTab, v.active, a, "origin", func(string) string { return v.dest }, func() string { return "active" }, func(string) State { return Todo().WithView(View{Selected: "x", Editing: v.edit}) })
		if got != v.want || handled != v.handled {
			t.Fatal(v, got, handled)
		}
	}
	input := Input{Editing: "x"}
	if err := input.Saved(true, func(id string) bool { return id == "x" }); err != nil || PublicationFailure(err) != nil {
		t.Fatal(err)
	}
	if err := input.Saved(true, func(string) bool { return false }); err == nil {
		t.Fatal("lost page")
	}
	if failed := PublicationFailure(input.Saved(false, nil)); failed == nil || failed.Code != "input_blocked" || failed.Message == "" {
		t.Fatal(failed)
	}
}
