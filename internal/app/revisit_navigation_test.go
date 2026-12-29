package app

import (
	"path/filepath"
	"slices"
	"testing"
	"time"
	"xggit/internal/feature/navigator"

	"xggit/internal/cmdexec"

	"github.com/egoist/mygo/ui"
)

func trailPageIDs(s *session) []string {
	var ids []string
	for _, v := range s.navigation.All() {
		ids = append(ids, v.Page.ID())
	}
	return ids
}

func recentPageIDs(a *App, s *session) []string {
	var ids []string
	for _, r := range a.recentPageStates(s) {
		ids = append(ids, r.ID)
	}
	return ids
}

func TestRevisitOrderBackForwardAndRecentBranch(t *testing.T) {
	a, origin, wait := readingFixture(t)
	s := a.current()
	open := func(id, path string) *page {
		readRun(t, a, wait, id, tabExample{Revision: origin.repo.Head, Path: path})
		return s.current()
	}
	first := open("file.blame", "other.txt")
	firstID := recentPageIDs(a, s)[0]
	second := open("file.history", "other.txt")
	third := open("file.blame", "README.md")
	order, recent := trailPageIDs(s), recentPageIDs(a, s)
	want := []string{origin.ID(), first.ID(), second.ID(), third.ID()}
	if !slices.Equal(order, want) || len(recent) != 3 {
		t.Fatal("initial trail/recent", order, recent)
	}
	for _, step := range []struct {
		id    string
		index int
	}{{"navigation.back", 2}, {"navigation.back", 1}, {"navigation.forward", 2}} {
		r := readRun(t, a, wait, step.id, cmdexec.Empty{})
		if len(presentationFacts(r, "navigation.applied")) != 1 || s.current().ID() != order[step.index] || s.navigation.Index() != step.index ||
			!slices.Equal(trailPageIDs(s), order) || !slices.Equal(recentPageIDs(a, s), recent) {
			t.Fatal(step, trailPageIDs(s), s.navigation.Index(), recentPageIDs(a, s))
		}
	}
	r := readRun(t, a, wait, "navigation.recent.open", navigatorInput{Target: firstID})
	want[3] = first.ID()
	if len(presentationFacts(r, "page.activated")) != 1 || s.current() != first || !slices.Equal(trailPageIDs(s), want) ||
		s.navigation.Can(1) || !slices.Equal(recentPageIDs(a, s), []string{firstID, recent[0], recent[1]}) {
		t.Fatal("recent did not branch at the cursor and promote just its target", trailPageIDs(s), recentPageIDs(a, s))
	}
	saved := captureTrail(s)
	restoreTrail(s, saved)
	if !slices.Equal(trailPageIDs(s), want) || s.navigation.Index() != 3 || s.pages.Len() != 4 {
		t.Fatal("restoring trail replayed or reordered visits")
	}
}

func TestRevisitRestoreSkipsMissingPageBeforeCursor(t *testing.T) {
	a, p, wait := readingFixture(t)
	s := a.current()
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	todo := s.current()
	readRun(t, a, wait, "workspace.open", cmdexec.Empty{})
	working := s.current()
	saved := savedTrail{Visits: []savedPage{{PageID: p.ID()}, {PageID: "removed"}, {PageID: todo.ID()}, {PageID: working.ID()}}}
	for _, tc := range []struct{ index, want int }{{2, 1}, {1, 0}, {3, 2}, {-1, 0}, {99, 2}} {
		saved.Index = tc.index
		restoreTrail(s, saved)
		if s.navigation.Index() != tc.want || !slices.Equal(trailPageIDs(s), []string{p.ID(), todo.ID(), working.ID()}) {
			t.Fatal(tc, s.navigation.Index(), trailPageIDs(s))
		}
	}
}

