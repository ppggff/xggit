package collaboration

import (
	"errors"
	"testing"
)

// An acknowledgement can disappear after the atomic commit. Reopen the
// actual store instead of assuming an in-memory retry sees the same receipt.
func TestLostAcknowledgementSurvivesReopenWithScopedRequestKeys(t *testing.T) {
	dir := t.TempDir()
	open := func() *Store {
		s, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	st := open()
	defer func() { st.Close() }()
	authors := []Actor{{ID: "user", Name: "User", Kind: "user"}, {ID: "agent-a", Name: "Agent A", Kind: "agent"}, {ID: "agent-b", Name: "Agent B", Kind: "agent"}}
	type intent struct {
		actor   Actor
		request Request
		first   Result
	}
	var intents []intent
	ids := map[string]bool{}
	for _, repo := range []string{"repo-one", "repo-two"} {
		for _, actor := range authors {
			req := Request{Repository: repo, RequestID: "same-key", Title: "new review"}
			rev, _, _, _ := st.Summary()
			next, out, changed, err := st.Prepare(rev, "todo.create", req, actor, false)
			if err != nil || !changed || out.ID == "" || ids[out.ID] {
				t.Fatal("different owner reused another acknowledgement", repo, actor.ID, err)
			}
			if err = st.Commit(rev, next); err != nil {
				t.Fatal(err)
			}
			ids[out.ID] = true
			intents = append(intents, intent{actor, req, out})
		}
	}
	st.Close()
	st = open()
	before := st.Snapshot()
	if len(before.Todos) != 6 || len(before.Receipts) != 6 {
		t.Fatal("incomplete recovery")
	}
	for _, v := range intents {
		_, result, changed, err := st.Prepare(before.Revision, "todo.create", v.request, v.actor, false)
		if err != nil || changed || result != v.first {
			t.Fatal("acknowledgement lost", v.actor.ID, result, err)
		}
		v.request.Title = "changed"
		if _, _, changed, err := st.Prepare(before.Revision, "todo.create", v.request, v.actor, false); !errors.Is(err, ErrRequestKey) || changed {
			t.Fatal("request key rebound", v.actor.ID, err)
		}
	}
	if got := st.Snapshot(); got.Revision != before.Revision || len(got.Todos) != len(ids) {
		t.Fatal("retry wrote a second copy")
	}
}
