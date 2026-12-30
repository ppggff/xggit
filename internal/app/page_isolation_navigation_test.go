package app

import (
	"reflect"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
)

// Returning to another commit on this tab must not install the file options
// from the day that commit was visited. Exercise both sides of a restart
// and read the next saved workspace, not just the immediately visible value.
func TestVisitsKeepPageChoicesAcrossRestart(t *testing.T) {
	dir := recordingRepository(t)
	for _, timing := range []string{"live", "before restart", "after restart"} {
		t.Run(timing, func(t *testing.T) {
			t.Setenv("XGGIT_STATE_DIR", t.TempDir())
			r := startBehaviorRun(t, newBehaviorRecorder(t, dir), dir)
			defer func() { r.stop() }()
			reopen := func() {
				t.Helper()
				r.stop()
				r = startBehaviorRun(t, newBehaviorRecorder(t, dir))
			}
			p := r.a.current().current()
			id, first, second := p.ID(), p.timeline.ID(2), p.timeline.ID(1)
			for _, commit := range []string{first, second} {
				r.visitCommand(t, "history.select", historyChoiceInput{Mode: "replace", Commits: []string{commit}, Cursor: commit})
			}
			if timing == "after restart" {
				reopen()
			}
			r.visitCommand(t, "files.sort", filesExample{Sort: "name-desc", FoldersFirst: cmdexec.Bool(true)})
			r.visitCommand(t, "files.layout", filesExample{Mode: "list"})
			r.visitCommand(t, "files.filter", filesExample{Query: cmdexec.Text("txt")})
			r.visitCommand(t, "sidebar.configure", preferenceExample{Mode: "references"})
			r.visitCommand(t, "layout.detail", panelExample{Expanded: cmdexec.Bool(true)})
			if timing == "before restart" {
				reopen()
			}
			check := func(step, commit string) {
				t.Helper()
				current := r.a.current().current()
				v := capturePage(current)
				query := r.a.UIState().Repositories[0].Pages[0].FilesView
				if v.PageID != id || v.Commit != commit || r.a.current().pages.Len() != 1 {
					t.Errorf("%s: page=%q want %q, commit=%q want %q, pages=%d", step, v.PageID, id, v.Commit, commit, r.a.current().pages.Len())
				}
				if query.Sort != "name-desc" || v.FileSort != query.Sort || !v.FilesFoldersFirst || !v.FlatFiles ||
					v.FileFilter != "txt" || current.sidebar.ModeID() != "references" || !v.DetailFocus {
					t.Errorf("%s: got %v, saved order %v layout %v, sidebar %s, focus %t", step, query, v.AppFilesOrder, v.AppFilesLayout, current.sidebar.ModeID(), v.DetailFocus)
				}
			}
			check("before", second)
			r.visitCommand(t, "navigation.back", cmdexec.Empty{})
			check("back", first)
			r.visitCommand(t, "navigation.forward", cmdexec.Empty{})
			check("forward", second)
			reopen()
			check("saved", second)
		})
	}
}

func TestPageIsolationNavigationKeepsOrdinaryHistoryOutsideMainSlot(t *testing.T) {
	a, p, wait := readingFixture(t)
	s := a.current()
	other := newPage(p.repo, "related history", "history")
	other.timeline = other.timeline.WithDraft(other.timeline.Draft().WithText("unsubmitted other draft"))
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted main draft"))
	s.pages.Append(other)
	s.navigation = trailFixture([]visit{currentVisit(other), currentVisit(p)}, 1)
	before := captureInputs(p)
	readRun(t, a, wait, "navigation.back", cmdexec.Empty{})
	if s.current() != other || s.pages.At(0) != p || s.pages.Len() != 2 || s.pages.At(1) != other {
		t.Fatal("ordinary history visit overwrote primary slot or duplicated page")
	}
	readRun(t, a, wait, "navigation.forward", cmdexec.Empty{})
	if s.current() != p || !reflect.DeepEqual(before, captureInputs(p)) || other.timeline.Draft().Text() != "unsubmitted other draft" {
		t.Fatal("shared navigation lost page inputs")
	}
}

