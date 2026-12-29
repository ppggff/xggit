package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"xggit/internal/feature"
	"xggit/internal/feature/history"
	"xggit/internal/feature/undo"

	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/workspacenav"
)

func TestUndoReadPreparationDoesNotPublishCandidateState(t *testing.T) {
	for _, kind := range []string{"filter", "scope"} {
		t.Run(kind, func(t *testing.T) {
			a, s, p, _, _ := makeLinkedUndo(t, kind)
			before := currentFilter(s, p)
			query := p.timeline.Query().Clone()
			original := undo.SaveEntries(s.undo.Entries(false))
			q := fileSelectionQueue(a)
			result := a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`))
			if result.Status != "accepted" || !s.undoRun.progress.Busy() || !history.SameFilter(before, currentFilter(s, p)) || !reflect.DeepEqual(query, p.timeline.Query()) || s.undo.Len(true) != 0 {
				t.Fatal("candidate modified business state before its read", result.Status, result.Error)
			}
			data, err := a.workspaceSnapshot()
			if err != nil {
				t.Fatal(err)
			}
			var saved workspaceState
			if err = json.Unmarshal(data, &saved); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(saved.Sessions[0].Undo, original) || !reflect.DeepEqual(saved.Sessions[0].Pages[0].Included, before.Included) || !reflect.DeepEqual(saved.Sessions[0].Pages[0].Query, query) {
				t.Fatal("checkpoint stored an unpublished inverse")
			}
			callback := receiveProfileCallback(t, q)
			callback()
			result, _ = a.UICommandResult(result.RequestID)
			result = waitReadLifecycle(t, a, q, result)
			if result.Status != "completed" || s.undo.Len(true) != 1 || s.undo.Len(false) != 0 {
				t.Fatal("read did not publish inverse", result.Status, result.Error)
			}
			joint := false
			for _, r := range result.Receipts {
				body, inverse := false, false
				for _, f := range r.Effects {
					body = body || f.Kind == "page.body.ready" && feature.BodyFact.In(f.After).Kind == "history"
					inverse = inverse || f.Kind == "undo.applied"
				}
				joint = joint || body && inverse
			}
			if !joint {
				t.Fatal("history and inverse were not the same atomic publication")
			}
			snapshot := pageSnapshot(p)
			stack := undo.SaveEntries(s.undo.Entries(true))
			callback() // A duplicate owner callback cannot republish a completed job.
			frozen, _ := a.UICommandResult(result.RequestID)
			if !reflect.DeepEqual(snapshot, pageSnapshot(p)) || !reflect.DeepEqual(stack, undo.SaveEntries(s.undo.Entries(true))) || !reflect.DeepEqual(result, frozen) {
				t.Fatal("duplicate result changed model, stack or frozen receipts")
			}
		})
	}
}

func TestUndoWorkspaceFailureRetainsActualInverseAndPriorSnapshot(t *testing.T) {
	for _, kind := range []string{"filter", "scope", "close-page"} {
		t.Run(kind, func(t *testing.T) {
			a, s, _, wait, _ := makeLinkedUndo(t, kind)
			if err := a.checkpoint(true); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(filepath.Join(workspacePath(), "session.json"))
			if err != nil {
				t.Fatal(err)
			}
			info, err := os.Stat(workspacePath())
			if err != nil {
				t.Fatal(err)
			}
			if err = os.Chmod(workspacePath(), 0500); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { os.Chmod(workspacePath(), info.Mode().Perm()) })
			result := wait(a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`)))
			if result.Status != "failed" || result.Error == nil || result.Error.Code != "undo_save_failed" || s.undo.Len(true) != 1 || s.undo.Len(false) != 0 || s.undoRun.progress.Busy() || s.undoRun.current != nil {
				t.Fatal("failed save lost actual inverse or settlement", result.Status, result.Error)
			}
			if len(presentationFacts(result, "undo.applied")) != 1 {
				t.Fatal("failed save lost actual prefix")
			}
			after, err := os.ReadFile(filepath.Join(workspacePath(), "session.json"))
			if err != nil || !reflect.DeepEqual(before, after) {
				t.Fatal("failed checkpoint destroyed prior valid snapshot", err)
			}
			if err = os.Chmod(workspacePath(), info.Mode().Perm()); err != nil {
				t.Fatal(err)
			}
			if err = a.checkpoint(true); err != nil {
				t.Fatal(err)
			}
			after, err = os.ReadFile(filepath.Join(workspacePath(), "session.json"))
			var saved workspaceState
			if err != nil || json.Unmarshal(after, &saved) != nil || len(saved.Sessions[0].Redo) != 1 {
				t.Fatal("explicit retry failed to save actual state", err)
			}
		})
	}
}

