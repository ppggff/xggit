package app

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
)

func TestCollaborationPureViewsKeepStoreAndUseSmallContext(t *testing.T) {
	a, _, wait := collaborationFixture(t)
	readRun(t, a, wait, "todo.open", cmdexec.Args{})
	p := a.current().current()
	collabRun(t, a, p, "todo.create", collaboration.Request{Title: "existing"})
	var target string
	for id := range a.collaboration.snapshot().Todos {
		target = id
	}
	before := a.collaboration.store.Snapshot()
	raw, e := os.ReadFile(filepath.Join(filepath.Dir(prefPath()), "collaboration.json"))
	if e != nil {
		t.Fatal(e)
	}
	for _, r := range []collaboration.Request{{Kind: "split", Body: "250"}, {Kind: "scroll", Body: "4", Status: "2"}, {Kind: "filter", Title: "needle"}, {Kind: "tag", Target: "comment"}, {Kind: "expand", Target: "x", Status: "true"}, {Kind: "new"}, {Kind: "close"}, {Kind: "thread", Target: ""}, {Kind: "branch"}, {Kind: "edit"}, {Kind: "select", Target: target}} {
		r.Repository = a.repositoryCommandKey(a.current())
		r.Page = p.id
		v, e := a.resolveCollaboration("collaboration.view", r)
		if e != nil {
			t.Fatal(r.Kind, e)
		}
		if v.next.Version != 0 || v.changed || len(v.before.Drafts) != 0 || len(v.before.Comments) != 0 || len(v.before.Receipts) != 0 {
			t.Fatal("pure view obtained unrelated state", r.Kind)
		}
		if r.Kind != "select" && len(v.before.Todos) != 0 {
			t.Fatal("pure view copied todos", r.Kind)
		}
		collabRun(t, a, p, "collaboration.view", r)
	}
	afterRaw, _ := os.ReadFile(filepath.Join(filepath.Dir(prefPath()), "collaboration.json"))
	if string(raw) != string(afterRaw) || !reflect.DeepEqual(before, a.collaboration.store.Snapshot()) {
		t.Fatal("page view changed collaboration store")
	}
}
func TestCollaborationPreparedWriteRejectsReplacedStore(t *testing.T) {
	a, p, _ := collaborationFixture(t)
	v, e := a.resolveCollaboration("todo.create", collaboration.Request{Repository: a.repositoryCommandKey(a.current()), Page: p.id, Title: "must not publish", RequestID: "stale"})
	if e != nil {
		t.Fatal(e)
	}
	execution, e := a.newCollaborationExecution(cmdexec.Result{RequestID: "stale", CommandID: "todo.create"}, v)
	if e != nil {
		t.Fatal(e)
	}
	old := a.collaboration.store
	replacement, e := collaboration.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer replacement.Close()
	a.collaboration.store = replacement
	defer func() { a.collaboration.store = old }()
	if e = a.applyCollaboration(execution); e == nil {
		t.Fatal("candidate crossed store identity")
	}
	if len(replacement.Snapshot().Todos) != 0 {
		t.Fatal("replacement changed")
	}
}

func TestCollaborationSparseCollapseAndExistingEditor(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	v := wait(collabRun(t, a, p, "thread.create", collaboration.Request{Kind: "commit", OID: p.commit.OID, Body: "root"}))
	if v.Status != "completed" {
		t.Fatal(v.Error)
	}
	var comment string
	for id := range a.collaboration.snapshot().Comments {
		comment = id
	}
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "collapse", Target: comment, Status: "true"})
	if !p.collaboration.Collapsed[comment] {
		t.Fatal("collapse did not use owner thread")
	}
	editing := "reply-to:" + comment
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: editing})
	r, _, e := collaborationDraft(a.collaboration.snapshot(), a.collaborationSpace(a.current()), p.id, editing)
	if e != nil {
		t.Fatal(e)
	}
	r.Body = "original draft"
	collabRun(t, a, p, "collaboration.draft", r)
	before := a.collaboration.store.Snapshot()
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "close"})
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: editing})
	if !reflect.DeepEqual(before, a.collaboration.store.Snapshot()) {
		t.Fatal("existing draft rewritten or retargeted")
	}
	context := a.collaborationReadContext("collaboration.view", collaboration.Request{Kind: "edit", Target: editing}, p)
	if len(context.Comments) != 1 || len(context.Threads) != 1 || len(context.Drafts) != 1 || len(context.Receipts) != 0 {
		t.Fatal("editor copied unrelated state")
	}
	invalid := a.submitCollaboration("collaboration.view", collaboration.Request{Repository: a.repositoryCommandKey(a.current()), Page: p.id, Kind: "collapse", Target: "missing", Status: "true"})
	if invalid.Error == nil {
		t.Fatal("missing comment accepted")
	}
}
