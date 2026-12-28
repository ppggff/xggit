package sidebar

import (
	"slices"
	"testing"
)

func TestSidebarObservationKeepsRequestedAndEffectiveCursor(t *testing.T) {
	row := Row{Group: "heads", Target: "work"}
	s := State{}.WithFilter("w").WithCursor("missing")
	got := DescribeSidebar(s, nil, []Row{row})
	if got.Requested != "missing" || got.Cursor != RowKey(row) || got.Preferences == nil || got.Filter != "w" || got.Mode != s.Scope() {
		t.Fatal(got)
	}
	if got := DescribeSidebar(s, nil, nil); got.Cursor != "" || got.Requested != "missing" {
		t.Fatal(got)
	}
	if got := EnabledKeys(map[string]bool{"z": true, "x": false, "a": true}); !slices.Equal(got, []string{"a", "z"}) || EnabledKeys(nil) == nil {
		t.Fatal(got)
	}
}

func TestReportOrderChoicesAreIndependentAcrossGroupsAndPages(t *testing.T) {
	for _, remotes := range [][]string{nil, {"remote:z", "remote:a", "remote:z", "invalid"}} {
		first, second := NewReport(State{}, remotes), NewReport(State{}, remotes)
		for i, g := range first.Groups {
			if g.Orders == nil || cap(g.Orders) != len(g.Orders) || i > 0 && g.ID <= first.Groups[i-1].ID {
				t.Fatal(g)
			}
			choices := Choices(GroupName(g.ID))
			if len(choices) != len(g.Orders) {
				t.Fatal(g)
			}
			for j, choice := range choices {
				if g.Orders[j] != OrderID(choice) || second.Groups[i].Orders[j] != g.Orders[j] {
					t.Fatal(g, choice)
				}
				g.Orders[j] = "changed"
				if second.Groups[i].Orders[j] != OrderID(choice) {
					t.Fatal("choices escaped the original page")
				}
			}
			if extra := append(g.Orders, "unrelated"); len(extra) != len(choices)+1 {
				t.Fatal(extra)
			}
		}
	}
}
