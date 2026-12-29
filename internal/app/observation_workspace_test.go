package app

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	"xggit/internal/feature/history"
	"xggit/internal/feature/sidebar"
	"xggit/internal/gitread"
)

func TestObservedHistoryQueryCoversEveryFieldAndNilSlice(t *testing.T) {
	base := gitread.Query{}
	if !history.SameQuery(base, base) {
		t.Fatal("empty query")
	}
	// An added field must not silently disappear from the command fence.
	for i := range reflect.TypeOf(base).NumField() {
		name := reflect.TypeOf(base).Field(i).Name
		q := base
		v := reflect.ValueOf(&q).Elem().Field(i)
		check := func() {
			t.Helper()
			if history.SameQuery(base, q) || history.SameQuery(q, base) || !history.SameQuery(q, q.Clone()) {
				t.Fatal("untracked field", name)
			}
		}
		switch v.Kind() {
		case reflect.String:
			v.SetString("query")
		case reflect.Int:
			v.SetInt(1)
		case reflect.Bool:
			v.SetBool(true)
		case reflect.Slice:
			v.Set(reflect.MakeSlice(v.Type(), 0, 0))
			check()
			v.Set(reflect.MakeSlice(v.Type(), 2, 2))
			before := q.Clone()
			switch name {
			case "Filters":
				q.Filters[1].Until = "tomorrow"
			case "Tips":
				q.Tips[1] = "new"
			case "Exact":
				q.Exact[1] = "new"
			default:
				t.Fatal("add mutation for", name)
			}
			if history.SameQuery(before, q) {
				t.Fatal("missed tail", name)
			}
		default:
			t.Fatal("add a comparison case for", name)
		}
		check()
	}
}

func TestObservationWorkspaceSizesAndReturnedOwnership(t *testing.T) {
	a := multiRepositoryObservationFixture()
	first := a.UIState()
	page := &first.Repositories[4].Pages[0]
	if page.Graph == nil || len(page.Graph.Candidates) != 128 || page.Graph.Omitted != 53 {
		t.Fatal("lost merge window")
	}
	groups := first.Repositories[4].SidebarPreferences.Groups
	if len(groups) == 0 || len(groups[0].Orders) == 0 {
		t.Fatal("lost groups")
	}
	want := slices.Clone(groups[0].Orders)
	groups[0].Orders[0] = "changed"
	page.Graph.Candidates[0].Commit = "changed"
	next := a.UIState()
	if next.Token != first.Token || !slices.Equal(next.Repositories[4].SidebarPreferences.Groups[0].Orders, want) || next.Repositories[4].Pages[0].Graph.Candidates[0].Commit == "changed" {
		t.Fatal("borrowed published values")
	}
	if got := a.observeState(observeTokenOnly); len(got.Collections) != 20 || got.State.Token != next.Token || got.State.Commands != nil {
		t.Fatal("compact observation changed")
	}
	empty := (&App{prefs: defaults()}).observeState(observeTokenOnly)
	if empty.Collections != nil || empty.State.Repositories == nil || empty.State.Readers == nil {
		t.Fatal("absent and empty collections merged")
	}
}
func TestSidebarPreferenceGroupsIncludeSavedAndLimitDisplayedOrders(t *testing.T) {
	a := multiRepositoryObservationFixture()
	s := a.current()
	p := s.current()
	p.sidebar = p.sidebar.WithOrders(map[string]sidebar.Order{
		"REMOTE / archived":   {Order: "最近提交"},
		"REMOTE / upstream-1": {Order: "名称"},
		"TAGS":                {Order: "最近更新"},
		"ignored":             {},
	})
	v := s.referenceLookup().Describe(sidebar.Projection{}, s.current().sidebar).Preferences
	if v.GroupCount != 19 || len(v.Groups) != 19 || v.GroupsOmitted != 0 {
		t.Fatal(v.GroupCount, len(v.Groups))
	}
	override := map[string]bool{}
	for _, group := range v.Groups {
		if group.Override {
			override[group.ID] = true
		}
		if group.ID == "remote:archived" && (group.Order != "recent" || !slices.Equal(group.Orders, []string{"name", "recent"})) {
			t.Fatal(group)
		}
	}
	if !reflect.DeepEqual(override, map[string]bool{"remote:archived": true, "remote:upstream-1": true, "tags": true}) {
		t.Fatal(override)
	}
	for i := range 200 {
		p.sidebar = p.sidebar.WithOrder(fmt.Sprintf("REMOTE / extra-%03d", i), sidebar.Order{Order: "名称"})
	}
	v = s.referenceLookup().Describe(sidebar.Projection{}, s.current().sidebar).Preferences
	if v.GroupCount != 219 || len(v.Groups) != 128 || v.GroupsOmitted != 91 {
		t.Fatal(v.GroupCount, len(v.Groups), v.GroupsOmitted)
	}
	for i := 1; i < len(v.Groups); i++ {
		if v.Groups[i-1].ID >= v.Groups[i].ID {
			t.Fatal("groups out of order")
		}
	}
}
