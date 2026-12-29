package discussion

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"
	"xggit/internal/collaboration"
	"xggit/internal/pagekind"
	"xggit/internal/workspacesnapshot"
)

func sampleView() View {
	return View{Editing: "todo:one", Open: true, Thread: "topic", Expanded: map[string]bool{"one": true}, Collapsed: map[string]bool{"root": true}, Positions: map[string]float32{"legacy": 4}, DiscussionReading: map[string]workspacesnapshot.AppDiscussionPosition{"one": {RowKey: "entry", Ordinal: 2, Offset: 18}}, Selected: "one", Query: "filter", Filter: "open", Tag: "line", Branch: "ref", ListScroll: 8, Scroll: 13, Find: workspacesnapshot.AppListFind{Enabled: true, Query: "needle", Current: "two"}, FindReveal: 9, HistoryOpen: true, HistoryThread: "older", HistoryConfirm: "confirm", HistoryConfirmRevision: 3}
}

func TestStateSeparatesPageFieldsFromLegacyList(t *testing.T) {
	v := sampleView()
	s := Todo().WithView(v)
	if !s.HasList() || s.SharesList(Todo()) || s.Mount() != 1 || s.FindRevision() != 1 || s.List().ListQuery() != "" || !reflect.DeepEqual(v, s.View()) {
		t.Fatal("lost an active page field")
	}
	v.Expanded["one"] = false
	delete(v.Positions, "legacy")
	delete(v.DiscussionReading, "one")
	delete(v.Collapsed, "root")
	copy := s.View()
	delete(copy.Expanded, "one")
	delete(copy.DiscussionReading, "one")
	panel := s.Panel()
	delete(panel.Expanded, "one")
	delete(panel.Collapsed, "root")
	delete(panel.Positions, "legacy")
	delete(panel.DiscussionReading, "one")
	delete(s.Collapsed(), "root")
	if !s.Expanded("one") || s.Position("legacy") != 4 || s.Reading("one").Offset != 18 || !s.Collapsed()["root"] || !reflect.DeepEqual(s.View(), sampleView()) {
		t.Fatal("escaped live maps")
	}
	expected := sampleView()
	expected.FindReveal = 0
	stored := s.Checkpoint()
	probe := stored.Save()
	delete(probe.Collaboration.Expanded, "one")
	if !reflect.DeepEqual(stored.Save().Collaboration, expected) {
		t.Fatal("saved an ephemeral reveal or returned a mutable snapshot")
	}
	again := Todo().Restored(Restore(stored.Save()))
	if !reflect.DeepEqual(again.View(), expected) || again.SharesList(s) {
		t.Fatal("page restore shared active list")
	}
	legacy := State{}.Restored(Restore(Saved{Collaboration: sampleView()}))
	if legacy.HasList() || legacy.List() != (List{}) || legacy.View().Selected != "" || legacy.Editing() != "todo:one" || !legacy.Open() {
		t.Fatal("legacy list activated")
	}
	expected.Find = workspacesnapshot.AppListFind{}
	if !reflect.DeepEqual(legacy.Checkpoint().Save().Collaboration, expected) {
		t.Fatal("legacy fields lost")
	}
	if legacy.Restored(Restore(Saved{})).Checkpoint().Save().Collaboration.Selected != "" {
		t.Fatal("retired legacy data retained")
	}
	a, _ := json.Marshal(expected)
	b, _ := json.Marshal(workspacesnapshot.AppCollaborationView(expected))
	if string(a) != string(b) {
		t.Fatal("workspace shape changed")
	}
	for _, retired := range []string{"drafts", "grants"} {
		if got := s.WithView(View{Editing: retired, Expanded: map[string]bool{"z": false}}); got.Editing() != "" || got.Expanded("z") || len(got.View().Expanded) != 0 {
			t.Fatal("obsolete editor became active")
		}
	}
}

