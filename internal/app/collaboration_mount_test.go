package app

import (
	"reflect"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/collaborationui"

	"github.com/egoist/mygo/ui"
)

func TestCollaborationMountRejectsDetachedEvents(t *testing.T) {
	for _, tc := range []struct{ surface, transition string }{
		{"todo", "page"}, {"todo", "repository"}, {"todo", "undo"}, {"todo", "editor"},
		{"inline", "page"}, {"compact", "repository"}, {"compact", "editor"},
	} {
		t.Run(tc.surface+"/"+tc.transition, func(t *testing.T) {
			a, history, wait := collaborationFixture(t)
			s := a.current()
			var other *page
			if tc.transition == "repository" {
				other = openOtherNavigationRepo(t, a, wait)
				readRun(t, a, wait, "repo.activate", cmdexec.Address{Repository: history.repo.Identity()})
			}
			readRun(t, a, wait, "todo.open", cmdexec.Empty{})
			todo := s.current()
			p, away, target := todo, history, "todo:new"
			if tc.surface != "todo" {
				p, away = history, todo
				readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
				target = "thread:commit:" + p.CommitID()
				if tc.surface == "inline" {
					readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
					anchor, err := discussionContent(p).Line("new", 1, 1)
					if err != nil {
						t.Fatal(err)
					}
					target = anchorEditor(anchor)
				}
			}
			collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: target})
			tt := ui.NewTester(a.view, 1200, 900)
			mounted := func() collaborationMount {
				tt.Frame()
				if tc.surface == "inline" {
					for _, m := range a.inlineCommentMounts {
						if m.controls.Publish != "" {
							return m
						}
					}
				}
				return a.collaborationInputMount
			}
			old := mounted()
			if !old.live(a) || old.controls.Publish == "" || old.inline != (tc.surface == "inline") {
				t.Fatal("missing mounted composer", tc)
			}
			switch tc.transition {
			case "page":
				readRun(t, a, wait, "page.activate", cmdexec.Address{Page: away.ID()})
				readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
			case "repository":
				readRun(t, a, wait, "repo.activate", cmdexec.Address{Repository: other.repo.Identity()})
				readRun(t, a, wait, "repo.activate", cmdexec.Address{Repository: p.repo.Identity()})
			case "undo":
				ensureUndoStorage(t, a)
				readRun(t, a, wait, "page.close", cmdexec.Address{Page: p.ID()})
				readRun(t, a, wait, "history.undo", cmdexec.Empty{})
				if s.current() == p || s.current().ID() != p.ID() {
					t.Fatal("undo failed to recreate the same public page")
				}
			case "editor":
				collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit"})
				collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: target})
			}
			stale := collaborationui.Input{Title: "late title", Body: "late body"}
			events := []collaborationui.Action{{ID: "collaboration.draft", Input: stale}, {ID: "composer.publish", Input: stale}, {ID: "collaboration.view", Input: collaborationui.Input{Kind: "filter", Title: "late query"}}}
			reject := func() {
				t.Helper()
				before := a.collaboration.store.Snapshot()
				view := s.current().collaborationValue()
				count := a.commands.Len()
				a.consumeCollaborationActions(old, events)
				if old.live(a) || !reflect.DeepEqual(before, a.collaboration.store.Snapshot()) || !reflect.DeepEqual(view, s.current().collaborationValue()) || a.commands.Len() != count {
					t.Fatal("detached input reached the command path")
				}
			}
			reject() // No render occurred during either navigation step.
			fresh := mounted()
			reject()
			if !fresh.live(a) || fresh.scene == old.scene || fresh.controls.Publish == "" {
				t.Fatal("new mount unavailable", tc)
			}
			value := collaborationui.Input{Body: "owned by the new mount"}
			if tc.surface == "todo" {
				value.Title = "new title"
			}
			a.consumeCollaborationActions(fresh, []collaborationui.Action{{ID: "collaboration.draft", Input: value}})
			d := a.collaboration.store.Snapshot().Drafts[fresh.controls.Draft.DraftID]
			if d.Body != value.Body || d.Page != p.ID() {
				t.Fatal("fresh composer failed to save to its original owner", a.error, d)
			}
		})
	}
}

