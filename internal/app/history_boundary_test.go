package app

import (
	"strings"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/navigator"
	"xggit/internal/feature/sidebar"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"
)

func TestHistoryLocationConsumesOnlyForegroundNavigation(t *testing.T) {
	for _, background := range []bool{true, false} {
		a, p, q := locationFixture(t)
		if background {
			another := &session{repo: p.repo, pages: workspacenav.Of(newPage(p.repo, "another", "history"))}
			a.sessions.Append(another)
			a.sessions.Select(another)
		}
		pending := &navCandidate{Kind: "commit", Target: p.timeline.ID(0)}
		waiting := navigator.WaitingFor(*pending)
		a.navPending = waiting
		r := runLocation(a, p, "refs/heads/location")
		if background && a.navPending != waiting || !background && a.navPending != (navPending{}) {
			t.Fatal("wrong navigator ownership", background, r.Status, r.Error)
		}
		if got := finishHistorySelection(t, a, q, r); got.Status != "completed" {
			t.Fatal(got.Status, got.Error)
		}
	}
	a, _, p, q := blameOpenFixture(t)
	pending := &navCandidate{Kind: "commit", Target: "user-choice"}
	waiting := navigator.WaitingFor(*pending)
	a.navPending = waiting
	r := openBlame(t, a, p, "1")
	if a.navPending != waiting {
		t.Fatal("feature location cleared a pending navigation")
	}
	if got := finishHistorySelection(t, a, q, r); got.Status != "completed" {
		t.Fatal(got.Status, got.Error)
	}
}
func TestHistoryLocationUsesThePageRepositoryAndLiveSidebar(t *testing.T) {
	a, p, _ := locationFixture(t)
	s := a.current()
	other := &gitread.Repo{Path: "/other", Common: "/other/.git"}
	// A page may still belong to the previous source during a session transition.
	old := s.repo
	s.repo = other
	defer func() { s.repo = old }()
	if owner, found, err := a.historySelectionPage(cmdexec.Address{Page: p.ID(), Repository: old.Identity()}); err != nil || owner != s || found != p || s.repo != other {
		t.Fatal("original page rejected or active owner overwritten", err)
	}
	if _, _, err := a.historySelectionPage(cmdexec.Address{Page: p.ID(), Repository: other.Identity()}); err == nil {
		t.Fatal("accepted the repository of the replacement source")
	}
	s.repo = old
	s.commandIdentity()
	var key string
	for _, row := range a.sideRows(s) {
		if row.Kind == "branch" && row.Target == "refs/heads/location" {
			key = sidebarRowKey(row)
			break
		}
	}
	if v, err := a.resolveSidebarLocation(sidebar.Navigate{Direction: "activate", Page: p.ID(), Target: key}); err != nil || v == nil || key == "" || v.sideKey != key {
		t.Fatal("live sidebar selection rejected", key, v, err)
	}
	if _, err := a.resolveSidebarLocation(sidebar.Navigate{Direction: "activate", Page: p.ID(), ProjectionToken: "stale"}); err == nil || !strings.Contains(err.Error(), "侧栏视图已变化") {
		t.Fatal("sidebar admitted a stale location", err)
	}
	if _, err := a.resolveSidebarLocation(sidebar.Navigate{Direction: "activate", Page: "stale"}); err == nil || !strings.Contains(err.Error(), "侧栏仓库已变化") {
		t.Fatal("sidebar admitted an obsolete page", err)
	}
}

func TestHistoryReceiptDeduplicatesSequencesAndDestinations(t *testing.T) {
	a, p, _ := locationFixture(t)
	n := &navigationProjection{recent: map[string]bool{}}
	e := &cmdexec.Execution{Result: cmdexec.Result{RequestID: "owner"}}
	a.consumeNavigationReceipt(e, cmdkernel.Receipt{ExecutionID: "owner", Sequence: 1})
	e.Attach(n)
	for _, tc := range []struct {
		owner             string
		sequence, through uint64
	}{
		{"owner", 0, 0}, {"other", 7, 0}, {"owner", 4, 4}, {"owner", 3, 4}, {"owner", 4, 4}, {"other", 5, 4}, {"owner", 5, 5},
	} {
		a.consumeNavigationReceipt(e, cmdkernel.Receipt{ExecutionID: tc.owner, Sequence: tc.sequence})
		if n.through != tc.through {
			t.Fatal(tc, n.through)
		}
	}
	for _, i := range []int{0, 1, 0} {
		a.projectRecent(n, navCandidate{Kind: "commit", Owner: a.current(), Common: p.repo.Identity(), Worktree: p.repo.Path, Target: p.timeline.ID(i)})
	}
	if a.prefs.NavigatorRecent.Len() != 2 || a.prefs.NavigatorRecent.At(0).Target != p.timeline.ID(1) {
		t.Fatal("a duplicate displaced the newer commit", a.prefs.NavigatorRecent)
	}
	for _, path := range []string{"/first", "/second", "/first"} {
		a.projectRecentRepo(n, path)
	}
	if len(a.prefs.RecentRepos) < 2 || a.prefs.RecentRepos[0] != "/second" || a.prefs.RecentRepos[1] != "/first" {
		t.Fatal("a duplicate displaced the newer repository", a.prefs.RecentRepos)
	}
}

func TestHistoryReceiptOnlyProjectsForegroundReads(t *testing.T) {
	a := &App{}
	for _, id := range []string{"history.locate", "worktree.activate", "page.refresh"} {
		for _, active := range []bool{false, true} {
			for _, stale := range []bool{false, true} {
				focus := a.navigationFocus()
				if stale {
					focus.page++
				}
				e := &cmdexec.Execution{}
				if id == "history.locate" {
					e.Attach(&historyLocationIntent{activate: active, focus: focus})
				} else {
					e.Attach(&readLifecycleIntent{id: id, activate: active, startFocus: focus})
				}
				if a.navigationReadVisible(e) != (active && !stale) {
					t.Fatal(id, active, stale)
				}
			}
		}
	}
}
