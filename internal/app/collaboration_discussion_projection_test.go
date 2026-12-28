package app

import (
	"fmt"
	"reflect"
	"testing"
	"xggit/internal/collaboration"
	"xggit/internal/feature/discussion"
)

func TestDiscussionSummaryExpansionAndDraftIsolation(t *testing.T) {
	a, p, _ := collaborationFixture(t)
	s := a.current()
	state := a.collaboration.store.Snapshot()
	space := a.collaborationSpace(s)
	anchor := collaborationAnchor(p)
	state.Threads["t"] = collaboration.Thread{ID: "t", Space: space, Root: "root", Anchor: anchor, Revision: 1}
	state.Comments["root"] = collaboration.Comment{ID: "root", Thread: "t", Body: "中文根", Revision: 1}
	for i := 0; i < 100; i++ {
		id := fmt.Sprint(i)
		state.Comments[id] = collaboration.Comment{ID: id, Thread: "t", Parent: "root", Body: "reply"}
	}
	if e := a.collaboration.store.Commit(state.Revision, state); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 2; i++ {
		m := a.collaborationModel(s, p, true, nil)
		if len(m.Threads) != 1 || len(m.Comments) != 0 || s.collaborationProjection.HasCommentsIndex() {
			t.Fatal("summary built hidden body")
		}
	}
	{
		v := p.collaborationValue()
		v.Editing = "reply:t"
		p.installCollaborationView(v)
	}
	{
		v := p.collaborationValue()
		v.Open = true
		p.installCollaborationView(v)
	}
	for i := 0; i < 100; i++ {
		r, _, err := discussion.DraftRequest(a.collaboration.store.Snapshot(), space, p.ID(), p.notes.Editing())
		if err != nil {
			t.Fatal(err)
		}
		r.Body = fmt.Sprint(i)
		collabRun(t, a, p, "collaboration.draft", r)
	}
	m := a.collaborationModel(s, p, true, nil)
	if len(m.Comments) != 101 || m.Draft.Body != "99" {
		t.Fatal("expanded content or draft missing")
	}
	m.Comments[0].Body = "UI mutation"
	if a.collaborationModel(s, p, true, nil).Comments[0].Body == "UI mutation" {
		t.Fatal("UI polluted index")
	}
	q := newPage(p.repo, "second", "todo")
	{
		v := q.collaborationValue()
		v.Selected = "thread:t"
		q.installCollaborationView(v)
	}
	closed := a.collaborationModel(s, q, false, nil)
	if len(closed.Comments) != 0 {
		t.Fatal("page expansion leaked")
	}
	{
		v := q.collaborationValue()
		v.Expanded = map[string]bool{"todo:thread:t": true}
		q.installCollaborationView(v)
	}
	if len(a.collaborationModel(s, q, false, nil).Comments) != 101 {
		t.Fatal("cached summary reused on expansion")
	}
	{
		v := q.collaborationValue()
		v.Expanded["todo:thread:t"] = false
		q.installCollaborationView(v)
	}
	if len(a.collaborationModel(s, q, false, nil).Comments) != 0 {
		t.Fatal("cached body reused on collapse")
	}
	v := a.collaboration.store.Snapshot()
	co := v.Comments["root"]
	co.Body = "external edit without revision"
	v.Comments["root"] = co
	if e := a.collaboration.store.Commit(v.Revision, v); e != nil {
		t.Fatal(e)
	}
	{
		v := p.collaborationValue()
		v.Open = false
		p.installCollaborationView(v)
	}
	a.collaborationModel(s, p, true, nil)
	if s.collaborationProjection.HasCommentsIndex() {
		t.Fatal("invalidated summary built bodies")
	}
	{
		v := p.collaborationValue()
		v.Open = true
		p.installCollaborationView(v)
	}
	m = a.collaborationModel(s, p, true, nil)
	found := false
	for _, co := range m.Comments {
		if co.ID == "root" {
			found = co.Body == "external edit without revision"
		}
	}
	if !found || m.Draft.Body != "99" {
		t.Fatal("stale content or lost draft")
	}
}
func TestDiscussionAnchorIndexMatchesExistingEquivalence(t *testing.T) {
	for _, kind := range []string{"commit", "comparison", "working", "line", "todo", "repo", "unknown"} {
		a := collaboration.Anchor{Kind: kind, OID: "oid", Old: "old", New: "new", Path: "path", Line: 1, EndLine: 2, Side: "old", Source: "src", Snapshot: "snap", Todo: "todo", Context: "ctx", Patch: "patch"}
		for i := 0; i < reflect.TypeOf(a).NumField(); i++ {
			b := a
			f := reflect.ValueOf(&b).Elem().Field(i)
			switch f.Kind() {
			case reflect.String:
				f.SetString(f.String() + "changed")
			case reflect.Bool:
				f.SetBool(!f.Bool())
			default:
				f.SetInt(f.Int() + 1)
			}
			ka, va := discussion.AnchorKey(a)
			kb, vb := discussion.AnchorKey(b)
			if (va && vb && ka == kb) != discussion.SameAnchor(a, b) {
				t.Fatalf("key mismatch %s field %d", kind, i)
			}
		}
	}
}

func TestDiscussionLegacyRootsAndSelectedBodyIndex(t *testing.T) {
	a, p, _ := collaborationFixture(t)
	s := a.current()
	v := a.collaboration.store.Snapshot()
	space := a.collaborationSpace(s)
	anchor := collaborationAnchor(p)
	v.Threads["small"] = collaboration.Thread{ID: "small", Space: space, Anchor: anchor}
	v.Comments["z"] = collaboration.Comment{ID: "z", Thread: "small", Body: "later", Created: 2}
	v.Comments["a"] = collaboration.Comment{ID: "a", Thread: "small", Body: "first", Created: 1}
	other := anchor
	other.OID = "unrelated"
	v.Threads["other"] = collaboration.Thread{ID: "other", Space: space, Root: "other-root", Anchor: other}
	for i := 0; i < 3000; i++ {
		id := fmt.Sprint("other-", i)
		v.Comments[id] = collaboration.Comment{ID: id, Thread: "other", Body: "unrelated text"}
	}
	if e := a.collaboration.store.Commit(v.Revision, v); e != nil {
		t.Fatal(e)
	}
	{
		v := p.collaborationValue()
		v.Open = true
		p.installCollaborationView(v)
	}
	m := a.collaborationModel(s, p, true, nil)
	if len(m.Threads) != 1 || m.Threads[0].Root != "a" || len(m.Comments) != 2 || m.Comments[1].Parent != "a" {
		t.Fatal("legacy root normalization or selected topic changed")
	}
	old := a.legacyCollaborationModel(s, p, true, nil)
	if !reflect.DeepEqual(m.Comments, old.Comments) || !reflect.DeepEqual(m.Threads, old.Threads) {
		t.Fatal("expanded payload differs from legacy")
	}
	// The repository index owns only map keys, not a second Comment collection.
	d := s.collaborationProjection
	if d.IndexedComments("other") != 3000 || d.IndexedComments("small") != 2 {
		t.Fatal("index lost keys")
	}
}
