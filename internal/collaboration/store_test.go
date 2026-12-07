package collaboration

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func prep(t *testing.T, s State, cmd string, r Request) (State, Result) {
	t.Helper()
	if r.Repository == "" {
		r.Repository = "repo"
	}
	if r.RequestID == "" {
		r.RequestID = ID()
	}
	n, v, e := Prepare(s, cmd, r, Actor{ID: "user", Name: "User", Kind: "user"}, true)
	if e != nil {
		t.Fatal(e)
	}
	return n, v
}
func TestAtomicConvertRetryAndRestore(t *testing.T) {
	dir := t.TempDir()
	st, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	if other, e := Open(dir); e == nil {
		other.Close()
		t.Fatal("second writer accepted")
	}
	s, th := prep(t, st.Snapshot(), "thread.create", Request{Kind: "commit", OID: strings.Repeat("a", 40), Body: "review"})
	if e = st.Commit(0, s); e != nil {
		t.Fatal(e)
	}
	r := Request{Repository: "repo", RequestID: "convert", Target: th.ID, ExpectedRevision: 1, Title: "Fix"}
	before := st.Snapshot()
	s, td := prep(t, before, "todo.create-from-thread", r)
	if len(s.Threads[th.ID].TodoIDs) != 1 || s.Todos[td.ID].ThreadIDs[0] != th.ID {
		t.Fatal("missing atomic link")
	}
	if e = st.Commit(before.Revision, s); e != nil {
		t.Fatal(e)
	}
	repeat, id := prep(t, st.Snapshot(), "todo.create-from-thread", r)
	if id.ID != td.ID || len(repeat.Todos) != 1 {
		t.Fatal("duplicate retry")
	}
	if e = st.Commit(0, s); e != ErrConflict {
		t.Fatal("CAS missing", e)
	}
	st.Close()
	st, e = Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	if len(st.Snapshot().Todos) != 1 {
		t.Fatal("restart lost data")
	}
}

func TestDeleteHistoricalThreadKeepsLinkedTodo(t *testing.T) {
	anchor := Anchor{Kind: "working", Source: "unstaged", Worktree: "/qa"}
	state, th := prep(t, NewState(), "thread.create", Request{Kind: "working", Anchor: anchor, Body: "review"})
	state, _ = prep(t, state, "comment.reply", Request{Target: th.ID, Body: "reply", ExpectedRevision: th.Revision})
	state, todo := prep(t, state, "todo.create-from-thread", Request{Target: th.ID, Title: "Keep todo", ExpectedRevision: state.Threads[th.ID].Revision})
	req := Request{Repository: "repo", Target: th.ID, ExpectedRevision: state.Threads[th.ID].Revision, RequestID: "delete"}
	if _, _, err := Prepare(state, "thread.delete", req, Actor{ID: "bot", Name: "Bot", Kind: "agent"}, true); err == nil {
		t.Fatal("AI may not delete historical threads")
	}
	stale := req
	stale.ExpectedRevision--
	if _, _, err := Prepare(state, "thread.delete", stale, Actor{ID: "user", Name: "User", Kind: "user"}, true); err == nil {
		t.Fatal("stale confirmation accepted")
	}
	next, _ := prep(t, state, "thread.delete", req)
	if len(next.Threads) != 0 || len(next.Comments) != 0 || next.Todos[todo.ID].Title != "Keep todo" || len(next.Todos[todo.ID].ThreadIDs) != 0 {
		t.Fatal("deletion did not remove only the thread, its replies and the Todo link")
	}
	if len(state.Threads) != 1 || len(state.Comments) != 2 || len(state.Todos[todo.ID].ThreadIDs) != 1 {
		t.Fatal("prepare mutated the source state")
	}
}
func TestDraftConflictAndActorBoundaries(t *testing.T) {
	s, td := prep(t, NewState(), "todo.create", Request{Title: "user item"})
	s, _ = prep(t, s, "collaboration.draft", Request{DraftID: "page/todo", Page: "page", Target: td.ID, Kind: "todo:" + td.ID, Title: "draft", Body: "中文", ExpectedRevision: 1})
	s, _ = prep(t, s, "todo.status", Request{Target: td.ID, ExpectedRevision: 1, Status: "done"})
	before := Clone(s)
	_, _, e := Prepare(s, "todo.update", Request{Repository: "repo", RequestID: "edit", Target: td.ID, DraftID: "page/todo", Page: "page", Title: "stale", ExpectedRevision: 1}, Actor{ID: "user", Name: "User", Kind: "user"}, true)
	if e != ErrConflict || !reflect.DeepEqual(s, before) {
		t.Fatal("conflict altered data", e)
	}
	for _, cmd := range []string{"todo.update", "todo.status", "collaboration.draft.discard"} {
		_, _, e = Prepare(s, cmd, Request{Repository: "repo", RequestID: ID(), Target: td.ID, ExpectedRevision: 2, Title: "override", Status: "done", DraftID: "page/todo"}, Actor{ID: "bot", Name: "Bot", Kind: "agent"}, false)
		if e == nil {
			t.Fatal("unauthorized", cmd)
		}
	}
	_, _, e = Prepare(s, "todo.update", Request{Repository: "other", RequestID: ID(), Target: td.ID, Title: "wrong", ExpectedRevision: 2}, Actor{ID: "user", Name: "User", Kind: "user"}, true)
	if e == nil {
		t.Fatal("cross repository write")
	}
}
func TestWriteFailureAndCorruptionPreserveData(t *testing.T) {
	dir := t.TempDir()
	st, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	s, _ := prep(t, st.Snapshot(), "todo.create", Request{Title: "one"})
	if e = st.Commit(0, s); e != nil {
		t.Fatal(e)
	}
	before := st.Snapshot()
	st.path = filepath.Join(dir, "missing", "file.json")
	if e = st.Commit(before.Revision, s); e == nil {
		t.Fatal("expected failure")
	}
	if !reflect.DeepEqual(before, st.Snapshot()) {
		t.Fatal("failure changed state")
	}
	st.Close()
	bad := []byte("{broken")
	os.WriteFile(filepath.Join(dir, "collaboration.json"), bad, 0600)
	if st, e = Open(dir); e == nil {
		st.Close()
		t.Fatal("accepted corruption")
	}
	b, _ := os.ReadFile(filepath.Join(dir, "collaboration.json"))
	if string(b) != string(bad) {
		t.Fatal("corruption replaced")
	}
}