func TestPageIsolationColdVisitPreservesLiveDraft(t *testing.T) {
	a, p, wait := readingFixture(t)
	s := a.current()
	v := capturePage(p)
	v.Inputs = nil
	v.Query.Text = ""
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted").WithFilter(gitread.HistoryFilter{Path: "draft/path", Since: "2026-01-01"}))
	before := captureInputs(p)
	s.navigation = trailFixture([]visit{{Page: p, Saved: &v}, currentVisit(p)}, 1)
	readRun(t, a, wait, "navigation.back", cmdexec.Empty{})
	if !reflect.DeepEqual(before, captureInputs(p)) {
		t.Fatal("cold visit replaced live draft")
	}
}

func TestPageIsolationRedoCloseProtectsNewDraft(t *testing.T) {
	_, p, _ := readingFixture(t)
	saved := capturePage(p)
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("new draft after reopening"))
	if sameClosedPage(capturePage(p), saved) {
		t.Fatal("redo close would discard a new draft")
	}
}

func TestPageIsolationNavigationDifferentQueryCreatesIndependentContext(t *testing.T) {
	a, p, wait := readingFixture(t)
	s := a.current()
	old := currentVisit(p)
	saved := capturePage(p)
	old.Saved = &saved
	readRun(t, a, wait, "history.search", historyMenuInput{Page: p.ID(), Query: cmdexec.Text("First"), Kind: "message"})
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted newer draft"))
	before := capturePage(p)
	s.navigation = trailFixture([]visit{old, currentVisit(p)}, 1)
	readRun(t, a, wait, "navigation.back", cmdexec.Empty{})
	opened := s.current()
	if opened == p || s.pages.Len() != 2 || s.pages.At(0) != p || opened.timeline.Query().Text != old.Query.Text {
		t.Fatal("different query overwrote existing page")
	}
	if !reflect.DeepEqual(before, capturePage(p)) {
		t.Fatal("navigation changed original live page")
	}
	readRun(t, a, wait, "navigation.forward", cmdexec.Empty{})
	if s.current() != p || p.timeline.Draft().Text() != "unsubmitted newer draft" {
		t.Fatal("forward lost original page or draft")
	}
	readRun(t, a, wait, "navigation.back", cmdexec.Empty{})
	if s.current() != opened || s.pages.Len() != 2 {
		t.Fatal("revisiting context duplicated page")
	}
}

func TestPageIsolationScopeUndoSurvivesCloseAndRestore(t *testing.T) {
	a, mainPage, wait, _, topic := referenceFixture(t)
	s := a.current()
	other := newPage(mainPage.repo, "independent scope", "history")
	s.pages.Append(other)
	readRun(t, a, wait, "history.search", historyMenuInput{Page: other.ID(), Query: cmdexec.Text(""), Kind: "message"})
	readRun(t, a, wait, "history.scope", historyMenuInput{Page: other.ID(), Mode: "only", Target: topic})
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: other.ID()})
	other.timeline = other.timeline.WithDraft(other.timeline.Draft().WithText("draft before close"))
	id := other.ID()
	readRun(t, a, wait, "page.close", cmdexec.Address{Page: id})
	readRun(t, a, wait, "history.undo", cmdexec.Empty{})
	reopened := s.current()
	if reopened == other || reopened.ID() != id || !reopened.timeline.Included()[topic] || reopened.timeline.Draft().Text() != "draft before close" {
		t.Fatal("close undo did not restore independent context")
	}
	readRun(t, a, wait, "history.undo", cmdexec.Empty{})
	if reopened.timeline.ReferenceMode() != "all" || len(reopened.timeline.Included()) != 0 || reopened.timeline.Draft().Text() != "draft before close" {
		t.Fatal("earlier scope undo rejected legal page restoration or changed draft")
	}
	if s.pages.At(0) != mainPage {
		t.Fatal("ordinary restored history replaced main slot")
	}
}
