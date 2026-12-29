package app

import (
	"reflect"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/workspacenav"
)

func TestPageIsolationSidebarBackgroundQueryAndDurableState(t *testing.T) {
	a, p, _ := readingFixture(t)
	s := a.current()
	other := newPage(p.repo, "other", "history")
	s.pages.Append(other)
	p.sidebar = p.sidebar.WithFilter("foreground draft")
	p.sidebar = p.sidebar.WithCollapsed(map[string]bool{"BRANCHES": true})
	before := capturePageSidebar(p)
	preferenceRun(t, a, "sidebar.configure", preferenceExample{Page: other.ID(), Query: cmdexec.Text("background draft"), Sort: "folders-recent", Mode: "hidden"})
	if s.current() != p || !reflect.DeepEqual(before, capturePageSidebar(p)) {
		t.Fatal("background configuration altered foreground")
	}
	state := a.UIState()
	if state.Repositories[0].Pages[0].Sidebar.Filter != "foreground draft" || state.Repositories[0].Pages[1].Sidebar.Filter != "background draft" {
		t.Fatal("query used current sidebar for both pages")
	}
	other.sidebar = other.sidebar.WithCollapsed(map[string]bool{"TAGS": true})
	other.sidebar = other.sidebar.WithFilterCollapsed(map[string]bool{"filtered": true})
	other.sidebar = other.sidebar.WithCursor("retained cursor")
	saved := checkpoints.page.Decoded(checkpoints.page.Encoded(capturePage(other)))
	restored := newPage(p.repo, "restored", "history")
	applyPageInputs(restored, saved)
	if !reflect.DeepEqual(capturePageSidebar(other), capturePageSidebar(restored)) {
		t.Fatal("sidebar durable roundtrip lost page state")
	}
	restored.sidebar = restored.sidebar.WithClosed("TAGS", false)
	if !other.sidebar.Collapsed()["TAGS"] || !saved.Sidebar.Collapsed["TAGS"] {
		t.Fatal("restored sidebar aliases live or saved maps")
	}
	s.pages.SelectAt(1)
	s.pages.SelectAt(0)
	if !reflect.DeepEqual(before, capturePageSidebar(p)) {
		t.Fatal("tab roundtrip lost sidebar")
	}
}

func TestPageIsolationReferenceJobsStayBoundToPages(t *testing.T) {
	a, p, _ := readingFixture(t)
	s := a.current()
	other := newPage(p.repo, "other", "history")
	s.pages.Append(other)
	seen := map[*page]bool{}
	for _, ref := range a.commandJobRefs() {
		if ref.name == "references" {
			if ref.page == nil || ref.job != &ref.page.referenceJob {
				t.Fatal("reference job is not page owned")
			}
			seen[ref.page] = true
		}
	}
	if !seen[p] || !seen[other] {
		t.Fatal("background reference job missing from cancellation registry")
	}
	stopped := false
	other.referenceJob.Cancel = func() { stopped = true }
	preferenceRun(t, a, "page.close", preferenceExample{Page: other.ID()})
	if !stopped || s.current() != p {
		t.Fatal("close did not retire only target page reference job")
	}
	s.pages = workspacenav.Tabs[*page]{}
	_ = a.commandJobRefs()
	_ = a.UIState()
	s.stop()
}

func TestPageIsolationBackgroundSidebarExpansionAndFocusRejection(t *testing.T) {
	a := sidebarFixture(t)
	s := a.current()
	p := s.current()
	other := newPage(p.repo, "background", "history")
	s.pages.Append(other)
	before := capturePageSidebar(p)
	token := a.pageSidebarState(s, other, s.referenceLookup()).Token
	result := a.ExecuteUICommand(exportRequest("tree.expand", treeExample{Page: other.ID(), Tree: "sidebar", Expanded: cmdexec.Bool(true), ProjectionToken: token}))
	if result.Status != "completed" || result.Target.Owner.PageID != other.ID() || s.current() != p || !reflect.DeepEqual(before, capturePageSidebar(p)) {
		t.Fatal("background expansion changed foreground", result.Status, result.Error)
	}
	if !sidebarAllExpandedForTest(a, s, other) {
		t.Fatal("background expansion not installed")
	}
	result = a.ExecuteUICommand(exportRequest("sidebar.navigate", sidebarInput{Page: other.ID(), Direction: "next"}))
	if result.Status != "rejected" || s.current() != p {
		t.Fatal("background keyboard action borrowed foreground")
	}
}
func sidebarAllExpandedForTest(a *App, s *session, p *page) bool {
	context := sidebarContext(s, p)
	rows, view := a.sidebarRowsSnapshot(&context)
	for _, row := range rows {
		if (row.Header || row.Folder) && view.Closed(row.Target) {
			return false
		}
	}
	return true
}
