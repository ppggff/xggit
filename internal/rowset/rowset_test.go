package rowset

import (
	"slices"
	"testing"
)

func TestOnlyRealChangesAdvanceTheRevision(t *testing.T) {
	var s Set[string]
	steps := []struct {
		name     string
		do       func()
		keys     []string
		revision uint64
	}{
		{"clear nothing", s.Clear, nil, 0},
		{"remove nothing", func() { s.Remove("a") }, nil, 0},
		{"add", func() { s.Add("b") }, []string{"b"}, 1},
		{"add again", func() { s.Add("b") }, []string{"b"}, 1},
		{"add another", func() { s.Add("a") }, []string{"a", "b"}, 2},
		{"replace with the same", func() { s.Replace([]string{"b", "a"}) }, []string{"a", "b"}, 2},
		{"replace one", func() { s.Replace([]string{"a", "c"}) }, []string{"a", "c"}, 3},
		{"replace with fewer", func() { s.Replace([]string{"c"}) }, []string{"c"}, 4},
		{"remove", func() { s.Remove("c") }, nil, 5},
		{"replace nothing with nothing", func() { s.Replace(nil) }, nil, 5},
		{"replace", func() { s.Replace([]string{"d", "e"}) }, []string{"d", "e"}, 6},
		{"clear", s.Clear, nil, 7},
	}
	for _, step := range steps {
		step.do()
		if !slices.Equal(s.Sorted(), step.keys) || s.Revision() != step.revision || s.Len() != len(step.keys) || !s.Is(step.keys) {
			t.Errorf("%s: %v at %d, want %v at %d", step.name, s.Sorted(), s.Revision(), step.keys, step.revision)
		}
	}
}

func TestIsComparesTheWholeSet(t *testing.T) {
	var s Set[int]
	s.Replace([]int{3, 1})
	for _, keys := range [][]int{nil, {1}, {1, 2}, {1, 2, 3}} {
		if s.Is(keys) {
			t.Errorf("%v taken for %v", keys, s.Sorted())
		}
	}
	if !s.Is([]int{1, 3}) || !s.Has(3) || s.Has(2) {
		t.Error("lost a key")
	}
}

func TestACloneChangesOnItsOwn(t *testing.T) {
	var s Set[int]
	s.Replace([]int{1, 2})
	s.Add(3)
	s.Remove(3)
	c := s.Clone()
	if c.Revision() != 2 || !c.Is([]int{1, 2}) {
		t.Fatalf("clone %v at %d", c.Sorted(), c.Revision())
	}
	c.Add(4)
	if s.Has(4) || !s.Is([]int{1, 2}) || s.Revision() != 3 {
		t.Error("the clone changed its source")
	}
	var empty Set[int]
	e := empty.Clone()
	e.Add(1)
	if e.Revision() != 1 || empty.Len() != 0 {
		t.Error("clone of an empty set")
	}
}

func TestAnEarlierCopyKeepsReplacedKeys(t *testing.T) {
	var s Set[int]
	s.Add(1)
	old := s
	s.Replace([]int{2})
	if !old.Is([]int{1}) {
		t.Error("replacing changed a copy")
	}
}

func TestEditedLeavesTheSetAsItIs(t *testing.T) {
	var s Set[string]
	s.Add("a")
	next := s.Edited(func(v *Set[string]) { v.Add("b"); v.Remove("a") })
	if !s.Has("a") || s.Has("b") || s.Revision() != 1 || next.Has("a") || !next.Has("b") || next.Revision() != 3 {
		t.Error(s, next)
	}
	if same := s.Edited(func(v *Set[string]) { v.Add("a") }); same.Revision() != s.Revision() {
		t.Error("nothing was changed")
	}
	var none Set[string]
	if got := none.Edited(func(v *Set[string]) { v.Add("a") }); !got.Has("a") || none.Len() != 0 {
		t.Error(got)
	}
}
