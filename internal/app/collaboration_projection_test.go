package app

import (
	"fmt"
	"reflect"
	"testing"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/gitread"
)

func TestCollaborationProjectionMatchesReference(t *testing.T) {
	a, _, wait := collaborationFixture(t)
	readRun(t, a, wait, "todo.open", cmdexec.Args{})
	s := a.current()
	p := s.current()
	space := a.collaborationSpace(s)
	v := a.collaboration.store.Snapshot()
	for i := 0; i < 20; i++ {
		id := fmt.Sprint(i)
		v.Todos[id] = collaboration.Todo{ID: id, Space: space, Title: "中文 " + id, Body: "long\nbody", Status: []string{"open", "done"}[i%2], Archived: i%3 == 0, Updated: int64(i % 4), ThreadIDs: []string{"t" + id}}
		v.Threads["t"+id] = collaboration.Thread{ID: "t" + id, Space: space, Root: "c" + id, Anchor: collaboration.Anchor{Kind: "todo", Todo: id}, TodoIDs: []string{id}, Revision: 4}
		v.Comments["c"+id] = collaboration.Comment{ID: "c" + id, Thread: "t" + id, Body: "内容\n正文", Created: int64(i), Retracted: i%3 == 0}
		v.Comments["r"+id] = collaboration.Comment{ID: "r" + id, Thread: "t" + id, Parent: "c" + id, Body: "reply"}
	}
	if err := a.collaboration.store.Commit(v.Revision, v); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{"", "中文", "no results"} {
		for _, filter := range []string{"open", "done", "all", "archived"} {
			for _, tag := range []string{"", "todo", "comment", "todo-comment"} {
				for _, selected := range []string{"1", "thread:t2", "missing"} {
					p.todo.Query = query
					p.todo.Filter = filter
					p.todo.Tag = tag
					p.todo.Selected = selected
					for repeat := 0; repeat < 2; repeat++ {
						got := a.collaborationModel(s, p, false, nil)
						want := a.legacyCollaborationModel(s, p, false, nil)
						if !got.Expanded {
							want.Comments = nil
						}
						if !reflect.DeepEqual(got, want) {
							t.Fatalf("projection mismatch query=%q filter=%s tag=%s selected=%s repeat=%d", query, filter, tag, selected, repeat)
						}
					}
				}
			}
		}
	}
}

func TestCollaborationProjectionDraftAndPageIsolation(t *testing.T) {
	a, _, wait := collaborationFixture(t)
	readRun(t, a, wait, "todo.open", cmdexec.Args{})
	s := a.current()
	p := s.current()
	collabRun(t, a, p, "todo.create", collaboration.Request{Title: "original"})
	p.collaboration.Editing = "todo:new"
	a.collaborationModel(s, p, false, nil)
	builds := s.collaborationProjection.builds
	listBuilds := p.collaborationList.builds
	for i := 0; i < 100; i++ {
		collabRun(t, a, p, "collaboration.draft", collaboration.Request{DraftID: p.id + "/todo:new", Kind: "todo:new", Title: fmt.Sprint(i)})
		got := a.collaborationModel(s, p, false, nil)
		if got.Draft.Title != fmt.Sprint(i) {
			t.Fatal("stale draft")
		}
	}
	if s.collaborationProjection.builds != builds || p.collaborationList.builds != listBuilds {
		t.Fatal("draft rebuilt published list")
	}
	q := newPage(p.repo, "second", "todo")
	q.todo.Query = "no results"
	q.todo.Filter = "all"
	empty := a.collaborationModel(s, q, false, nil)
	if empty.Entries == nil || len(empty.Entries) != 0 {
		t.Fatal("empty results fallback")
	}
	got := a.collaborationModel(s, p, false, nil)
	if len(got.Entries) != 1 {
		t.Fatal("page filter leaked")
	}
	got.Entries[0].Title = "mutated"
	got.TodoTitles[got.Entries[0].ID] = "mutated"
	if next := a.collaborationModel(s, p, false, nil); next.Entries[0].Title != "original" {
		t.Fatal("UI mutated cached rows")
	}
	// Pending overrides current draft even with unchanged Store generation.
	a.collaboration.pending = map[string]collaboration.Draft{p.id + "/todo:new": {ID: p.id + "/todo:new", Space: a.collaborationSpace(s), Page: p.id, Kind: "todo:new", Title: "unsaved"}}
	got = a.collaborationModel(s, p, false, nil)
	if !got.Unsaved || got.Draft.Title != "unsaved" {
		t.Fatal("pending lost")
	}
}

