package rowset

import "testing"

func TestIdentityTracksTheSamePublishedRows(t *testing.T) {
	rows := []int{2, 5, 7}
	first := IdentityOf(rows)
	if first != IdentityOf(rows[:1]) || first == IdentityOf(rows[1:]) || first == IdentityOf([]int{2, 5, 7}) {
		t.Fatal(first)
	}
	empty := IdentityOf(rows[:0])
	if empty != (Identity[int]{}) {
		t.Fatal(empty)
	}
}
