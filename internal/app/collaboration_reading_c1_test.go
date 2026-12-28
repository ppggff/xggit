package app

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/workspacesnapshot"

	"github.com/egoist/mygo/ui"
)

func TestTodoListScrollFollowsCommandAndWheel(t *testing.T) {
	a, history, wait := collaborationFixture(t)
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	p := a.current().current()
	for i := 0; i < 45; i++ {
		body := ""
		if i == 0 {
			body = strings.Repeat("A line of discussion text.\n", 90)
		}
		collabRun(t, a, p, "todo.create", collaboration.Request{Title: fmt.Sprintf("Item %02d", i), Body: body})
	}
	model := a.collaborationModel(a.current(), p, false, nil)
	for _, item := range model.Entries {
		if item.Title == "Item 00" {
			collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "select", Target: item.ID})
		}
	}
	tt := ui.NewTester(a.view, 1200, 900)
	box, ok := tt.Find("Todo 列表")
	if !ok {
		t.Fatal("missing Todo list")
	}
	for _, offset := range []float32{120, 0, 240} {
		collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "scroll", Body: fmt.Sprint(offset / 2), Status: fmt.Sprint(offset)})
		tt.Frame()
		if got := p.notes.List().ListScroll; got != offset {
			t.Fatalf("mounted list overwrote command: got %g want %g", got, offset)
		}
		if got := p.notes.List().Scroll; got != offset/2 {
			t.Fatalf("mounted discussion overwrote command: got %g want %g", got, offset/2)
		}
		first, found := tt.Find("完成：" + model.Entries[0].Title)
		visible := found && first.Y+first.H/2 >= box.Y && first.Y+first.H/2 < box.Y+box.H
		if visible != (offset == 0) {
			t.Fatalf("first row visibility at %g: %v", offset, visible)
		}
	}
	tt.Scroll(box.X+box.W/2, box.Y+box.H/2, 0, 180)
	tt.Frame()
	afterWheel := p.notes.List().ListScroll
	if afterWheel <= 240 {
		t.Fatalf("wheel did not advance list: %g", afterWheel)
	}
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: history.ID()})
	tt.Frame()
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
	tt.Frame()
	if got := pageSnapshot(p).Collaboration.ListScroll; got != afterWheel {
		t.Fatalf("remount changed saved wheel position: got %g want %g", got, afterWheel)
	}
}

func TestCollaborationDiscussionReadingCommandAndWorkspace(t *testing.T) {
	a, commit, wait := collaborationFixture(t)
	s := a.current()
	original := a.collaboration.store.Snapshot()
	collabRun(t, a, commit, "collaboration.view", collaboration.Request{Kind: "toggle"})
	commitModel := a.collaborationModel(s, commit, true, nil)
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	todo := s.current()
	todoModel := a.collaborationModel(s, todo, false, nil)
	for _, fixture := range []struct {
		page        *page
		key, target string
	}{{commit, commitModel.PanelKey, commitModel.ScrollKey}, {todo, todoModel.PanelKey, ""}} {
		position := collaboration.DiscussionPosition{RowKey: "comment/001", Ordinal: 43, Offset: 7.5}
		r := collaboration.Request{Kind: "scroll", Target: fixture.target, Source: fixture.key, Reading: &collaboration.DiscussionAnchor{RowKey: position.RowKey, Ordinal: position.Ordinal}, Body: "7.5", Status: "0"}
		collabRun(t, a, fixture.page, "collaboration.view", r)
		data, err := json.Marshal(capturePage(fixture.page).Collaboration)
		if err != nil {
			t.Fatal(err)
		}
		var saved workspacesnapshot.AppCollaborationView
		if err := json.Unmarshal(data, &saved); err != nil || collaboration.DiscussionPosition(saved.DiscussionReading[fixture.key]) != position {
			t.Fatal("reading anchor changed during workspace encoding", err, saved)
		}
		r.Repository = a.repositoryCommandKey(s)
		r.Page = fixture.page.ID()
		r.Source += "/outdated-frame"
		result := a.submitCollaboration("collaboration.view", r)
		if result.Error == nil || collaboration.DiscussionPosition(fixture.page.notes.Reading(fixture.key)) != position {
			t.Fatal("stale report changed reading", result)
		}
	}
	if !reflect.DeepEqual(original, a.collaboration.store.Snapshot()) {
		t.Fatal("reading wrote to the collaboration store")
	}
}