func TestRevisitLateRecentDoesNotStealFocus(t *testing.T) {
	for _, kind := range []string{"compare", "blame"} {
		for _, route := range []string{"page", "repo", "page-lifetime", "repo-lifetime"} {
			t.Run(kind+"/"+route, func(t *testing.T) {
				a, origin, wait := readingFixture(t)
				s := a.current()
				other := openOtherNavigationRepo(t, a, wait)
				otherRepo := a.current()
				readRun(t, a, wait, "repo.activate", cmdexec.Address{Repository: origin.repo.Identity()})
				readRun(t, a, wait, "todo.open", cmdexec.Empty{})
				todo := s.current()
				readRun(t, a, wait, "page.activate", cmdexec.Address{Page: origin.ID()})
				var v navVisit
				if kind == "blame" {
					readRun(t, a, wait, "file.blame", tabExample{Revision: origin.repo.Head, Path: "other.txt"})
					v = rememberRecentPage(t, a, s.current())
					closePageForTest(t, a, s)
				} else {
					v = typedRecentFixture(t, a, kind)
				}
				readRun(t, a, wait, "page.activate", cmdexec.Address{Page: origin.ID()})
				q := fileSelectionQueue(a)
				r := a.ExecuteUICommand(a.pageExportRequest("navigation.recent.open", navigatorInput{Target: navigator.RecordID(v)}))
				if r.Status != "accepted" || len(r.Receipts) != 0 {
					t.Fatal(r)
				}
				var deliver func()
				select {
				case deliver = <-q:
				case <-time.After(10 * time.Second):
					t.Fatal("missing Git result")
				}
				switch route {
				case "page":
					readRun(t, a, wait, "page.activate", cmdexec.Address{Page: todo.ID()})
					readRun(t, a, wait, "page.activate", cmdexec.Address{Page: origin.ID()})
				case "repo":
					readRun(t, a, wait, "repo.activate", cmdexec.Address{Repository: other.repo.Identity()})
					readRun(t, a, wait, "repo.activate", cmdexec.Address{Repository: origin.repo.Identity()})
				// Exercise the lifetime check independently of eager job cancellation.
				case "page-lifetime":
					s.pages.Select(todo)
					s.pages.Select(origin)
				case "repo-lifetime":
					a.sessions.Select(otherRepo)
					a.sessions.Select(s)
				}
				before := string(navigationJSON(t, a))
				otherTrail := trailPageIDs(otherRepo)
				deliver()
				done, _ := a.UICommandResult(r.RequestID)
				if done.Status != "canceled" || len(done.Receipts) != 0 || a.current() != s || s.current() != origin || s.pages.Len() != 2 ||
					!slices.Equal(trailPageIDs(otherRepo), otherTrail) || string(navigationJSON(t, a)) != before {
					t.Fatal("stale recent changed focus, trail or MRU", done.Status, s.current().Kind(), trailPageIDs(s))
				}
			})
		}
	}
}

func TestRevisitColdTrailCompletionKeepsNewFocus(t *testing.T) {
	for _, direction := range []string{"back", "forward"} {
		for _, route := range []string{"page", "repo"} {
			t.Run(direction+"/"+route, func(t *testing.T) {
				a, origin, wait := readingFixture(t)
				s := a.current()
				other := openOtherNavigationRepo(t, a, wait)
				readRun(t, a, wait, "repo.activate", cmdexec.Address{Repository: origin.repo.Identity()})
				readRun(t, a, wait, "file.history", tabExample{Revision: origin.repo.Head, Path: "other.txt"})
				file := s.current()
				dest, away := origin, file
				if direction == "forward" {
					readRun(t, a, wait, "navigation.back", cmdexec.Empty{})
					dest, away = file, origin
				}
				restoreTrail(s, captureTrail(s))
				q := fileSelectionQueue(a)
				r := a.ExecuteUICommand(a.pageExportRequest("navigation."+direction, cmdexec.Empty{}))
				if r.Status != "accepted" || s.current() != dest || len(presentationFacts(r, "navigation.applied")) != 1 {
					t.Fatal(r)
				}
				if route == "page" {
					readRun(t, a, wait, "page.activate", cmdexec.Address{Page: away.ID()})
				} else {
					readRun(t, a, wait, "repo.activate", cmdexec.Address{Repository: other.repo.Identity()})
				}
				front := a.current()
				active := front.current()
				nav, order := navState(s), trailPageIDs(s)
				recents := a.prefs.NavigatorRecent
				done := waitReadLifecycle(t, a, q, r)
				if done.Status != "completed" || len(presentationFacts(done, "navigation.applied")) != 1 || a.current() != front || front.current() != active ||
					!slices.Equal(order, trailPageIDs(s)) || nav != navState(s) || !recents.SameEntries(a.prefs.NavigatorRecent) || dest.restoring() {
					t.Fatal("cold restore changed newer navigation", done.Status, nav, navState(s))
				}
			})
		}
	}
}

