package app

import (
	"fmt"
	"os/exec"
	"reflect"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/stdwidgets"
)

func TestNavigationRetiresLargeLocalWindowsOnlyAcrossQueries(t *testing.T) {
	a, s, p := selectionFixture(t, 2100, 40)
	p.State, p.timeline = p.WithCommit(p.timeline.Commits()[7]), p.timeline.WithRow(7)
	p.timeline = p.timeline.Adding(p.CommitID())
	p.restoreHistoryPosition(stdwidgets.ListPosition{Row: 5, Offset: 3})
	n := &s.navigation
	*n = pushVisit(*n, currentVisit(p))
	first := n.At(0).Saved
	before := captureTrail(s)
	p.timeline = p.timeline.WithCommits(append([]gitread.Commit(nil), p.timeline.Commits()[:2001]...))
	*n = releaseSupersededWindows(*n, p)
	if n.At(0).Commits.Len() != 2100 {
		t.Fatal("a new window in the same query must keep warm navigation")
	}
	{
		nextQuery := p.timeline.Query()
		nextQuery.Text = "new scope"
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	local := p.repo
	remote := *local
	remote.Endpoint.Host = "example.invalid"
	p.repo = &remote
	original := n.At(0)
	away, remoteSaved := original, *first
	remoteSaved.Path = remote.Location()
	away.Saved = &remoteSaved
	*n = n.Replaced(0, away)
	*n = releaseSupersededWindows(*n, p)
	p.repo = local
	returned := n.At(0)
	returned.Saved = first
	*n = n.Replaced(0, returned)
	if !n.At(0).Commits.Loaded() {
		t.Fatal("remote history was evicted")
	}
	p.timeline = p.timeline.WithCommits(nil)
	*n = shareWindow(*n, currentVisit(p))
	old := n.At(0)
	if old.Commits.Loaded() || !old.NeedsRestore || old.Saved != first || old.Commit.OID != p.CommitID() || old.Commit.Message != "" {
		t.Fatal("old query did not retain only its restore state")
	}
	if !reflect.DeepEqual(before, captureTrail(s)) || old.Saved.TopCommit != p.timeline.VisibleID(5) || old.Cursor != p.CommitID() {
		t.Fatal("eviction changed saved navigation or its viewport")
	}
	if a.current() != s || n.Index() != 0 || n.Len() != 1 {
		t.Fatal("eviction moved the current page or navigation cursor")
	}
}

func TestNavigationLargeQueryBackForwardRestoresReading(t *testing.T) {
	a, _, wait := readingFixture(t)
	dir := t.TempDir()
	git := func(input string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Stdin = strings.NewReader(input)
		if data, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, data)
		}
	}
	git("", "init", "-qb", "main")
	var stream strings.Builder
	for i := 1; i <= 2100; i++ {
		fmt.Fprintf(&stream, "commit refs/heads/main\ncommitter QA <qa@example.invalid> %d +0000\ndata 9\nline %04d\n", 1700000000+i, i)
		for _, name := range []string{"a.txt", "b.txt"} {
			fmt.Fprintf(&stream, "M 100644 inline %s\ndata 4\n%04d\n", name, i)
		}
		stream.WriteByte('\n')
	}
	git(stream.String(), "fast-import", "--quiet")
	readRun(t, a, wait, "repo.open", sourceExample{Path: dir})
	s := a.current()
	t.Cleanup(s.stop)
	p := s.current()
	if p.timeline.Len() != 2100 {
		t.Fatal("unexpected initial history", p.timeline.Len())
	}
	id := p.timeline.ID(10)
	readRun(t, a, wait, "history.select", historyChoiceInput{Mode: "replace", Commits: []string{id}, Cursor: id})
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "b.txt"})
	p.restoreHistoryPosition(stdwidgets.ListPosition{Row: 6, Offset: 3})
	a.reconcileNavigationPage(p)
	n := &s.navigation
	start := n.Index()
	top := p.timeline.ID(6)
	readRun(t, a, wait, "history.search", historyMenuInput{Kind: "message", Query: cmdexec.Text("line 0001")})
	if n.Index() != start+1 || n.At(start).Commits.Loaded() || !n.At(start).NeedsRestore {
		t.Fatalf("query retained old history: %d -> %d, rows=%d", start, n.Index(), n.At(start).Commits.Len())
	}
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsent"))
	count := n.Len()
	readRun(t, a, wait, "navigation.back", cmdexec.Empty{})
	back := s.current()
	saved := capturePage(back)
	if back == p || back.timeline.Len() != 2100 || back.CommitID() != id || historyGraphCursor(back) != id || !back.timeline.Selected().Has(id) ||
		back.CurrentPath() != "b.txt" || saved.TopCommit != top || saved.Reading.History.Offset != 3 {
		t.Fatalf("restored rows=%d commit=%s cursor=%s file=%s anchor=%s offset=%v", back.timeline.Len(), back.CommitID(), historyGraphCursor(back), back.CurrentPath(), saved.TopCommit, saved.Reading.History.Offset)
	}
	readRun(t, a, wait, "navigation.forward", cmdexec.Empty{})
	if s.current() != p || p.timeline.Draft().Text() != "unsent" || p.timeline.Len() != 1 || n.Len() != count || n.Index() != start+1 {
		t.Fatal("forward changed the newer query, draft or trail")
	}
	readRun(t, a, wait, "navigation.back", cmdexec.Empty{})
	if s.current() != back || s.pages.Len() != 2 || n.Index() != start {
		t.Fatal("repeated back created another tab or changed the cursor")
	}
}
