package app

import (
	"reflect"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
)

func TestPageIsolationNavigationKeepsOrdinaryHistoryOutsideMainSlot(t *testing.T) {
	a, p, wait := readingFixture(t)
	s := a.current()
	other := newPage(p.repo, "related history", "history")
	other.timeline = other.timeline.WithDraft(other.timeline.Draft().WithText("unsubmitted other draft"))
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted main draft"))
	s.pages.Append(other)
	s.navigation = navigation{visits: []visit{currentVisit(other), currentVisit(p)}, index: 1}
	before := captureInputs(p)
	readRun(t, a, wait, "navigation.back", cmdexec.Args{})
	if s.current() != other || s.pages.At(0) != p || s.pages.Len() != 2 || s.pages.At(1) != other {
		t.Fatal("ordinary history visit overwrote primary slot or duplicated page")
	}
	readRun(t, a, wait, "navigation.forward", cmdexec.Args{})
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
	s.navigation = navigation{visits: []visit{{page: p, saved: &v}, currentVisit(p)}, index: 1}
	readRun(t, a, wait, "navigation.back", cmdexec.Args{})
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
	old.saved = &saved
	readRun(t, a, wait, "history.search", cmdexec.Args{Page: p.id, Query: cmdexec.Text("First"), Kind: "message"})
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted newer draft"))
	before := capturePage(p)
	s.navigation = navigation{visits: []visit{old, currentVisit(p)}, index: 1}
	readRun(t, a, wait, "navigation.back", cmdexec.Args{})
	opened := s.current()
	if opened == p || s.pages.Len() != 2 || s.pages.At(0) != p || opened.timeline.Query().Text != old.query.Text {
		t.Fatal("different query overwrote existing page")
	}
	if !reflect.DeepEqual(before, capturePage(p)) {
		t.Fatal("navigation changed original live page")
	}
	readRun(t, a, wait, "navigation.forward", cmdexec.Args{})
	if s.current() != p || p.timeline.Draft().Text() != "unsubmitted newer draft" {
		t.Fatal("forward lost original page or draft")
	}
	readRun(t, a, wait, "navigation.back", cmdexec.Args{})
	if s.current() != opened || s.pages.Len() != 2 {
		t.Fatal("revisiting context duplicated page")
	}
}

func TestPageIsolationScopeUndoSurvivesCloseAndRestore(t *testing.T) {
	a, mainPage, wait, _, topic := referenceFixture(t)
	s := a.current()
	other := newPage(mainPage.repo, "independent scope", "history")
	s.pages.Append(other)
	readRun(t, a, wait, "history.search", cmdexec.Args{Page: other.id, Query: cmdexec.Text(""), Kind: "message"})
	readRun(t, a, wait, "history.scope", cmdexec.Args{Page: other.id, Mode: "only", Target: topic})
	readRun(t, a, wait, "page.activate", cmdexec.Args{Page: other.id})
	other.timeline = other.timeline.WithDraft(other.timeline.Draft().WithText("draft before close"))
	id := other.id
	readRun(t, a, wait, "page.close", cmdexec.Args{Page: id})
	readRun(t, a, wait, "history.undo", cmdexec.Args{})
	reopened := s.current()
	if reopened == other || reopened.id != id || !reopened.timeline.Included()[topic] || reopened.timeline.Draft().Text() != "draft before close" {
		t.Fatal("close undo did not restore independent context")
	}
	readRun(t, a, wait, "history.undo", cmdexec.Args{})
	if reopened.timeline.ReferenceMode() != "all" || len(reopened.timeline.Included()) != 0 || reopened.timeline.Draft().Text() != "draft before close" {
		t.Fatal("earlier scope undo rejected legal page restoration or changed draft")
	}
	if s.pages.At(0) != mainPage {
		t.Fatal("ordinary restored history replaced main slot")
	}
}
