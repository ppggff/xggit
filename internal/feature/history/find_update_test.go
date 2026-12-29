package history

import (
	"testing"
	"xggit/internal/workspacesnapshot"
)

func TestFindUpdateIsolatesComparisonAndPrioritizesReset(t *testing.T) {
	old := workspacesnapshot.AppListFind{Query: "old"}
	s := State{}.WithFind(old).WithConditionFocus("other")
	c := FindChange{Next: workspacesnapshot.AppListFind{Query: "new"}, ReadingChanged: true, FocusText: true, Reset: true, DropMove: true, ClearTerms: true}
	u := c.Update(old, true)
	local := s.ApplyFind(u)
	if !u.Input || !u.Reading || u.FocusText || u.Reset || u.DropMove || local.Find() != old || local.ConditionFocus() != "other" {
		t.Fatal(u)
	}
	u = c.Update(old, false)
	next := s.ApplyFind(u)
	if !u.Reset || u.DropMove || !u.FocusText || next.Find() != c.Next || next.ConditionFocus() != "text" || s.Find() != old {
		t.Fatal(u)
	}
}
