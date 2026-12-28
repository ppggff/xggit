package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"xggit/internal/bookmark"
	"xggit/internal/feature/search"
	undostack "xggit/internal/feature/undo"
	"xggit/internal/feature/workspace"
	"xggit/internal/gitread"
	"xggit/internal/stdreader"

	"github.com/egoist/mygo/ui/editor"
)

func TestWorkspaceAppliedQueryAndDraftAreIndependent(t *testing.T) {
	_, _, p := operationFixture(t)
	p.timeline = p.timeline.WithQuery(gitread.Query{Text: "A", Kind: "提交", Filters: []gitread.HistoryFilter{{Path: "applied"}}})
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("B").WithFilter(gitread.HistoryFilter{Since: "2026-01-01"}))
	v := capturePage(p)
	if v.Query.Text != "A" || v.Query.Filters[0].Path != "applied" || v.Inputs.Text != "B" {
		t.Fatal(v)
	}
	restored := newPage(p.repo, p.Title(), p.Kind())
	applyPageInputs(restored, v)
	if restored.timeline.Query().Text != "A" || restored.timeline.Draft().Text() != "B" || restored.timeline.Draft().Filter().Since == "" {
		t.Fatal("draft submitted or missing")
	}
	restored.timeline = restored.timeline.WithDraft(restored.timeline.Draft().WithText("B2"))
	restored.files = restored.files.WithOptions(restored.files.Options().WithFilter("new path"))
	applyRestoredPageInputs(restored, v)
	if restored.timeline.Draft().Text() != "B2" || restored.files.Options().Filter() != "new path" || restored.timeline.Query().Text != "A" {
		t.Fatal("late load replaced user input")
	}
}
func TestWorkspaceMigratesOnlyAfterDurableCheckpoint(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.prefs.OpenSessions = []savedSession{{Path: "legacy"}}
	a.prefs.ActiveRepo = "legacy"
	a.loadWorkspace()
	defer a.resume.store.Close()
	a.save()
	var v prefs
	data, _ := os.ReadFile(prefPath())
	json.Unmarshal(data, &v)
	if len(v.OpenSessions) != 1 {
		t.Fatal("legacy lost before checkpoint")
	}
	if err := a.checkpoint(true); err != nil {
		t.Fatal(err)
	}
	a.save()
	data, _ = os.ReadFile(prefPath())
	json.Unmarshal(data, &v)
	if len(v.OpenSessions) != 0 {
		t.Fatal("sessions still mixed into preferences")
	}
}
func TestWorkspacePendingPanelsAndUndoSurviveRoundTrip(t *testing.T) {
	a, s, p := operationFixture(t)
	a.loadWorkspace()
	defer a.resume.store.Close()
	a.startup = a.startup.WithActive("target")
	toggleFavoriteForTest(t, a, s, bookmark.Bookmark{Kind: "branch", Target: "main"})
	a.resume.panels = &savedPanels{Settings: true, AutoLimitText: "pending draft", savedNavigator: savedNavigator{NavigatorQuery: "keep me"}}
	s.navigation = pushVisit(s.navigation, currentVisit(p))
	data, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var v workspaceState
	json.Unmarshal(data, &v)
	if !v.Panels.Settings || v.Panels.AutoLimitText != "pending draft" || v.ActiveRepo != "target" {
		t.Fatal(v.Panels)
	}
	s.undo = undoHistory{}
	s.undo = undostack.FromStacks[undoCommand](loadUndo(v.Sessions[0].Undo), s.undo.Entries(true))
	if _, reason := a.undoReady(s, false); reason != "" {
		t.Fatal(reason)
	}
	if r := a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`)); r.Status != "completed" {
		t.Fatal(r)
	}
	if len(a.prefs.Stars[s.repo.Common]) != 0 {
		t.Fatal("restored typed undo failed")
	}
	restoreTrail(s, v.Sessions[0].Trail)
	if s.navigation.Len() != 1 {
		t.Fatal("trail lost")
	}
}
func TestWorkspaceUnknownVersionIsPreserved(t *testing.T) {
	a, _, _ := operationFixture(t)
	dir := workspacePath()
	os.MkdirAll(dir, 0700)
	file := filepath.Join(dir, "session.json")
	original := []byte(`{"Version":999}`)
	os.WriteFile(file, original, 0600)
	a.loadWorkspace()
	defer a.resume.store.Close()
	if !a.resume.blocked {
		t.Fatal("unknown version accepted")
	}
	if err := a.checkpoint(true); err == nil {
		t.Fatal("overwrote unsupported state")
	}
	data, _ := os.ReadFile(file)
	if string(data) != string(original) {
		t.Fatal(string(data))
	}
}
func TestReadingStateRoundTrip(t *testing.T) {
	code := &stdreader.State{State: editor.State{Buffer: editor.NewBuffer("one\ntwo\nthree\n")}}
	state := code.SnapshotReading()
	state.Selections = []editor.Selection{{Anchor: 1, Head: 6}}
	state.X = 5
	state.Y = 20
	state.AnchorLine = 1
	state.AnchorOffset = 2
	state.FindOpen = true
	state.Find = "two"
	code.RestoreReading(state)
	got := code.SnapshotReading()
	if !reflect.DeepEqual(got.Selections, state.Selections) || got.X != 5 || got.AnchorLine != 1 || got.Find != "two" {
		t.Fatal(got)
	}
	diff := &stdreader.DiffState{DiffState: editor.DiffState{Old: editor.NewBuffer("a\nb\n"), New: editor.NewBuffer("a\nc\n")}}
	v := diff.SnapshotReading()
	v.OldActive = true
	v.Y = 30
	v.Sides[1] = state
	diff.RestoreReading(v)
	back := diff.SnapshotReading()
	if !back.OldActive || back.Y != 30 || back.Sides[1].Find != "two" {
		t.Fatal(back)
	}
}

func TestCheckpointDuringRestoreKeepsLatestDraftAndPendingFocus(t *testing.T) {
	a, _, p := operationFixture(t)
	a.loadWorkspace()
	defer a.resume.store.Close()
	p.timeline = p.timeline.WithQuery(gitread.Query{Text: "applied", Kind: "提交"})
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("original draft"))
	v := capturePage(p)
	applyPageInputs(p, v)
	p.primary = p.primary.Begin(primaryTarget{saved: &v, unverified: true}, p.primaryJob.Seq)
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("new draft while loading"))
	a.resume.input = workspace.NewInputs(a.resume.input.Positions(), "", a.resume.input.Pending(), "page/"+p.ID()+"/code")
	data, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var state workspaceState
	json.Unmarshal(data, &state)
	if state.Sessions[0].Pages[0].Inputs.Text != "new draft while loading" || state.Focus != a.resume.input.Restoring() {
		t.Fatal(string(data))
	}
}

func TestHistoryRestoreRefreshesRootTipsButKeepsRevisionScope(t *testing.T) {
	_, s, p := operationFixture(t)
	s.refs = []gitread.Ref{{Kind: "branch", Name: "refs/heads/main", OID: "new-tip"}}
	saved := savedPage{Query: gitread.Query{Tips: []string{"old-tip"}, Text: "applied"}}
	q := restoreHistoryQuery(s, p, saved, 200)
	if len(q.Tips) != 1 || q.Tips[0] != "new-tip" || q.Text != "applied" {
		t.Fatal(q)
	}
	p.installPageState(p.WithKind("revision"))
	p.timeline = p.timeline.WithReferenceMode("fixed")
	q = restoreHistoryQuery(s, p, saved, 200)
	if q.Tips[0] != "old-tip" {
		t.Fatal(q)
	}
}

func TestClearedCodeSearchDoesNotExecuteUnsubmittedDraftOnRestore(t *testing.T) {
	_, _, p := operationFixture(t)
	p.installPageState(p.WithKind("search"))
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("not submitted"))
	v := capturePage(p)
	if v.savedSearch.ShouldRestore(v.Inputs != nil) {
		t.Fatal("empty/cleared result would execute draft")
	}
	showMatches(p, search.Query{Text: "applied with zero matches"})
	v = capturePage(p)
	if !v.savedSearch.ShouldRestore(v.Inputs != nil) || v.AppliedSearch != p.search.Query().Text {
		t.Fatal("applied empty results lost")
	}
}

func TestLegacyLazySearchKeepsAppliedQueryWhenAddingDraftState(t *testing.T) {
	_, _, p := operationFixture(t)
	p.installPageState(p.WithKind("search"))
	v := savedPage{Kind: "search", SearchText: "legacy applied", SearchKind: "版本代码"}
	applyPageInputs(p, v)
	p.awaitRestore(&v)
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("new unsubmitted draft"))
	snapshot := pageSnapshot(p)
	if snapshot.AppliedSearch != "legacy applied" || snapshot.Inputs.Text != "new unsubmitted draft" || !snapshot.savedSearch.ShouldRestore(snapshot.Inputs != nil) {
		t.Fatal(snapshot)
	}
}

func workspacePath() string { return workspace.Directory(prefPath()) }
