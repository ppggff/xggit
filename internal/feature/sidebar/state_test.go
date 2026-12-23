package sidebar

import (
	"encoding/json"
	"reflect"
	"testing"
)

func example() State {
	return Restore(Saved{Filter: "top", Sort: "名称", Mode: "全部", Cursor: "row", Collapsed: map[string]bool{"TAGS": true}, FilterCollapsed: map[string]bool{"BRANCHES": true}, GroupSort: map[string]Order{"TAGS": {Order: "名称"}}})
}

func TestChangesLeaveTheOriginalAlone(t *testing.T) {
	before := example()
	want := before.Save()
	saved := before.Save()
	saved.Collapsed["TAGS"], saved.FilterCollapsed["BRANCHES"], saved.GroupSort["TAGS"] = false, false, Order{}
	before.Collapsed()["TAGS"] = false
	before.FilterCollapsed()["BRANCHES"] = false
	before.Orders()["TAGS"] = Order{}
	lent := map[string]bool{"REMOTES": true}
	orders := map[string]Order{"BRANCHES": {Order: "最近提交"}}
	next := before.WithFilter("x").WithSort("y").WithMode("z").WithCursor("c").WithCollapsed(lent).WithFilterCollapsed(lent).WithOrders(orders)
	lent["REMOTES"], orders["BRANCHES"] = false, Order{}
	if got := next.Save(); !reflect.DeepEqual(got, Saved{"x", "y", "z", "c", map[string]bool{"REMOTES": true}, map[string]bool{"REMOTES": true}, map[string]Order{"BRANCHES": {Order: "最近提交"}}}) {
		t.Errorf("changed state %+v", got)
	}
	before.WithClosed("TAGS", false)
	before.WithGroups([]string{"REMOTE / origin"})
	before.WithOrder("TAGS", Order{Order: "最近更新"})
	before.WithoutOrder("TAGS")
	if got := before.Save(); !reflect.DeepEqual(got, want) {
		t.Errorf("original changed to %+v", got)
	}
}

func TestClosedFollowsTheShownList(t *testing.T) {
	s := example()
	if !s.Closed("BRANCHES") || s.Closed("TAGS") {
		t.Error("a filtered list has its own closed groups")
	}
	if s = s.WithFilter(""); s.Closed("BRANCHES") || !s.Closed("TAGS") {
		t.Error("clearing the filter returns to the ordinary groups")
	}
}

func TestDefaultsApplyOnceAndKeepChoices(t *testing.T) {
	s := State{}.WithDefaults()
	for _, group := range []string{"最近", "BRANCHES", "TAGS", "REMOTES"} {
		if !s.Closed(group) {
			t.Error("not closed at first:", group)
		}
	}
	s = s.WithClosed("TAGS", false).WithDefaults().WithGroups([]string{"TAGS", "REMOTE / origin"})
	if s.Closed("TAGS") || !s.Closed("REMOTE / origin") {
		t.Errorf("defaults replaced a choice: %v", s.Collapsed())
	}
	if s = (State{}).WithCollapsed(map[string]bool{}).WithDefaults(); len(s.Collapsed()) != 0 {
		t.Error("a recorded empty list is not the first visit")
	}
}

func TestOrders(t *testing.T) {
	s := State{}.WithOrder("TAGS", Order{Order: "名称", FoldersFirst: true})
	if v, ok := s.Order("TAGS"); !ok || !v.FoldersFirst {
		t.Error("order not kept", v, ok)
	}
	if _, ok := s.WithoutOrder("TAGS").Order("TAGS"); ok {
		t.Error("order not removed")
	}
	if (State{}).WithoutOrder("TAGS").Orders() != nil {
		t.Error("removing nothing must not create a map")
	}
}

// Digests of values that hold a State must notice every field.
func TestJSONCoversEveryField(t *testing.T) {
	s := example()
	want, _ := json.Marshal(s.Save())
	if got, err := json.Marshal(s); err != nil || string(got) != string(want) {
		t.Errorf("%s %v", got, err)
	}
	if n, saved := reflect.TypeFor[State]().NumField(), reflect.TypeFor[Saved]().NumField(); n != saved {
		t.Errorf("%d fields, %d saved", n, saved)
	}
	if got := Restore(s.Save()); !reflect.DeepEqual(got, s) {
		t.Errorf("restored %+v", got)
	}
}
