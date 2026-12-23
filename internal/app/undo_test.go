package app

import (
	"reflect"
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"
)

func TestFavoriteUndoRedoIndependentOfRecording(t *testing.T) {
	a, s, _ := operationFixture(t)
	ensureUndoStorage(t, a)
	a.actions.SetEnabled(false)
	x := Bookmark{Kind: "branch", Target: "x", Label: "x"}
	y := Bookmark{Kind: "branch", Target: "y", Label: "y"}
	toggleFavoriteForTest(t, a, s, x)
	toggleFavoriteForTest(t, a, s, y)
	toggleFavoriteForTest(t, a, s, x)
	if r := a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`)); r.Status != "completed" {
		t.Fatal(r)
	}
	if got := a.prefs.Stars[s.repo.Common]; !reflect.DeepEqual(got, []Bookmark{x, y}) {
		t.Fatal(got)
	}
	if r := a.ExecuteUICommand(a.pageCommandRequest("history.redo", `{}`)); r.Status != "completed" {
		t.Fatal(r)
	}
	if got := a.prefs.Stars[s.repo.Common]; !reflect.DeepEqual(got, []Bookmark{y}) {
		t.Fatal(got)
	}
	if r := a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`)); r.Status != "completed" {
		t.Fatal(r)
	}
	toggleFavoriteForTest(t, a, s, Bookmark{Kind: "tag", Target: "v1"})
	if len(s.undo.future) != 0 || len(a.actions.Snapshot()) != 0 {
		t.Fatal("redo branch or activity enabled unexpectedly")
	}
}
func TestUndoPreconditionsAndSessionIsolation(t *testing.T) {
	a, s, _ := operationFixture(t)
	b := Bookmark{Kind: "branch", Target: "main"}
	toggleFavoriteForTest(t, a, s, b)
	a.prefs.Stars[s.repo.Common] = nil
	if _, reason := a.undoReady(s, false); reason == "" {
		t.Fatal("stale favorite allowed")
	}
	other := &session{repo: s.repo}
	if other.current() == nil {
		other.pages = workspacenav.Of(newPage(other.repo, "history", "history"))
	}
	if _, reason := a.undoReady(other, false); reason == "" {
		t.Fatal("other session inherited stack")
	}
	for i := 0; i < undoCapacity+20; i++ {
		s.pushUndo(undoCommand{kind: "favorite"})
	}
	if len(s.undo.past) != undoCapacity {
		t.Fatal(len(s.undo.past))
	}
}
func TestAppliedFilterBaselineAndDraftProtection(t *testing.T) {
	a, s, p := operationFixture(t)
	initial := currentFilter(s, p)
	applied := installedFilterState(initial.Query, initial)
	p.appliedFilter = &applied
	p.historyFilters = []gitread.HistoryFilter{{Path: "src"}}
	s.current().hidden = map[string]bool{"main": true}
	requested := currentFilter(s, p)
	before := *p.appliedFilter
	next := installedFilterState(requested.Query, requested)
	p.appliedFilter = &next
	s.pushUndo(undoCommand{kind: "filter", pageID: p.id, worktree: p.repo.Path, before: before, after: next})
	p.query = requested.Query
	if len(s.undo.past) != 1 {
		t.Fatal(s.undo)
	}
	if _, reason := a.undoReady(s, false); reason != "" {
		t.Fatal(reason)
	}
	p.queryText = "unsubmitted"
	if _, reason := a.undoReady(s, false); reason == "" {
		t.Fatal("draft would be overwritten")
	}
	p.queryText = ""
	installFilter(s, p, initial)
	if len(p.historyFilters) != 0 || len(s.current().hidden) != 0 {
		t.Fatal("filter install failed")
	}
	// Snapshot must own its maps and filters.
	s.current().hidden["later"] = true
	if requested.Hidden["later"] {
		t.Fatal("snapshot aliased live state")
	}
}
func TestClosePageUndoDescriptorIsIndependent(t *testing.T) {
	a, s, _ := operationFixture(t)
	p := newPage(s.repo, "file", "file")
	p.folds = map[string]bool{"a": true}
	s.pages.Append(p)
	s.pages.SelectAt(1)
	closePageForTest(t, a, s)
	if s.pages.Len() != 1 || len(s.undo.past) != 1 {
		t.Fatal(s.undo)
	}
	cmd := s.undo.past[0]
	p.folds["later"] = true
	if cmd.closed.Folds["later"] {
		t.Fatal("closed descriptor aliased live page")
	}
	reopened := newPage(s.repo, p.title, p.kind)
	reopened.id = p.id
	reopened.awaitRestore(cmd.closed)
	s.pages.Append(reopened)
	s.pages.SelectAt(1)
	s.undo.future = s.undo.past
	s.undo.past = nil
	if _, reason := a.undoReady(s, true); reason != "" {
		t.Fatal(reason)
	}
	changed := *cmd.closed
	changed.Commit = "different"
	reopened.awaitRestore(&changed)
	if _, reason := a.undoReady(s, true); reason == "" {
		t.Fatal("modified page could be closed")
	}
}

func TestFilterBaselineUsesIntentReferencesNotStalePage(t *testing.T) {
	a, s, p := operationFixture(t)
	initial := currentFilter(s, p)
	p.appliedFilter = &initial
	s.current().hidden = map[string]bool{"other-action": true}
	execution := &uiCommandExecution{filterReferences: captureFilterReferences(s.current())}
	s.current().hidden["this-action"] = true
	baseline := filterBaseline(p, execution)
	if !baseline.Hidden["other-action"] || baseline.Hidden["this-action"] {
		t.Fatal(baseline)
	}
	a.actions.SetEnabled(false)
	execution.filterReferences = captureFilterReferences(s.current())
	delete(s.current().hidden, "other-action")
	baseline = filterBaseline(p, execution)
	if !baseline.Hidden["other-action"] {
		t.Fatal("disabled recording lost invocation's detached baseline")
	}

}
func TestUndoRefusesChangedRevisionScope(t *testing.T) {
	a, s, p := operationFixture(t)
	p.kind = "revision"
	p.query.Tips = []string{"original"}
	state := currentFilter(s, p)
	s.pushUndo(undoCommand{kind: "filter", pageID: p.id, worktree: p.repo.Path, before: state, after: state})
	p.query.Tips = []string{"another-commit"}
	if _, reason := a.undoReady(s, false); reason == "" {
		t.Fatal("undo accepted a different revision scope")
	}
}