func TestNestedRepliesParentAndDraftBoundaries(t *testing.T) {
	s, thread := prep(t, NewState(), "thread.create", Request{Kind: "commit", OID: strings.Repeat("a", 40), Body: "root"})
	root := RootComment(s, thread.ID)
	s, a := prep(t, s, "comment.reply", Request{Target: thread.ID, Parent: root, Body: "A", ExpectedRevision: 1})
	s, b := prep(t, s, "comment.reply", Request{Target: thread.ID, Body: "B", ExpectedRevision: 2})
	s, c := prep(t, s, "comment.reply", Request{Target: thread.ID, Parent: a.ID, Body: "C", ExpectedRevision: 3})
	if s.Comments[b.ID].Parent != root || s.Comments[c.ID].Parent != a.ID {
		t.Fatal("parent relation lost")
	}
	s, other := prep(t, s, "thread.create", Request{Kind: "commit", OID: strings.Repeat("b", 40), Body: "other"})
	_, _, err := Prepare(s, "comment.reply", Request{Repository: "repo", Target: thread.ID, Parent: RootComment(s, other.ID), Body: "wrong", ExpectedRevision: 4}, Actor{ID: "u", Name: "User", Kind: "user"}, true)
	if err == nil {
		t.Fatal("cross-thread parent accepted")
	}
	d := Request{DraftID: "page/reply-to:" + a.ID, Page: "page", Target: thread.ID, Parent: a.ID, Kind: "reply-to:" + a.ID, Body: "saved", ExpectedRevision: 4}
	s, _ = prep(t, s, "collaboration.draft", d)
	changed := d
	changed.Parent = b.ID
	_, _, err = Prepare(s, "collaboration.draft", changed, Actor{ID: "u", Name: "User", Kind: "user"}, true)
	if err == nil {
		t.Fatal("draft retarget allowed")
	}
	s, published := prep(t, s, "comment.reply", d)
	if s.Comments[published.ID].Parent != a.ID || len(s.Drafts) != 0 {
		t.Fatal("draft not consumed at correct parent")
	}
	// Retraction preserves descendants and their parent identity.
	s, _ = prep(t, s, "comment.retract", Request{Target: a.ID, ExpectedRevision: 1})
	if s.Comments[c.ID].Parent != a.ID {
		t.Fatal("retraction reparented child")
	}
}