func TestUndoMissingStoreUnknownPayloadAndStaleProjectionFailClosed(t *testing.T) {
	a, s, _ := operationFixture(t)
	toggleFavoriteForTest(t, a, s, bookmark.Bookmark{Kind: "branch", Target: "main"})
	workspace := a.resume
	a.resume = nil // Explicitly remove the now-required forward storage fixture.
	if r := a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`)); r.Status != "rejected" || s.undo.Len(true) != 0 {
		t.Fatal("inverse without storage admitted", r.Status)
	}
	a.resume = workspace
	a.UIState()
	token := a.undoState(s).Token
	toggleFavoriteForTest(t, a, s, bookmark.Bookmark{Kind: "branch", Target: "other"})
	if r := a.ExecuteUICommand(a.pageExportRequest("history.undo", historyMenuInput{ProjectionToken: token})); r.Status != "rejected" || s.undo.Len(true) != 0 {
		t.Fatal("stale inverse projection admitted", r.Status)
	}
	s.undo = undo.FromStacks[undoCommand](append(s.undo.Entries(false), undoCommand{Stored: savedUndo{Kind: "unknown"}}), s.undo.Entries(true))
	if r := a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`)); r.Status != "rejected" || s.undo.Len(true) != 0 {
		t.Fatal("unsupported inverse admitted", r.Status)
	}
}

func TestUndoPreparedPayloadIsDetachedAndKeepsItsExactKey(t *testing.T) {
	for _, kind := range []string{"favorite", "filter", "scope", "close-page"} {
		t.Run(kind, func(t *testing.T) {
			a, s, _, _, _ := makeLinkedUndo(t, kind)
			intent, err := a.resolveUndoReplay(false, undo.Request{})
			if err != nil {
				t.Fatal(err)
			}
			before := undo.Key(s.undo.At(false, 0))
			if undo.Key(intent.command) != before {
				t.Fatal("cloning changed actual payload identity")
			}
			intent.command.Before.Hidden = map[string]bool{"detached": true}
			if intent.command.Closed != nil {
				intent.command.Closed.Folds = map[string]bool{"detached": true}
			}
			if undo.Key(s.undo.At(false, 0)) != before {
				t.Fatal("prepared inverse aliases stored payload")
			}
		})
	}
}

func TestUndoReopenedPageDoesNotOwnTheStoredInverseMaps(t *testing.T) {
	a, history, wait := readingFixture(t)
	ensureUndoStorage(t, a)
	s := a.current()
	readRun(t, a, wait, "file.history", tabExample{Revision: history.CommitID(), Path: "README.md"})
	filePage := s.current()
	{
		nextFolds := filePage.timeline.Folds()
		nextFolds["initial"] = true
		filePage.timeline = filePage.timeline.WithFolds(nextFolds)
	}
	readRun(t, a, wait, "page.close", cmdexec.Address{Page: filePage.ID()})
	result := readRun(t, a, wait, "history.undo", cmdexec.Empty{})
	if result.Status != "completed" {
		t.Fatal(result.Error)
	}
	before := undo.Key(s.undo.At(true, 0))
	p := s.current()
	if p.ID() != filePage.ID() || !p.timeline.Folds()["initial"] {
		t.Fatal("reopened file history did not restore its fold state")
	}
	{
		nextFolds := p.timeline.Folds()
		nextFolds["later-component-change"] = true
		p.timeline = p.timeline.WithFolds(nextFolds)
	}
	if undo.Key(s.undo.At(true, 0)) != before {
		t.Fatal("reopened page aliases stored inverse snapshot")
	}
}

