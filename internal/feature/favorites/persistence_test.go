package favorites

import (
	"slices"
	"testing"
	"xggit/internal/bookmark"
)

func TestStageRequiresOriginalSessionAndWritesOnlySelectedValues(t *testing.T) {
	var got []int
	capture := func(i int) { got = append(got, i) }
	arrange := func(i int) { got = append(got, -i) }
	for _, i := range []int{-1, 2} {
		if Stage(i, 2, true, true, capture, arrange) == nil || (Inverse{}).Snapshot(i, 2) == nil || len(got) != 0 {
			t.Fatal(i, got)
		}
	}
	if err := Stage(1, 2, true, true, capture, arrange); err != nil || !slices.Equal(got, []int{1, -1}) || (Inverse{}).Snapshot(1, 2) != nil {
		t.Fatal(err, got)
	}
	if Stage(0, 1, false, false, nil, nil) != nil {
		t.Fatal("empty update")
	}
	old := Replacement(nil, "r", []bookmark.Bookmark{{Target: "old"}})
	next := Replacement(old, "r", []bookmark.Bookmark{{Target: "new"}})
	if old["r"][0].Target != "old" || next["r"][0].Target != "new" {
		t.Fatal("preference list replaced early")
	}
}
