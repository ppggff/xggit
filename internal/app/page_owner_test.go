package app

import (
	"testing"
	"xggit/internal/feature/sidebar"

	"xggit/internal/cmdkernel"
)

func TestSidebarCursorFollowsTheOpenedRow(t *testing.T) {
	a := sidebarFixture(t)
	s := a.current()
	rows := a.sideRows(s)
	last := len(rows) - 1
	for last > 0 && sidebar.RowKey(rows[last]) == "" {
		last--
	}
	if last < 1 {
		t.Fatal("too few rows", rows)
	}
	p := s.current()
	p.sidebarRows, p.sideReading = sidebar.RowList{}, p.sideReading.Showing(0)
	a.installSidebarCursor(s, sidebar.RowKey(rows[last]))
	if p.sideReading.Cursor() != last || p.sidebar.Cursor() != sidebar.RowKey(rows[last]) || p.sidebarRows.Len() != len(rows) {
		t.Fatal(p.sideReading.Cursor(), last, p.sidebar.Cursor())
	}
	a.installSidebarCursor(s, "no such row")
	if p.sideReading.Cursor() != last || p.sidebar.Cursor() != sidebar.RowKey(rows[last]) {
		t.Fatal("a row that is gone moved the cursor", p.sideReading.Cursor())
	}
}

func TestEveryPageHasAnIdentityOfItsOwnUntilItCloses(t *testing.T) {
	a := sidebarFixture(t)
	s := a.current()
	shown, kept := s.current(), newPage(s.current().repo, "Working", "working")
	if shown.commandIdentity() == 0 || shown.commandIdentity() != shown.commandIdentity() || shown.commandIdentity() == kept.commandIdentity() {
		t.Fatal(shown.commandInstance, kept.commandInstance)
	}
	if a.liveHistoryGuard(s, kept).SourceEpoch != 0 {
		t.Fatal("a page that no session holds is live")
	}
	s.workPages = map[string]*page{"other": newPage(s.current().repo, "Other", "working"), "kept": kept}
	if got := a.liveHistoryGuard(s, kept); got.PageIncarnation != kept.commandInstance || got.PageIncarnation == 0 || got.SourceEpoch != s.commandEpoch {
		t.Fatal("the working page of another worktree is not live", got)
	}
	if got := a.liveOpenPageGuard(s, kept); got.PageIncarnation != 0 || got.Owner != (cmdkernel.Owner{}) {
		t.Fatal("a page without a tab is open", got)
	}
}
