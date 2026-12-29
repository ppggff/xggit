package app

import (
	"reflect"
	"testing"
	"xggit/internal/bookmark"
	"xggit/internal/feature/history"
	undostack "xggit/internal/feature/undo"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"
)

func TestFavoriteUndoRedoIndependentOfRecording(t *testing.T) {
	a, s, _ := operationFixture(t)
	ensureUndoStorage(t, a)
	a.actions.SetEnabled(false)
	x := bookmark.Bookmark{Kind: "branch", Target: "x", Label: "x"}
	y := bookmark.Bookmark{Kind: "branch", Target: "y", Label: "y"}
	toggleFavoriteForTest(t, a, s, x)
	toggleFavoriteForTest(t, a, s, y)
	toggleFavoriteForTest(t, a, s, x)
	if r := a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`)); r.Status != "completed" {
		t.Fatal(r)
	}
	if got := a.prefs.Stars[s.repo.Common]; !reflect.DeepEqual(got, []bookmark.Bookmark{x, y}) {
		t.Fatal(got)
	}
	if r := a.ExecuteUICommand(a.pageCommandRequest("history.redo", `{}`)); r.Status != "completed" {
		t.Fatal(r)
	}
	if got := a.prefs.Stars[s.repo.Common]; !reflect.DeepEqual(got, []bookmark.Bookmark{y}) {
		t.Fatal(got)
	}
	if r := a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`)); r.Status != "completed" {
		t.Fatal(r)
	}
	toggleFavoriteForTest(t, a, s, bookmark.Bookmark{Kind: "tag", Target: "v1"})
	if s.undo.Len(true) != 0 || len(a.actions.Snapshot()) != 0 {
		t.Fatal("redo branch or activity enabled unexpectedly")
	}
}
func TestUndoPreconditionsAndSessionIsolation(t *testing.T) {
	a, s, _ := operationFixture(t)
	b := bookmark.Bookmark{Kind: "branch", Target: "main"}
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
		s.pushUndo(undoCommand{Stored: savedUndo{Kind: "favorite"}})
	}
	if s.undo.Len(false) != undoCapacity {
		t.Fatal(s.undo.Len(false))
	}
}
func TestAppliedFilterBaselineAndDraftProtection(t *testing.T) {
	a, s, p := operationFixture(t)
	initial := currentFilter(s, p)
	applied := history.InstalledFilter(initial.Query, initial)
	p.timeline = p.timeline.WithAppliedFilter(&applied)
	{
		nextQuery := p.timeline.Query()
		nextQuery.Filters = []gitread.HistoryFilter{{Path: "src"}}
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	s.current().timeline = s.current().timeline.WithHidden(map[string]bool{"main": true})
	requested := currentFilter(s, p)
	before := *p.timeline.AppliedFilter()
	next := history.InstalledFilter(requested.Query, requested)
	p.timeline = p.timeline.WithAppliedFilter(&next)
	s.pushUndo(undoCommand{Stored: savedUndo{Kind: "filter", PageID: p.ID(), Worktree: p.repo.Path, Before: before, After: next}})
	p.timeline = p.timeline.WithQuery(requested.Query)
	if s.undo.Len(false) != 1 {
		t.Fatal(s.undo)
	}
	if _, reason := a.undoReady(s, false); reason != "" {
		t.Fatal(reason)
	}
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted"))
	if _, reason := a.undoReady(s, false); reason != "" {
		t.Fatal("unsubmitted text blocked undo", reason)
	}
	{
		nextQuery := p.timeline.Query()
		nextQuery.Path = "elsewhere"
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	if _, reason := a.undoReady(s, false); reason == "" {
		t.Fatal("changed conditions would be overwritten")
	}
	{
		nextQuery := p.timeline.Query()
		nextQuery.Path = ""
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	p.timeline = history.Inverse{}.Install(p.timeline, initial)
	if p.timeline.Draft().Text() != "unsubmitted" || len(p.timeline.Query().Filters) != 0 || len(s.current().timeline.Hidden()) != 0 {
		t.Fatal("filter install failed")
	}
	// Snapshot must own its maps and filters.
	{
		nextHidden := s.current().timeline.Hidden()
		nextHidden["later"] = true
		s.current().timeline = s.current().timeline.WithHidden(nextHidden)
	}
	if requested.Hidden["later"] {
		t.Fatal("snapshot aliased live state")
	}
}
func TestClosePageUndoDescriptorIsIndependent(t *testing.T) {
	a, s, _ := operationFixture(t)
	p := newPage(s.repo, "file", "file")
	p.timeline = p.timeline.WithFolds(map[string]bool{"a": true})
	s.pages.Append(p)
	s.pages.SelectAt(1)
	closePageForTest(t, a, s)
	if s.pages.Len() != 1 || s.undo.Len(false) != 1 {
		t.Fatal(s.undo)
	}
	cmd := s.undo.At(false, 0)
	{
		nextFolds := p.timeline.Folds()
		nextFolds["later"] = true
		p.timeline = p.timeline.WithFolds(nextFolds)
	}
	if cmd.Closed.Folds["later"] {
		t.Fatal("closed descriptor aliased live page")
	}
	reopened := newPage(s.repo, p.Title(), p.Kind())
	reopened.installPageState(reopened.WithID(p.ID()))
	reopened.awaitRestore(cmd.Closed)
	s.pages.Append(reopened)
	s.pages.SelectAt(1)
	s.undo = undostack.FromStacks[undoCommand](nil, s.undo.Entries(false))
	if _, reason := a.undoReady(s, true); reason != "" {
		t.Fatal(reason)
	}
	changed := *cmd.Closed
	changed.Commit = "different"
	reopened.awaitRestore(&changed)
	if _, reason := a.undoReady(s, true); reason == "" {
		t.Fatal("modified page could be closed")
	}
}

func TestUndoRefusesChangedRevisionScope(t *testing.T) {
	a, s, p := operationFixture(t)
	p.State, p.timeline = p.WithKind("revision"), p.timeline.WithReferenceMode("")
	{
		nextQuery := p.timeline.Query()
		nextQuery.Tips = []string{"original"}
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	state := currentFilter(s, p)
	s.pushUndo(undoCommand{Stored: savedUndo{Kind: "filter", PageID: p.ID(), Worktree: p.repo.Path, Before: state, After: state}})
	{
		nextQuery := p.timeline.Query()
		nextQuery.Tips = []string{"another-commit"}
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	if _, reason := a.undoReady(s, false); reason == "" {
		t.Fatal("undo accepted a different revision scope")
	}
}
