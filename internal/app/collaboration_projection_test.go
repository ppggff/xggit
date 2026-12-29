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
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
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
					{
						v := p.collaborationValue()
						v.Query = query
						p.installCollaborationView(v)
					}
					{
						v := p.collaborationValue()
						v.Filter = filter
						p.installCollaborationView(v)
					}
					{
						v := p.collaborationValue()
						v.Tag = tag
						p.installCollaborationView(v)
					}
					{
						v := p.collaborationValue()
						v.Selected = selected
						p.installCollaborationView(v)
					}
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
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	s := a.current()
	p := s.current()
	collabRun(t, a, p, "todo.create", collaboration.Request{Title: "original"})
	{
		v := p.collaborationValue()
		v.Editing = "todo:new"
		p.installCollaborationView(v)
	}
	a.collaborationModel(s, p, false, nil)
	builds := s.collaborationProjection.Builds()
	listBuilds := p.collaborationList.Builds()
	for i := 0; i < 100; i++ {
		collabRun(t, a, p, "collaboration.draft", collaboration.Request{DraftID: p.ID() + "/todo:new", Kind: "todo:new", Title: fmt.Sprint(i)})
		got := a.collaborationModel(s, p, false, nil)
		if got.Draft.Title != fmt.Sprint(i) {
			t.Fatal("stale draft")
		}
	}
	if s.collaborationProjection.Builds() != builds || p.collaborationList.Builds() != listBuilds {
		t.Fatal("draft rebuilt published list")
	}
	q := newPage(p.repo, "second", "todo")
	{
		v := q.collaborationValue()
		v.Query = "no results"
		q.installCollaborationView(v)
	}
	{
		v := q.collaborationValue()
		v.Filter = "all"
		q.installCollaborationView(v)
	}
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
	a.collaboration.local = a.collaboration.local.WithPending(collaboration.Draft{ID: p.ID() + "/todo:new", Space: a.collaborationSpace(s), Page: p.ID(), Kind: "todo:new", Title: "unsaved"})
	got = a.collaborationModel(s, p, false, nil)
	if !got.Unsaved || got.Draft.Title != "unsaved" {
		t.Fatal("pending lost")
	}
}

func TestCollaborationIndexRefreshRejectsHeldResult(t *testing.T) {
	a, _, wait := collaborationFixture(t)
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	s := a.current()
	p := s.current()
	{
		v := p.collaborationValue()
		v.Branch = "refs/heads/main"
		p.installCollaborationView(v)
	}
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
	oldKey := p.collaborationIndex.Key()
	a.refreshPage(nil, s, p)
	if p.collaborationIndexEpoch == 0 || a.collaborationIndexKeyForProjection(s, p, nil) == oldKey {
		t.Fatal("refresh did not advance identity")
	}
	old()
	if p.collaborationIndex.Ready() {
		t.Fatal("stale result installed")
	}
	a.maintainCollaborationIndex(s, p)
	receive()()
	if !p.collaborationIndex.Ready() {
		t.Fatal("fresh result missing")
	}
	key := a.collaborationIndexKeyForProjection(s, p, nil)
	a.prefs.GitExecutable = "/different/git"
	if a.collaborationIndexKeyForProjection(s, p, nil) == key {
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
	if s.collaborationProjection.HasEntries() || s.collaborationProjection.HasPrivateRecords() {
		t.Fatal("compact path retains unrelated data")
	}
	got.Threads[0].TodoIDs[0] = "mutated"
	if a.collaborationModel(s, p, true, nil).Threads[0].TodoIDs[0] != "linked" {
		t.Fatal("compact model aliases session projection")
	}
}

func TestCollaborationProjectionCurrentActionsAndHiddenSelection(t *testing.T) {
	a, _, wait := collaborationFixture(t)
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	s := a.current()
	p := s.current()
	space := a.collaborationSpace(s)
	v := a.collaboration.store.Snapshot()
	v.Threads["t"] = collaboration.Thread{ID: "t", Space: space, Root: "c", Revision: 1}
	v.Comments["c"] = collaboration.Comment{ID: "c", Thread: "t", Body: "root"}
	a.collaboration.store.Commit(v.Revision, v)
	{
		v := p.collaborationValue()
		v.Selected = "thread:t"
		p.installCollaborationView(v)
	}
	{
		v := p.collaborationValue()
		v.Expanded = map[string]bool{"todo:thread:t": true}
		p.installCollaborationView(v)
	}
	{
		v := p.collaborationValue()
		v.Editing = "reply:t"
		p.installCollaborationView(v)
	}
	a.collaborationModel(s, p, false, nil)
	v = a.collaboration.store.Snapshot()
	th := v.Threads["t"]
	th.Revision = 2
	v.Threads["t"] = th
	v.Comments["r"] = collaboration.Comment{ID: "r", Thread: "t", Parent: "c", Body: "AI reply"}
	a.collaboration.store.Commit(v.Revision, v)
	{
		v := p.collaborationValue()
		v.Query = "invisible"
		p.installCollaborationView(v)
	}
	got := a.collaborationModel(s, p, false, nil)
	if len(got.Entries) != 0 || got.SelectedEntry == nil || got.SelectedEntry.Revision != 2 || got.Draft.ExpectedRevision != 2 || len(got.Comments) != 2 {
		t.Fatal("selection/action version stale")
	}
	{
		v := p.collaborationValue()
		v.Query = ""
		p.installCollaborationView(v)
	}
	a.collaborationModel(s, p, false, nil)
	n := p.collaborationRows.Builds()
	{
		v := p.collaborationValue()
		v.Selected = "missing"
		p.installCollaborationView(v)
	}
	a.collaborationModel(s, p, false, nil)
	if p.collaborationRows.Builds() != n {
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