func TestRevisitColdRecentLoadsExistingPageWithoutReplaying(t *testing.T) {
	for _, route := range []string{"complete", "switch"} {
		t.Run(route, func(t *testing.T) {
			a, origin, wait := readingFixture(t)
			v := typedRecentFixture(t, a, "tag")
			s := a.current()
			readRun(t, a, wait, "navigation.recent.open", navigatorInput{Target: navigator.RecordID(v)})
			loaded := s.current()
			if !loaded.tagContent.Loaded() {
				t.Fatal("fixture did not read tag")
			}
			saved := capturePage(loaded)
			readRun(t, a, wait, "page.activate", cmdexec.Address{Page: origin.ID()})
			cold := newPage(origin.repo, loaded.Title(), loaded.Kind())
			applyPageInputs(cold, saved)
			cold.awaitRestore(&saved)
			s.pages.Replace(s.pages.IndexOf(loaded), cold)
			q := fileSelectionQueue(a)
			r := a.ExecuteUICommand(a.pageExportRequest("navigation.recent.open", navigatorInput{Target: navigator.RecordID(v)}))
			if r.Status != "accepted" || len(presentationFacts(r, "page.activated")) != 0 || s.current() != origin || s.pages.Len() != 2 || !cold.primaryJob.Busy {
				t.Fatal("cold recent moved focus before snapshot read", r.Status, s.current().Kind(), s.pages.Len())
			}
			if route == "switch" {
				readRun(t, a, waitReadQueue(a, q, t), "todo.open", cmdexec.Empty{})
				readRun(t, a, waitReadQueue(a, q, t), "page.activate", cmdexec.Address{Page: origin.ID()})
			}
			before := string(navigationJSON(t, a))
			commandCount := a.commands.Len()
			done := waitReadLifecycle(t, a, q, r)
			for readingJob(cold) != nil {
				fileSelectionApply(t, q)
			}
			if !cold.tagContent.Loaded() || cold.tagContent.Info().OID != v.PageTarget.Revision || a.commands.Len() != commandCount {
				t.Fatal("restoration lost the tag or replayed a command")
			}
			if route == "complete" {
				if done.Status != "completed" || len(presentationFacts(done, "page.activated")) != 1 || s.current() != cold || s.pages.Len() != 2 {
					t.Fatal("restored tag was not activated exactly once", done.Status, done.Error)
				}
			} else if done.Status == "completed" || len(presentationFacts(done, "page.activated")) != 0 || s.current() != origin || string(navigationJSON(t, a)) != before {
				t.Fatal("late cold read changed focus, history or MRU", done.Status)
			}
		})
	}
}

func TestRevisitNavigatorProjectionExpiresAfterRoundTrip(t *testing.T) {
	a, origin, wait := readingFixture(t)
	s := a.current()
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	todo := s.current()
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: origin.ID()})
	auxiliaryRun(t, a, "navigation.open", cmdexec.Empty{})
	token := a.navigatorToken()
	s.pages.Select(todo)
	s.pages.Select(origin)
	r := a.ExecuteUICommand(a.pageExportRequest("navigation.select", navigatorInput{Target: a.navigator.Candidate(0).ID, ProjectionToken: token}))
	if r.Status != "rejected" || len(r.Receipts) != 0 || a.navigatorToken() == token {
		t.Fatal("stale navigator selection accepted", r)
	}
}

func TestRevisitRegisteredWorktreeMain(t *testing.T) {
	a, origin, wait := readingFixture(t)
	s := a.current()
	s.workPages = map[string]*page{origin.repo.Path: origin}
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: origin.ID()})
	path := filepath.Join(t.TempDir(), "linked-main")
	creationGit(t, origin.repo.Path, "worktree", "add", "--detach", path, origin.repo.Head)
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	s.worktrees, err = s.repo.Worktrees(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	readRun(t, a, wait, "worktree.activate", tabExample{Path: path})
	linked := s.current()
	if linked == origin || linked.repo.Path != path || s.pages.Len() != 1 {
		t.Fatal("linked main was not installed")
	}
	for _, step := range []struct {
		dir    string
		target *page
	}{{"back", origin}, {"forward", linked}} {
		r := readRun(t, a, wait, "navigation."+step.dir, cmdexec.Empty{})
		if s.pages.Len() != 1 || s.pages.At(0) != step.target || s.current() != step.target || s.repo.Path != step.target.repo.Path || len(presentationFacts(r, "navigation.applied")) != 1 {
			t.Fatal("revisit did not restore registered main slot", step.dir, s.repo.Path, trailPageIDs(s))
		}
	}
}

func TestRevisitOldBackPressCannotAcquireReturnedPage(t *testing.T) {
	a, origin, wait := readingFixture(t)
	s := a.current()
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	todo := s.current()
	tt := ui.NewTester(func(c *ui.Context) { a.pageHeaderView(c, s) }, 1100, 100)
	back, ok := tt.Find("后退")
	if !ok {
		t.Fatal("missing back button")
	}
	x, y := back.X+back.W/2, back.Y+back.H/2
	tt.Press(x, y)
	// Change only selection, without an intervening frame or job cancellation.
	s.pages.Select(origin)
	s.pages.Select(todo)
	before, roots := navState(s), a.commands.Len()
	tt.Frame()
	tt.Release(x, y)
	if s.current() != todo || navState(s) != before || a.commands.Len() != roots {
		t.Fatal("released old press navigated after returning")
	}
}
