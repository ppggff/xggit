package app

import (
	"encoding/json"
	"reflect"
	"testing"
	"xggit/internal/feature/discussion"

	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/workspacenav"
)

func TestLegacyCommitPagePreservesRangeWhileWaitingForRestore(t *testing.T) {
	_, history, _ := readingFixture(t)
	old := capturePage(history)
	old.Kind, old.ReferenceMode = "commit", "selected"
	old.Included = map[string]bool{"refs/heads/main": true}
	old.Hidden = map[string]bool{"refs/heads/other": true}
	page := newPage(history.repo, old.Title, old.Kind)
	old.PageID = page.ID()
	page.awaitRestore(&old)
	applyPageInputs(page, old)
	got := pageSnapshot(page)
	if got.Kind != "commit" || got.Commit != old.Commit || got.ReferenceMode != old.ReferenceMode ||
		!reflect.DeepEqual(got.Included, old.Included) || !reflect.DeepEqual(got.Hidden, old.Hidden) {
		t.Fatalf("pending legacy commit lost its saved range: %q %v %v", got.ReferenceMode, got.Included, got.Hidden)
	}
}

// Model a v2 file written before Todo-only commands had an owner check.
func TestHistoryRejectsTodoListCommandsAndRetainsLegacyV2(t *testing.T) {
	a, p, _ := collaborationFixture(t)
	old := capturePage(p)
	old.Collaboration = collaborationView{Split: 332, Selected: "legacy", Query: "old filter", ListScroll: 48}
	var v2 savedPage
	raw, err := json.Marshal(checkpoints.page.Encoded(old))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &v2); err != nil {
		t.Fatal(err)
	}
	applyPageInputs(p, v2)
	before := pageSnapshot(p)
	content := a.collaboration.store.Snapshot()
	operations := len(a.operationStore().Snapshot())
	for _, r := range []collaboration.Request{
		{Kind: "split", Body: "240"}, {Kind: "scroll", Body: "3", Status: "4"},
		{Kind: "filter", Title: "other"}, {Kind: "tag", Target: "todo"}, {Kind: "branch"},
		{Kind: "select", Target: "legacy"}, {Kind: "new"},
	} {
		r.Repository, r.Page = a.repositoryCommandKey(a.current()), p.ID()
		result := a.submitCollaboration("collaboration.view", r)
		if result.Status != "rejected" || result.Error == nil {
			t.Fatalf("%s accepted on history: %+v", r.Kind, result)
		}
	}
	if p.notes.HasList() || !reflect.DeepEqual(before, pageSnapshot(p)) || !reflect.DeepEqual(content, a.collaboration.store.Snapshot()) || operations != len(a.operationStore().Snapshot()) {
		t.Fatal("rejected list command changed the page, storage or operation history")
	}
	live := a.UIState().Repositories[0].Pages[0].Collaboration
	if live.List() != (todoPageState{}) {
		t.Fatalf("inactive v2 fields became live: %+v", live)
	}
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "toggle"})
	// A history page has no Todo layout. Its obsolete split should not
	// travel with the retained v2 selection, filter, and scroll fields.
	if got := checkpoints.page.Encoded(pageSnapshot(p)).Collaboration; !got.Open || got.Selected != "legacy" || got.Split != 0 || got.ListScroll != 48 || got.Query != "old filter" {
		t.Fatalf("v2 compatibility fields lost or applied to discussion: %+v", got)
	}
}