func TestUndoFavoritePreparationFailureAndPairedColdSnapshotInstall(t *testing.T) {
	t.Run("preparation-failed", func(t *testing.T) {
		a, s, _, wait, _ := makeLinkedUndo(t, "favorite")
		if err := a.checkpoint(true); err != nil {
			t.Fatal(err)
		}
		before := undo.SaveEntries(s.undo.Entries(false))
		stars := cmdkernel.Key(a.prefs.Stars)
		if err := os.Chmod(workspacePath(), 0500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(workspacePath(), 0700) })
		result := wait(a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`)))
		if result.Status != "failed" || len(presentationFacts(result, "undo.applied")) != 0 || !reflect.DeepEqual(before, undo.SaveEntries(s.undo.Entries(false))) || cmdkernel.Key(a.prefs.Stars) != stars || s.undoRun.progress.Busy() {
			t.Fatal("failed pair preparation changed state", result.Status, result.Error)
		}
	})
	t.Run("cold-between-writes", func(t *testing.T) {
		a, s, p, _, _ := makeLinkedUndo(t, "favorite")
		p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted preserved paired snapshot"))
		intent, err := a.resolveUndoReplay(false, undo.Request{})
		if err != nil {
			t.Fatal(err)
		}
		stored := a.prefs
		stored.Stars = map[string][]bookmark.Bookmark{s.repo.Identity(): {}}
		// Simulate a process loss exactly after the real settings write and before
		// the owner model/normal workspace publication, without executing a command.
		if err = a.persistUndoFavorite(cmdexec.New(cmdexec.Result{}, nil, intent), stored); err != nil {
			t.Fatal(err)
		}
		a.resume.store.Close()
		b := &App{}
		b.load()
		b.loadWorkspace()
		defer b.resume.store.Close()
		if b.resume.blocked || len(b.prefs.OpenSessions) != 1 {
			t.Fatal("paired recovery failed", b.error)
		}
		saved := b.prefs.OpenSessions[0]
		if len(b.prefs.Stars[s.repo.Identity()]) != 0 || len(saved.Undo) != 0 || len(saved.Redo) != 1 || saved.Redo[0].Latest != nil || saved.Pages[0].Inputs.Text != p.timeline.Draft().Text() || b.commands.Count() != 0 || b.openJob.Busy {
			t.Fatal("paired installer lost payload/draft or replayed action")
		}
		if b.resume.store.HasPairedSnapshot() {
			t.Fatal("durable recovery did not release pair")
		}
	})
}

func TestPairedSnapshotUnsupportedWorkspaceCannotReplaceValidCheckpoint(t *testing.T) {
	a, _, _, _, _ := makeLinkedUndo(t, "favorite")
	before, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	settings, err := os.ReadFile(prefPath())
	if err != nil {
		t.Fatal(err)
	}
	if err = a.resume.store.PreparePairedSnapshot(before, []byte(`{"Version":99}`), []byte("before"), settings); err != nil {
		t.Fatal(err)
	}
	a.resume.store.Close()
	b := &App{}
	b.load()
	b.loadWorkspace()
	defer b.resume.store.Close()
	disk, err := os.ReadFile(filepath.Join(workspacePath(), "session.json"))
	if !b.resume.blocked || err != nil || !reflect.DeepEqual(before, disk) || !b.resume.store.HasPairedSnapshot() {
		t.Fatal("invalid candidate overwrote prior valid snapshot or discarded recovery evidence", err)
	}
}

func TestUndoLateReadCannotModifyReplacementWithSameStableIDs(t *testing.T) {
	for _, replace := range []string{"page", "session"} {
		t.Run(replace, func(t *testing.T) {
			a, s, p, _, _ := makeLinkedUndo(t, "filter")
			original := undo.SaveEntries(s.undo.Entries(false))
			before := currentFilter(s, p)
			q := fileSelectionQueue(a)
			result := a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`))
			if result.Status != "accepted" {
				t.Fatal(result.Status, result.Error)
			}
			late := receiveProfileCallback(t, q)
			replacement := newPage(s.repo, "replacement", "history")
			replacement.installPageState(replacement.WithID(p.ID()))
			replacement.timeline = replacement.timeline.WithDraft(replacement.timeline.Draft().WithText("replacement unpublished input"))
			if replace == "page" {
				s.pages.Replace(0, replacement)
			} else {
				next := *s
				next.pages = workspacenav.Of(replacement)
				a.sessions = workspacenav.Of(&next)
			}
			late()
			result, _ = a.UICommandResult(result.RequestID)
			if result.Status != "canceled" || len(presentationFacts(result, "undo.applied")) != 0 || !reflect.DeepEqual(original, undo.SaveEntries(s.undo.Entries(false))) || !history.SameFilter(before, currentFilter(s, p)) || replacement.timeline.Draft().Text() != "replacement unpublished input" || s.undoRun.progress.Busy() || s.undoRun.current != nil {
				t.Fatal("late inverse modified replaced owner or stack", result.Status, result.Error)
			}
		})
	}
}
