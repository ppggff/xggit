package searchread

import (
	"reflect"
	"testing"
	"xggit/internal/gitread"
)

func TestSubsetUsesPathAndLineAndContextRejectsChangedTarget(t *testing.T) {
	hits := []gitread.Match{{Path: "a", Line: 2, Text: "图target", Ranges: []gitread.MatchRange{{Start: 3, End: 9}}}, {Path: "b", Line: 2, Text: "other"}, {Path: "a", Line: 3, Text: "last"}}
	got := Filter(hits, []Target{{Path: "a", Line: 2}, {Path: "missing", Line: 2}})
	if len(got) != 1 || !reflect.DeepEqual(got[0], hits[0]) {
		t.Fatal(got)
	}
	index := Index(got)
	if len(index) != 1 || index["a"][2].Text != "图target" {
		t.Fatal(index)
	}
	lines, err := ContextLines([]byte("before\n图target\nafter\n"), got[0])
	if err != nil || len(lines) != 3 {
		t.Fatal(lines, err)
	}
	for _, hit := range []gitread.Match{{Line: 0}, {Line: 4}, {Line: 2, Text: "changed"}} {
		if Validate(lines, hit) == nil {
			t.Fatal("invalid context accepted", hit)
		}
	}
	empty := Index(nil)
	if empty == nil || len(empty) != 0 {
		t.Fatal("loaded empty result must have explicit index")
	}
}
