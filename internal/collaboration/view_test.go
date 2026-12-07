package collaboration

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestViewGenerationsAndOwnership(t *testing.T) {
	s, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	state := NewState()
	state.Todos["a"] = Todo{ID: "a", Space: "one", Title: "first", ThreadIDs: []string{"t"}}
	state.Threads["t"] = Thread{ID: "t", Space: "one", Root: "c", TodoIDs: []string{"a"}}
	state.Comments["c"] = Comment{ID: "c", Thread: "t", Body: "root", History: []Edit{{Body: "before"}}}
	state.Todos["b"] = Todo{ID: "b", Space: "two"}
	if e = s.Commit(0, state); e != nil {
		t.Fatal(e)
	}
	first, g := s.View("one", 0)
	_, other := s.View("two", 0)
	first.Todos["a"].ThreadIDs[0] = "mutated"
	first.Threads["t"].TodoIDs[0] = "mutated"
	if reflect.DeepEqual(first.Todos["a"], s.Snapshot().Todos["a"]) {
		t.Fatal("view aliases Store")
	}
	for i := 0; i < 100; i++ {
		v := s.Snapshot()
		v.Drafts["draft"] = Draft{ID: "draft", Space: "one", Body: string(rune('a' + i))}
		v.Grants["grant"] = Grant{ID: "grant", Space: "one", Revoked: i%2 == 0}
		if e = s.Commit(v.Revision, v); e != nil {
			t.Fatal(e)
		}
		view, next := s.View("one", g)
		if next != g || len(view.Todos) != 0 || view.Drafts["draft"].Body != v.Drafts["draft"].Body {
			t.Fatal("draft invalidated published view or became stale")
		}
	}
	v := s.Snapshot()
	c := v.Comments["c"]
	c.Body = "edited without revision bump"
	v.Comments["c"] = c
	if e = s.Commit(v.Revision, v); e != nil {
		t.Fatal(e)
	}
	fresh, next := s.View("one", g)
	if next == g || fresh.Comments["c"].Body != c.Body {
		t.Fatal("missed content change")
	}
	if _, n := s.View("two", other); n != other {
		t.Fatal("unrelated repository invalidated")
	}
	// Conflict and failed disk write must leave published values and generation intact.
	if e = s.Commit(0, v); e == nil {
		t.Fatal("expected conflict")
	}
	s.path = filepath.Join(t.TempDir(), "missing", "state.json")
	v = s.Snapshot()
	delete(v.Todos, "a")
	if e = s.Commit(v.Revision, v); e == nil {
		t.Fatal("expected failed write")
	}
	if view, n := s.View("one", next); n != next || len(view.Todos) != 0 {
		t.Fatal("failed write advanced view")
	}
}

func TestViewInvalidatesEveryPublishedFieldAndSpaceMove(t *testing.T) {
	s, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	v := NewState()
	v.Threads["t"] = Thread{ID: "t", Space: "a"}
	v.Comments["c"] = Comment{ID: "c", Thread: "t"}
	s.Commit(0, v)
	_, a := s.View("a", 0)
	_, b := s.View("b", 0)
	v = s.Snapshot()
	th := v.Threads["t"]
	th.Space = "b"
	v.Threads["t"] = th
	if e = s.Commit(v.Revision, v); e != nil {
		t.Fatal(e)
	}
	va, ga := s.View("a", a)
	vb, gb := s.View("b", b)
	if ga == a || gb == b || len(va.Comments) != 0 || len(vb.Comments) != 1 {
		t.Fatal("space move missed")
	}
	// Reopening a Store gets its own generation namespace and current disk values.
	path := filepath.Dir(s.path)
	s.Close()
	fresh, e := Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer fresh.Close()
	got, _ := fresh.View("b", 0)
	if len(got.Comments) != 1 {
		t.Fatal("cold view missing")
	}
	if _, e = os.Stat(fresh.path); e != nil {
		t.Fatal(e)
	}
}