func TestCollaborationIndexRefreshRejectsHeldResult(t *testing.T) {
	a, _, wait := collaborationFixture(t)
	readRun(t, a, wait, "todo.open", cmdexec.Args{})
	s := a.current()
	p := s.current()
	p.todo.Branch = "refs/heads/main"
	callbacks := make(chan func(), 4)
	a.uiPost = func(fn func()) { callbacks <- fn }
	a.maintainCollaborationIndex(s, p)
	receive := func() func() {
		t.Helper()
		select {
		case fn := <-callbacks:
			return fn
		case <-time.After(5 * time.Second):
			t.Fatal("worker timeout")
			return nil
		}
	}
	old := receive()
	oldKey := p.collaborationIndex.key
	a.refreshPage(nil, s, p)
	if p.collaborationIndexEpoch == 0 || a.collaborationIndexKey(s, p) == oldKey {
		t.Fatal("refresh did not advance identity")
	}
	old()
	if p.collaborationIndex.ready {
		t.Fatal("stale result installed")
	}
	a.maintainCollaborationIndex(s, p)
	receive()()
	if !p.collaborationIndex.ready {
		t.Fatal("fresh result missing")
	}
	key := a.collaborationIndexKey(s, p)
	a.prefs.GitExecutable = "/different/git"
	if a.collaborationIndexKey(s, p) == key {
		t.Fatal("execution configuration absent from identity")
	}
}

func TestCollaborationCompactProjectionDoesNotBuildListOrLendSlices(t *testing.T) {
	a, p, _ := collaborationFixture(t)
	s := a.current()
	space := a.collaborationSpace(s)
	v := a.collaboration.store.Snapshot()
	v.Threads["t"] = collaboration.Thread{ID: "t", Space: space, Root: "c", Anchor: collaborationAnchor(p), TodoIDs: []string{"linked"}}
	v.Comments["c"] = collaboration.Comment{ID: "c", Thread: "t", Body: "content"}
	if e := a.collaboration.store.Commit(v.Revision, v); e != nil {
		t.Fatal(e)
	}
	got := a.collaborationModel(s, p, true, nil)
	if s.collaborationProjection.entries != nil || s.collaborationProjection.state.Drafts != nil || s.collaborationProjection.state.Grants != nil {
		t.Fatal("compact path retains unrelated data")
	}
	got.Threads[0].TodoIDs[0] = "mutated"
	if a.collaborationModel(s, p, true, nil).Threads[0].TodoIDs[0] != "linked" {
		t.Fatal("compact model aliases session projection")
	}
}

func TestCollaborationProjectionCurrentActionsAndHiddenSelection(t *testing.T) {
	a, _, wait := collaborationFixture(t)
	readRun(t, a, wait, "todo.open", cmdexec.Args{})
	s := a.current()
	p := s.current()
	space := a.collaborationSpace(s)
	v := a.collaboration.store.Snapshot()
	v.Threads["t"] = collaboration.Thread{ID: "t", Space: space, Root: "c", Revision: 1}
	v.Comments["c"] = collaboration.Comment{ID: "c", Thread: "t", Body: "root"}
	a.collaboration.store.Commit(v.Revision, v)
	p.todo.Selected = "thread:t"
	p.collaboration.Expanded = map[string]bool{"todo:thread:t": true}
	p.collaboration.Editing = "reply:t"
	a.collaborationModel(s, p, false, nil)
	v = a.collaboration.store.Snapshot()
	th := v.Threads["t"]
	th.Revision = 2
	v.Threads["t"] = th
	v.Comments["r"] = collaboration.Comment{ID: "r", Thread: "t", Parent: "c", Body: "AI reply"}
	a.collaboration.store.Commit(v.Revision, v)
	p.todo.Query = "invisible"
	got := a.collaborationModel(s, p, false, nil)
	if len(got.Entries) != 0 || got.SelectedEntry == nil || got.SelectedEntry.Revision != 2 || got.Draft.ExpectedRevision != 2 || len(got.Comments) != 2 {
		t.Fatal("selection/action version stale")
	}
	p.todo.Query = ""
	a.collaborationModel(s, p, false, nil)
	n := p.collaborationRows.builds
	p.todo.Selected = "missing"
	a.collaborationModel(s, p, false, nil)
	if p.collaborationRows.builds != n {
		t.Fatal("selection rebuilt filter")
	}
}

func TestCollaborationSSHBindingUsesStableConfiguration(t *testing.T) {
	factory := gitread.NewBindingFactory(nil)
	defer factory.Close()
	expected := gitread.Executor{SSH: gitread.SSHConfig{Host: "p2-config-test", Adapter: "ssh-native"}}
	bound, e := factory.Bind(expected)
	if e != nil {
		t.Fatal(e)
	}
	if bound.Executor() == expected {
		t.Fatal("test must include private runtime transport identity")
	}
	if cmdkernel.Key(bound.Executor()) != cmdkernel.Key(expected) {
		t.Fatal("equivalent SSH config rejected")
	}
	changed := expected
	changed.SSH.Git = "/other/git"
	if cmdkernel.Key(bound.Executor()) == cmdkernel.Key(changed) {
		t.Fatal("changed execution config accepted")
	}
}