func TestStateMountAndFindRevisionsTrackDifferentChanges(t *testing.T) {
	base := Todo().WithView(sampleView())
	for _, test := range []struct {
		edit        func(*View)
		mount, find bool
	}{
		{func(v *View) { v.Editing = "" }, true, false}, {func(v *View) { v.Open = false }, true, false},
		{func(v *View) { v.Thread = "" }, true, false}, {func(v *View) { v.Selected = "" }, true, false},
		{func(v *View) { v.HistoryOpen = false }, true, false}, {func(v *View) { v.HistoryThread = "" }, true, false},
		{func(v *View) { v.HistoryConfirm = "" }, true, false}, {func(v *View) { v.HistoryConfirmRevision++ }, true, false},
		{func(v *View) { delete(v.Expanded, "one") }, true, false}, {func(v *View) { delete(v.Collapsed, "root") }, true, false},
		{func(v *View) { v.Query = "" }, false, true}, {func(v *View) { v.Filter = "" }, false, true}, {func(v *View) { v.Tag = "" }, false, true},
		{func(v *View) { v.Branch = "" }, false, true}, {func(v *View) { v.Find.Current = "" }, false, true},
		{func(v *View) {
			v.ListScroll++
			v.Scroll++
			v.FindReveal++
			v.Positions["legacy"]++
			delete(v.DiscussionReading, "one")
		}, false, false},
	} {
		v := base.View()
		test.edit(&v)
		s := base.WithView(v)
		if (s.Mount() != base.Mount()) != test.mount || (s.FindRevision() != base.FindRevision()) != test.find || !reflect.DeepEqual(s.View(), v) || !reflect.DeepEqual(base.View(), sampleView()) {
			t.Fatalf("incorrect publication for %+v", v)
		}
	}
	v := base.Finished("two")
	if v.Editing() != "" || v.List().Selected != "two" || base.Finished("").List().Selected != "one" || !base.SharesList(base.Finished("")) {
		t.Fatal("finished editor changed list")
	}
	v = v.SelectedEntry("three").SelectedComment("three", "c")
	if v.Thread() != "" || v.List().Selected != "three" || v.Editing() != "" || !v.Expanded("todo:three") || v.Reading("todo:three").RowKey != "comment/c" {
		t.Fatal("missing comment target")
	}
	if (List{Query: "test"}).ListQuery() != "test" {
		t.Fatal("filter suppressed outside locate mode")
	}
	anchor := collaboration.Anchor{Kind: "line", Path: "old.go"}
	next := v.WithLine(8).WithComment(&anchor)
	anchor.Path = "new"
	next.Comment().Path = "other"
	if next.Line() != 8 || next.Comment().Path != "old.go" || v.Comment() != nil || next.WithComment(nil).Comment() != nil || next.Checkpoint().Save().Collaboration.FindReveal != 0 {
		t.Fatal("reveal leaked")
	}
}

func TestLocalDraftAndManagementAreIndependentValues(t *testing.T) {
	d := collaboration.Draft{ID: "draft", Title: "one"}
	old := Local{}.WithPending(d).Issued("one", "transient")
	updated := old.WithPending(collaboration.Draft{ID: "draft", Title: "two"}).WithPending(collaboration.Draft{ID: "more"})
	if old.Count() != 1 || old.Draft("draft").Title != "one" || updated.Count() != 2 || updated.WithoutPending("draft").Count() != 1 || updated.WithoutPending("other").Count() != 2 {
		t.Fatal("modified existing pending drafts")
	}
	if old.Revoked().Secret() != "" || old.Revoked().Client() != "one" || old.Secret() != "transient" {
		t.Fatal("revocation scope")
	}
	m := Management{}.WithClient("gone").WithSpace("").Waiting("req", d)
	m.Opening().Draft.Title = "other"
	if space, explicit := m.Space(); space != "" || !explicit || m.Opening().Draft.Title != "one" || m.Opening().Request != "req" || m.Cleared().Opening() != nil || m.Client() != "gone" {
		t.Fatal("lost management state")
	}
	s := collaboration.NewState()
	for _, id := range []string{"one", "two", "gone"} {
		s.Grants[id] = collaboration.Grant{ID: id, Revoked: id == "gone"}
	}
	if m.VisibleClient(s) != "one" || m.WithClient("two").VisibleClient(s) != "two" {
		t.Fatal("management fallback")
	}
	for _, action := range []string{"delete", "disable", "enable"} {
		v := Change{id: "collaboration.client", request: collaboration.Request{Kind: action}, result: collaboration.Result{ID: "one"}}
		if u := v.AppliedWithoutPage(m, old); (u.Local.Secret() == "") != (action != "enable") || u.Local.Count() != 1 {
			t.Fatal("wrong client affected")
		}
		v.result.ID = "other"
		if v.AppliedWithoutPage(m, old).Local.Secret() == "" {
			t.Fatal("other client cleared secret")
		}
	}
	create := Change{id: "collaboration.client", request: collaboration.Request{Kind: "create"}, secret: "new", result: collaboration.Result{ID: "two"}}
	u := create.AppliedWithoutPage(m, old)
	if u.Management.Client() != "two" || u.Local.Client() != "two" || u.Local.Secret() != "new" {
		t.Fatal("one-time display")
	}
	discard := Change{id: "collaboration.draft.discard", request: collaboration.Request{Repository: "space", DraftID: "draft"}}
	u = discard.AppliedWithoutPage(m, old)
	if u.DiscardID != "draft" || u.DiscardSpace != "space" || u.Local.Count() != 0 || old.Count() != 1 {
		t.Fatal("discard mutated original")
	}
}

