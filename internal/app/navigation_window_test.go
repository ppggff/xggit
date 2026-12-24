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
	p.commit, p.row = p.commits[7], 7
	p.selected.Add(p.commit.OID)
	p.restoreHistoryPosition(stdwidgets.ListPosition{Row: 5, Offset: 3})
	n := &s.navigation
	n.push(currentVisit(p))
	first := n.visits[0].saved
	before := captureTrail(s)
	p.commits = append([]gitread.Commit(nil), p.commits[:2001]...)
	n.releaseSupersededWindows(p)
	if len(n.visits[0].commits) != 2100 {
		t.Fatal("a new window in the same query must keep warm navigation")
	}
	p.query.Text = "new scope"
	local := p.repo
	remote := *local
	remote.Endpoint.Host = "example.invalid"
	p.repo = &remote
	first.Path = remote.Location()
	n.releaseSupersededWindows(p)
	p.repo = local
	first.Path = local.Location()
	if n.visits[0].commits == nil {
		t.Fatal("remote history was evicted")
	}
	p.commits = nil
	n.shareWindow(currentVisit(p))
	old := n.visits[0]
	if old.commits != nil || !old.needsRestore || old.saved != first || old.commit.OID != p.commit.OID || old.commit.Message != "" {
		t.Fatal("old query did not retain only its restore state")
	}
	if !reflect.DeepEqual(before, captureTrail(s)) || old.saved.TopCommit != p.graph.Rows[5].Commit.OID || old.cursor != p.commit.OID {
		t.Fatal("eviction changed saved navigation or its viewport")
	}
	if a.current() != s || n.index != 0 || len(n.visits) != 1 {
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
	readRun(t, a, wait, "repo.open", cmdexec.Args{Path: dir})
	s := a.current()
	t.Cleanup(s.stop)
	p := s.current()
	if len(p.commits) != 2100 {
		t.Fatal("unexpected initial history", len(p.commits))
	}
	id := p.commits[10].OID
	readRun(t, a, wait, "history.select", cmdexec.Args{Mode: "replace", Commits: []string{id}, Cursor: id})
	readRun(t, a, wait, "file.select", cmdexec.Args{Path: "b.txt"})
	p.restoreHistoryPosition(stdwidgets.ListPosition{Row: 6, Offset: 3})
	a.reconcileNavigationPage(p)
	n := &s.navigation
	start := n.index
	top := p.commits[6].OID
	readRun(t, a, wait, "history.search", cmdexec.Args{Kind: "message", Query: cmdexec.Text("line 0001")})
	if n.index != start+1 || n.visits[start].commits != nil || !n.visits[start].needsRestore {
		t.Fatalf("query retained old history: %d -> %d, rows=%d", start, n.index, len(n.visits[start].commits))
	}
	p.draft = p.draft.WithText("unsent")
	count := len(n.visits)
	readRun(t, a, wait, "navigation.back", cmdexec.Args{})
	back := s.current()
	saved := capturePage(back)
	if back == p || len(back.commits) != 2100 || back.commit.OID != id || historyGraphCursor(back) != id || !back.selected.Has(id) ||
		back.currentPath != "b.txt" || saved.TopCommit != top || saved.Reading.History.Offset != 3 {
		t.Fatalf("restored rows=%d commit=%s cursor=%s file=%s anchor=%s offset=%v", len(back.commits), back.commit.OID, historyGraphCursor(back), back.currentPath, saved.TopCommit, saved.Reading.History.Offset)
	}
	readRun(t, a, wait, "navigation.forward", cmdexec.Args{})
	if s.current() != p || p.draft.Text() != "unsent" || len(p.commits) != 1 || len(n.visits) != count || n.index != start+1 {
		t.Fatal("forward changed the newer query, draft or trail")
	}
	readRun(t, a, wait, "navigation.back", cmdexec.Args{})
	if s.current() != back || s.pages.Len() != 2 || n.index != start {
		t.Fatal("repeated back created another tab or changed the cursor")
	}
}
