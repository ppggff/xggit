package tasks

import (
	"slices"
	"testing"
)

func TestJobLookupKeepsOrderAndStopsAtFirstMatch(t *testing.T) {
	v := SnapshotJobs[int](4)
	left := []int{1, 2}
	if v.Add(left) || v.Add([]int{3, 2}) {
		t.Fatal("incomplete snapshot")
	}
	left[0] = 99
	snapshot := v.TakeSnapshot()
	if !slices.Equal(snapshot, []int{1, 2, 3, 2}) || v.TakeSnapshot() != nil {
		t.Fatal(snapshot)
	}
	v.Add([]int{7})
	if snapshot[0] != 1 || !slices.Equal(v.TakeSnapshot(), []int{7}) {
		t.Fatal("published snapshot changed")
	}
	seen := 0
	q := FindJob(func(i int) bool { seen++; return i == 3 })
	if q.Add([]int{1, 2}) {
		t.Fatal("matched early")
	}
	if _, ok := q.Match(); ok {
		t.Fatal("partial match")
	}
	if !q.Add([]int{3, 2, 3}) {
		t.Fatal("missed slot")
	}
	if got, ok := q.Match(); !ok || got != 3 || seen != 3 || q.TakeSnapshot() != nil {
		t.Fatal(got, ok, seen)
	}
}