func TestAppliedOnlyFinishesTheMatchingLocalEditor(t *testing.T) {
	p := Todo().WithView(sampleView())
	for _, id := range []string{"todo.create", "todo.update", "todo.create-from-thread", "thread.create", "comment.reply", "comment.edit", "collaboration.draft.discard"} {
		v := Change{id: id, request: collaboration.Request{DraftID: "p/todo:one"}, local: true, changed: true, result: collaboration.Result{ID: "next"}}
		published := func(page string) State { return v.Applied(page, pagekind.Todo, p, Local{}).State }
		if published("p").Editing() != "" || (published("p").List().Selected == "next") != (id[:4] == "todo") || published("other").Editing() == "" {
			t.Fatal(id)
		}
		v.changed = false
		if published("p").Editing() == "" {
			t.Fatal("no-op dismissed editor", id)
		}
		v.changed, v.local = true, false
		if published("p").Editing() == "" {
			t.Fatal("external change dismissed editor", id)
		}
	}
	v := Change{id: "thread.delete", request: collaboration.Request{Target: "older"}}
	if s := v.Applied("p", pagekind.Working, p, Local{}).State; s.HistoryThread() != "" || s.HistoryConfirm() != "" || s.HistoryConfirmRevision() != 0 || !s.HistoryOpen() {
		t.Fatal("deletion kept confirmation")
	}
}

func TestLocalTodoDetailsAndListMoveKeepTheCurrentEditor(t *testing.T) {
	v := sampleView()
	s := Todo().WithView(v)
	if !TodoSettled(0) || s.TodoHasDetails(false) || !s.TodoHasDetails(true) || !Todo().TodoHasDetails(false) {
		t.Error("page policy")
	}
	p := s.List().Position()
	if p.Field != "todo" || p.Serial != 9 || p.Size != 8 {
		t.Fatal(p)
	}
	got := v.ListAtTop()
	if v.ListScroll != 8 || v.FindReveal != 9 {
		t.Fatal("changed initial position")
	}
	v.ListScroll, v.FindReveal = 0, 0
	if !reflect.DeepEqual(got, v) {
		t.Error("changed other fields", got)
	}
}

func TestTodoOpeningHonorsTheAddressedListAndKeepsAnUntargetedEditor(t *testing.T) {
	rows := slices.All([]int{1, 2, 3})
	list := func(n int) bool { return n > 1 }
	if TodoDestination(3, rows, list) != 3 || TodoDestination(1, rows, list) != 2 || TodoDestination(1, rows, func(int) bool { return false }) != 0 {
		t.Fatal("list owner")
	}
	s := Todo().WithView(sampleView())
	if got := s.OpenedTodo(TodoTarget{Comment: "skip"}, false); !reflect.DeepEqual(got, s) {
		t.Fatal("untargeted reuse")
	}
	got := s.OpenedTodo(TodoTarget{Entry: "item", Comment: "note"}, false).View()
	if got.Selected != "item" || got.Editing != "" || !got.Expanded["todo:item"] || got.DiscussionReading["todo:item"].RowKey != "comment/note" || s.View().Expanded["todo:item"] {
		t.Fatal(got)
	}
	if fresh := s.OpenedTodo(TodoTarget{}, true); fresh.List().Selected != "" || fresh.Editing() != "" {
		t.Fatal(fresh.View())
	}
}

func TestVisibleCollapsedReturnsAnIndependentEnabledSet(t *testing.T) {
	s := State{}
	if s.VisibleCollapsed() == nil {
		t.Fatal("empty set")
	}
	s.panel.Collapsed = map[string]bool{"a": true, "b": false}
	v := s.VisibleCollapsed()
	if len(v) != 1 || !v["a"] {
		t.Fatal(v)
	}
	delete(v, "a")
	if !s.VisibleCollapsed()["a"] {
		t.Fatal("view modified live folds")
	}
}