func TestCollaborationMountConcurrentDraft(t *testing.T) {
	a, _, wait := collaborationFixture(t)
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	p := a.current().current()
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: "todo:new"})
	tt := ui.NewTester(a.view, 1000, 800)
	tt.Frame()
	b := a.collaborationInputMount
	update := b.controls.Draft
	update.Title = "newer title"
	collabRun(t, a, p, "collaboration.draft", update)
	before := a.collaboration.store.Snapshot()
	for _, id := range []string{"collaboration.draft", "composer.publish"} {
		a.consumeCollaborationActions(b, []collaborationui.Action{{ID: id, Input: collaborationui.Input{Title: "late title", Body: "late body"}}})
		if !reflect.DeepEqual(before, a.collaboration.store.Snapshot()) {
			t.Fatal("overwrote newer draft", id)
		}
	}
	a.consumeCollaborationActions(b, []collaborationui.Action{{ID: "collaboration.draft", Input: collaborationui.Input{Body: "independent body edit"}}})
	d := a.collaboration.store.Snapshot().Drafts[b.controls.Draft.DraftID]
	if d.Title != update.Title || d.Body != "independent body edit" {
		t.Fatal(d)
	}
	for _, action := range []collaborationui.Action{{ID: "collaboration.grant"}, {ID: "collaboration.view", Input: collaborationui.Input{Kind: "resume"}}} {
		if _, _, ok := b.command(action); ok {
			t.Fatal("unexpected widget authority", action)
		}
	}
}

func TestPageDiscussionSnapshotsOwnTheirMaps(t *testing.T) {
	var p page
	v := collaborationView{Expanded: map[string]bool{"thread": true}}
	p.installCollaborationView(v)
	v.Expanded["thread"] = false
	reading := p.collaborationValue()
	if !reading.Expanded["thread"] {
		t.Fatal("installer retained mutable input")
	}
	delete(reading.Expanded, "thread")
	if !p.notes.Expanded("thread") {
		t.Fatal("query exposed writable state")
	}
}

func TestTodoMountedStatusSharedAcrossPages(t *testing.T) {
	a, _, wait := collaborationFixture(t)
	s := a.current()
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	first := s.current()
	readRun(t, a, wait, "todo.open", actionExample{Mode: "new"})
	second := s.current()
	collabRun(t, a, second, "todo.create", collaboration.Request{Title: "shared task"})
	var item collaboration.Todo
	for _, v := range a.collaboration.store.Snapshot().Todos {
		item = v
	}
	collabRun(t, a, first, "collaboration.view", collaboration.Request{Kind: "filter", Title: "shared", Status: "all"})
	collabRun(t, a, second, "collaboration.view", collaboration.Request{Kind: "filter", Status: "all"})
	collabRun(t, a, first, "collaboration.view", collaboration.Request{Kind: "scroll", Status: "50", Body: "0"})
	before := first.collaborationValue()
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	a.consumeCollaborationActions(a.collaborationInputMount, []collaborationui.Action{{ID: "todo.status", Input: collaborationui.Input{Target: item.ID, Status: "done", ExpectedRevision: item.Revision}}})
	for _, p := range []*page{first, second} {
		model := a.collaborationModel(s, p, false, nil)
		found := false
		for _, e := range model.Entries {
			if e.ID == item.ID && e.Status == "done" && e.Revision == item.Revision+1 {
				found = true
			}
		}
		if !found {
			t.Fatal("shared revision missing from page", p.ID(), a.error)
		}
	}
	if !reflect.DeepEqual(first.collaborationValue(), before) || s.current() != second {
		t.Fatal("status write modified sibling page navigation or reading")
	}
}

// Expanding another panel can rebuild the editor even if Editing is identical.
// An in-flight native composition must survive that admission attempt.
func TestCollaborationMountHandoffBeforePanelChange(t *testing.T) {
	a, p, _ := collaborationFixture(t)
	target := "thread:commit:" + p.CommitID()
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: target})
	tt := ui.NewTester(a.view, 1200, 900)
	if err := tt.Click("讨论草稿"); err != nil {
		t.Fatal(err)
	}
	tt.Compose("候选", 2)
	b := a.collaborationInputMount
	req := collaboration.Request{Repository: b.repository, Page: p.ID(), Kind: "expand", Target: b.editor.Panel, Status: "true"}
	// The compact header may already be open; start from its actual per-panel flag.
	if p.notes.Expanded(b.editor.Panel) {
		req.Status = "false"
	}
	before := p.collaborationValue()
	result := a.submitCollaboration("collaboration.view", req)
	if result.Error == nil || result.Error.Code != "input_in_progress" || !b.live(a) || !reflect.DeepEqual(before, p.collaborationValue()) {
		t.Fatal(result.Error, b.live(a), req.Status)
	}
}
