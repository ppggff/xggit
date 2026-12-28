package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"xggit/internal/feature/discussion"
	"xggit/internal/feature/workspace"

	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
)

func TestWorkspaceCloseUndoRestoresMiddleSlotAndDraftBeforeRead(t *testing.T) {
	a, main, wait := collaborationFixture(t)
	ensureUndoStorage(t, a)
	s := a.current()
	source := a.repositoryCommandKey(s)
	readRun(t, a, wait, "todo.open", actionExample{Mode: "new"})
	original := s.current()
	collabRun(t, a, original, "collaboration.view", collaboration.Request{Kind: "edit", Target: "todo:new"})
	draft, _, err := discussion.DraftRequest(a.collaboration.store.Snapshot(), a.collaborationSpace(s), original.ID(), original.notes.Editing())
	if err != nil {
		t.Fatal(err)
	}
	draft.Title, draft.Body = "未提交的标题", "仅属于这个 Todo 页的正文"
	collabRun(t, a, original, "collaboration.draft", draft)
	original.sidebar, original.timeline = original.sidebar.WithFilter("unsent sidebar"), original.timeline.WithDraft(original.timeline.Draft().WithText("unsent query"))
	last := newPage(s.repo, "last", "todo")
	s.pages.Append(last)
	checkFact := func(r cmdexec.Result, kind string, from, to *page, open bool) {
		t.Helper()
		facts := presentationFacts(r, kind)
		if len(facts) != 1 {
			t.Fatalf("%s facts: %v", kind, facts)
		}
		before, after := workspace.WorkspaceFact.In(facts[0].Before), workspace.WorkspaceFact.In(facts[0].After)
		if before == nil || after == nil || before.ActivePage != from.ID() || after.ActivePage != to.ID() || after.ActiveSourceID != source || after.ActiveRepository != s.repo.Identity() || before.PageOpen == open || after.PageOpen != open || !after.RepositoryOpen {
			t.Fatalf("%s workspace: before=%+v after=%+v", kind, before, after)
		}
	}
	r := readRun(t, a, wait, "page.close", cmdexec.Address{Page: original.ID()})
	checkFact(r, "page.closed", original, main, false)
	if s.current() != main || s.pages.At(1) != last {
		t.Fatal("active middle page did not give focus to its left neighbor")
	}
	original.sidebar, original.timeline = original.sidebar.WithFilter("retired sidebar"), original.timeline.WithDraft(original.timeline.Draft().WithText("retired input"))
	serial := a.collaboration.store.Snapshot().Revision
	count := a.commands.Len()
	r = a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`))
	restored := s.current()
	if r.Status != "accepted" || restored == original || restored.commandInstance == original.commandInstance || restored.ID() != original.ID() || s.pages.At(1) != restored || s.pages.At(2) != last {
		t.Fatal("undo did not install a fresh instance in its former slot", r.Status, r.Error)
	}
	checkFact(r, "undo.applied", main, restored, true)
	// Read the checkpoint written by the inverse before delivering any Git completion.
	raw, err := os.ReadFile(filepath.Join(workspacePath(), "session.json"))
	if err != nil {
		t.Fatal(err)
	}
	var state workspaceState
	if err = json.Unmarshal(raw, &state); err != nil {
		t.Fatal(err)
	}
	saved := state.Sessions[0]
	if saved.Active != 1 || len(saved.Redo) != 1 || !reflect.DeepEqual(saved.Redo[0].Closed.Sidebar, saved.Pages[1].Sidebar) || saved.Pages[1].PageID != restored.ID() || saved.Pages[1].Inputs.Text != "unsent query" || restored.sidebar.Filter() != "unsent sidebar" || restored.timeline.Draft().Text() != "unsent query" || restored.notes.Editing() != "todo:new" {
		t.Fatal("inverse checkpoint and live drafts diverged", saved.Pages[1].Sidebar, restored.sidebar.Filter())
	}
	if r = wait(r); r.Status != "completed" {
		t.Fatal("reopen failed", r.Error)
	}
	got, _, err := discussion.DraftRequest(a.collaboration.store.Snapshot(), a.collaborationSpace(s), restored.ID(), restored.notes.Editing())
	if err != nil || got.DraftID != draft.DraftID || got.Title != draft.Title || got.Body != draft.Body || a.collaboration.store.Snapshot().Revision != serial || a.commands.Len() != count+1 {
		t.Fatal("restore lost or replayed the Todo draft", got, err)
	}
	r = readRun(t, a, wait, "history.redo", cmdexec.Empty{})
	checkFact(r, "redo.applied", restored, main, false)
	if s.current() != main || s.pages.Len() != 2 || s.pages.At(1) != last {
		t.Fatal("redo chose a different neighbor")
	}
}

func TestWorkspaceBackgroundClosePreservesPendingFocusAndTrail(t *testing.T) {
	a, p, _, wait := catalogActivationFixture(t)
	s := a.current()
	background := newPage(s.repo, "background", "todo")
	s.pages.Append(background)
	other := openOtherNavigationRepo(t, a, wait)
	readRun(t, a, wait, "repo.activate", cmdexec.Address{Repository: a.repositoryCommandKey(s)})
	readRun(t, a, wait, "ui.focus", panelExample{Target: "sidebar-filter"})
	focus := a.keyboard
	if focus.Waiting().Key == "" {
		t.Fatal("expected a pending keyboard transfer")
	}
	generation, trail := a.navigationFocus(), captureTrail(s)
	for _, step := range []struct {
		id   string
		args cmdexec.Address
	}{
		{"page.close", cmdexec.Address{Page: background.ID()}},
		{"repo.close", cmdexec.Address{Repository: other.repo.Identity()}},
	} {
		r := readRun(t, a, wait, step.id, step.args)
		after := workspace.WorkspaceFact.In(r.Receipts[0].Effects[0].After)
		if a.current() != s || s.current() != p || a.navigationFocus() != generation || a.keyboard != focus || !reflect.DeepEqual(captureTrail(s), trail) || after.ActivePage != p.ID() || after.ActiveSourceID != a.repositoryCommandKey(s) {
			t.Fatal(step.id, "changed the foreground or its pending input", a.keyboard, after)
		}
	}
}

func TestWorkspaceRepositoryCloseSelectsAdjacentRepositoryAndItsPage(t *testing.T) {
	for _, id := range []string{"repo.close", "catalog.close"} {
		t.Run(id, func(t *testing.T) {
			a, first, _, wait := catalogActivationFixture(t)
			middle := openOtherNavigationRepo(t, a, wait)
			openOtherNavigationRepo(t, a, wait)
			readRun(t, a, wait, "todo.open", actionExample{Mode: "new"})
			right := a.current()
			todo := right.current()
			readRun(t, a, wait, "repo.activate", cmdexec.Address{Repository: middle.repo.Identity()})
			for _, step := range []struct {
				close *page
				want  *page
			}{{middle, todo}, {todo, first}} {
				s := a.current()
				r := readRun(t, a, wait, id, cmdexec.Address{Repository: a.repositoryCommandKey(s)})
				facts := presentationFacts(r, "repository.closed")
				if len(facts) != 1 || a.sessions.Contains(s) || a.current().current() != step.want {
					t.Fatal(id, "wrong repository successor", r.Status)
				}
				before, after := workspace.WorkspaceFact.In(facts[0].Before), workspace.WorkspaceFact.In(facts[0].After)
				if before.ActivePage != step.close.ID() || !before.RepositoryOpen || after.ActivePage != step.want.ID() || after.ActiveSourceID != a.repositoryCommandKey(a.current()) || after.ActiveRepository != a.current().repo.Identity() || after.RepositoryOpen || after.PageOpen {
					t.Fatal(id, "incorrect repository-close receipt", before, after)
				}
				if a.prefs.ActiveRepo != a.current().repo.Location() {
					t.Fatal("durable foreground diverged")
				}
			}
		})
	}
}
