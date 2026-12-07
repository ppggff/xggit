package collaboration

import (
	"encoding/json"
	"reflect"
	"testing"
)

func copyFixture() State {
	s := NewState()
	s.Todos["t"] = Todo{ID: "t", Space: "r", ThreadIDs: []string{"th"}}
	s.Threads["th"] = Thread{ID: "th", Space: "r", TodoIDs: []string{"t"}}
	s.Comments["c"] = Comment{ID: "c", Thread: "th", History: []Edit{{Body: "old"}}}
	s.Drafts["d"] = Draft{ID: "d", Body: "draft", Anchor: Anchor{Patch: "immutable patch"}}
	s.Grants["g"] = Grant{ID: "g", Hash: "hash"}
	s.Receipts["r"] = Receipt{Fingerprint: "fp", Result: Result{ID: "t"}}
	return s
}
func TestCloneDetachesAllMutableFieldsAndMatchesJSON(t *testing.T) {
	s := copyFixture()
	todo := s.Todos["t"]
	todo.Items = []TodoItem{{ID: "item", Kind: "thread", Target: "th", Note: "note"}}
	s.Todos["t"] = todo
	b, _ := json.Marshal(s)
	var reference State
	if err := json.Unmarshal(b, &reference); err != nil {
		t.Fatal(err)
	}
	c := Clone(s)
	if !reflect.DeepEqual(reference, c) {
		t.Fatal("clone changed persisted fields")
	}
	c.Todos["t"].ThreadIDs[0] = "changed"
	c.Todos["t"].Items[0].Note = "changed"
	c.Threads["th"].TodoIDs[0] = "changed"
	c.Comments["c"].History[0].Body = "changed"
	delete(c.Drafts, "d")
	delete(c.Grants, "g")
	delete(c.Receipts, "r")
	if !reflect.DeepEqual(s, reference) {
		t.Fatal("mutable fields alias source")
	}
	s.Todos["t"].ThreadIDs[0] = "source"
	if c.Todos["t"].ThreadIDs[0] != "changed" {
		t.Fatal("reverse alias")
	}
	for _, value := range []State{{}, NewState()} {
		if !reflect.DeepEqual(value, Clone(value)) {
			t.Fatal("nil/empty changed")
		}
	}
	// Guard future nested map/slice/pointer additions: keep the explicit clone audit small.
	allowed := map[string]bool{"Todo.ThreadIDs": true, "Todo.Items": true, "Thread.TodoIDs": true, "Comment.History": true}
	var walk func(reflect.Type, string)
	walk = func(typ reflect.Type, path string) {
		for i := 0; i < typ.NumField(); i++ {
			f := typ.Field(i)
			key := path + "." + f.Name
			switch f.Type.Kind() {
			case reflect.Slice:
				if !allowed[key] {
					t.Fatalf("new mutable field needs clone audit: %s", key)
				}
			case reflect.Map, reflect.Pointer, reflect.Interface:
				t.Fatalf("new mutable field needs clone audit: %s", key)
			case reflect.Struct:
				walk(f.Type, key)
			}
		}
	}
	for _, v := range []any{Todo{}, TodoItem{}, Thread{}, Comment{}, Draft{}, Grant{}, Receipt{}, Edit{}} {
		typ := reflect.TypeOf(v)
		walk(typ, typ.Name())
	}
}
func TestStoreContextPrepareCommitOwnership(t *testing.T) {
	dir := t.TempDir()
	s, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.Commit(0, copyFixture()); e != nil {
		t.Fatal(e)
	}
	view := s.Context([]string{"c"}, []string{"d"})
	if len(view.Todos) != 0 || len(view.Threads) != 1 || len(view.Comments) != 1 || len(view.Grants) != 0 || len(view.Receipts) != 0 {
		t.Fatal("unrelated data copied")
	}
	view.Threads["th"].TodoIDs[0] = "changed"
	view.Comments["c"].History[0].Body = "changed"
	before := s.Snapshot()
	if before.Threads["th"].TodoIDs[0] != "t" {
		t.Fatal("context aliases store")
	}
	next, _, changed, e := s.Prepare(before.Revision, "todo.create", Request{Repository: "r", Title: "new", RequestID: "once"}, Actor{ID: "u", Name: "User", Kind: "user"}, true)
	if e != nil || !changed {
		t.Fatal(e)
	}
	if e = s.Commit(before.Revision, next); e != nil {
		t.Fatal(e)
	}
	next.Todos["t"].ThreadIDs[0] = "late mutation"
	delete(next.Drafts, "d")
	persisted := s.Snapshot()
	if persisted.Todos["t"].ThreadIDs[0] != "th" || len(persisted.Drafts) != 1 {
		t.Fatal("commit retained caller ownership")
	}
	retry, _, changed, e := s.Prepare(persisted.Revision, "todo.create", Request{Repository: "r", Title: "new", RequestID: "once"}, Actor{ID: "u", Name: "User", Kind: "user"}, true)
	if e != nil || changed || !reflect.DeepEqual(retry, persisted) {
		t.Fatal("idempotent retry changed")
	}
	if _, _, _, e = s.Prepare(before.Revision, "todo.create", Request{}, Actor{}, true); e != ErrConflict {
		t.Fatal("stale preparation allowed")
	}
	s.Close()
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	disk := reopened.Snapshot()
	if !reflect.DeepEqual(persisted, disk) {
		t.Fatal("memory != committed bytes")
	}
}

func TestCommitInvalidUTF8KeepsMemoryAndDiskEquivalent(t *testing.T) {
	dir := t.TempDir()
	s, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	state := copyFixture()
	d := state.Drafts["d"]
	d.Body = string([]byte{0xff, 0xfe})
	d.Anchor.Path = d.Body
	d.Anchor.Patch = d.Body
	state.Drafts["d"] = d
	if e = s.Commit(0, state); e != nil {
		t.Fatal(e)
	}
	memory := s.Snapshot()
	s.Close()
	s, e = Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if !reflect.DeepEqual(memory, s.Snapshot()) || memory.Drafts["d"].Body != "\ufffd\ufffd" {
		t.Fatalf("JSON normalization differs after reopening: memory=%q disk=%q equal=%v", memory.Drafts["d"].Body, s.Snapshot().Drafts["d"].Body, reflect.DeepEqual(memory, s.Snapshot()))
	}
}