func TestTwoTodoPagesKeepListsAndEditorThroughWorkspaceRestore(t *testing.T) {
	a, history, wait := collaborationFixture(t)
	ensureUndoStorage(t, a)
	s := a.current()
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	first := s.current()
	readRun(t, a, wait, "todo.open", actionExample{Mode: "new"})
	second := s.current()
	if first == second || first.notes.SharesList(second.notes) || first.historyState() != nil || history.notes.HasList() {
		t.Fatal("page owners are not isolated")
	}
	for _, title := range []string{"alpha", "beta"} {
		collabRun(t, a, first, "todo.create", collaboration.Request{Title: title, Body: title + " body"})
	}
	ids := map[string]string{}
	for _, todo := range a.collaboration.store.Snapshot().Todos {
		ids[todo.Title] = todo.ID
	}
	for i, p := range []*page{first, second} {
		title := []string{"alpha", "beta"}[i]
		readRun(t, a, wait, "todo.open", actionExample{Page: p.ID(), Target: ids[title]})
		if s.current() != p || p.notes.List().Selected != ids[title] {
			t.Fatal("targeted open changed a sibling tab")
		}
		collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "filter", Title: title})
		collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "split", Body: []string{"210", "320"}[i]})
		collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "scroll", Status: []string{"12", "48"}[i], Body: "5"})
		collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: "todo:" + ids[title]})
		r, _, err := discussion.DraftRequest(a.collaboration.store.Snapshot(), a.collaborationSpace(s), p.ID(), p.notes.Editing())
		if err != nil {
			t.Fatal(err)
		}
		r.Body = title + " private draft"
		collabRun(t, a, p, "collaboration.draft", r)
	}
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: history.ID()})
	if r := a.ExecuteUICommand(a.pageCommandRequest("history.select", string(cmdexec.EncodeArgs(tabExample{Page: second.ID(), Mode: "clear"})))); r.Status != "rejected" {
		t.Fatal("history selection accepted on Todo", r)
	}
	data, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var workspace workspaceState
	if err = json.Unmarshal(data, &workspace); err != nil || workspace.Version != 2 {
		t.Fatal("workspace v2", err, workspace.Version)
	}
	reopened := &session{repo: s.repo, pages: workspacenav.Of(newPage(s.repo, "history", "history"))}
	beforeCommands := a.commands.Len()
	a.restoreTabLayouts(workspace.TabLayouts, workspace.ActiveRepo, workspace.Sessions, workspace.SourceReadings)
	a.restoreSession(reopened, workspace.Sessions...)
	if reopened.pages.Len() != 3 || reopened.current().ID() != history.ID() || a.commands.Len() != beforeCommands {
		t.Fatal("restore changed the active owner or published an action")
	}
	for i, original := range []*page{first, second} {
		got := reopened.pages.At(i + 1)
		title := []string{"alpha", "beta"}[i]
		model := a.collaborationModel(reopened, got, false, nil)
		if got.ID() != original.ID() || got.notes.SharesList(original.notes) || got.notes.List().Query != title || got.notes.List().Selected != ids[title] ||
			model.Split != 320 || got.notes.List().ListScroll != []float32{12, 48}[i] ||
			got.notes.Editing() != "todo:"+ids[title] || model.Draft.Body != title+" private draft" {
			t.Fatalf("restored tab %d with wrong list or editor: %+v / %s", i, got.notes.List(), got.notes.Editing())
		}
	}
}

func TestCommentLocateTodoUsesAddressedOrRepositoryList(t *testing.T) {
	a, history, wait := collaborationFixture(t)
	s := a.current()
	collabRun(t, a, history, "todo.create", collaboration.Request{Title: "linked task"})
	var id string
	for key := range a.collaboration.store.Snapshot().Todos {
		id = key
	}
	collabRun(t, a, history, "thread.create", collaboration.Request{Kind: "todo", Target: id, Body: "linked discussion"})
	var thread string
	for key := range a.collaboration.store.Snapshot().Threads {
		thread = key
	}
	locate := func(p *page) {
		t.Helper()
		readRun(t, a, wait, "comment.locate", actionExample{Page: p.ID(), Target: "thread:" + thread})
		if !s.current().notes.HasList() || s.current().notes.List().Selected != id {
			t.Fatal("location did not land on its Todo")
		}
	}
	locate(history)
	first := s.current()
	readRun(t, a, wait, "todo.open", actionExample{Mode: "new"})
	second := s.current()
	locate(second)
	if s.current() != second {
		t.Fatal("location activated a sibling Todo")
	}
	locate(history)
	if s.current() != first || history.notes.HasList() {
		t.Fatal("location wrote a list outside the Todo page")
	}
}
