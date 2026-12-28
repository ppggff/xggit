package app

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/feature/discussion"
)

func TestCollaborationPureViewsKeepStoreAndUseSmallContext(t *testing.T) {
	a, _, wait := collaborationFixture(t)
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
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
		r.Page = p.ID()
		v, e := discussion.Resolve(&discussionHost{featureHost: featureHost{a}}, "collaboration.view", r)
		if e != nil {
			t.Fatal(r.Kind, e)
		}
		if v.Scope().Prepared || v.Scope().Changed || v.Scope().Drafts != 0 || v.Scope().Comments != 0 || v.Scope().Receipts != 0 {
			t.Fatal("pure view obtained unrelated state", r.Kind)
		}
		if r.Kind != "select" && v.Scope().Todos != 0 {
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
	h := &discussionHost{featureHost: featureHost{a}}
	v, e := discussion.Resolve(h, "todo.create", collaboration.Request{Repository: a.repositoryCommandKey(a.current()), Page: p.ID(), Title: "must not publish", RequestID: "stale"})
	if e != nil {
		t.Fatal(e)
	}

	prepared := prepareFeatureIntent[discussion.Host]("todo.create", h, h.bind(v), commandInvocation{})
	execution, e := prepared.start(cmdexec.Result{RequestID: "stale", CommandID: "todo.create"})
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
	v := wait(collabRun(t, a, p, "thread.create", collaboration.Request{Kind: "commit", OID: p.CommitID(), Body: "root"}))
	if v.Status != "completed" {
		t.Fatal(v.Error)
	}
	var comment string
	for id := range a.collaboration.snapshot().Comments {
		comment = id
	}
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "collapse", Target: comment, Status: "true"})
	if !p.notes.Collapsed()[comment] {
		t.Fatal("collapse did not use owner thread")
	}
	editing := "reply-to:" + comment
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: editing})
	r, _, e := discussion.DraftRequest(a.collaboration.snapshot(), a.collaborationSpace(a.current()), p.ID(), editing)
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
	context := discussion.ReadContext(a.collaboration.store, "collaboration.view", collaboration.Request{Kind: "edit", Target: editing}, p.ID())
	if len(context.Comments) != 1 || len(context.Threads) != 1 || len(context.Drafts) != 1 || len(context.Receipts) != 0 {
		t.Fatal("editor copied unrelated state")
	}
	invalid := a.submitCollaboration("collaboration.view", collaboration.Request{Repository: a.repositoryCommandKey(a.current()), Page: p.ID(), Kind: "collapse", Target: "missing", Status: "true"})
	if invalid.Error == nil {
		t.Fatal("missing comment accepted")
	}
}
