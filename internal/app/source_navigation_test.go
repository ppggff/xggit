package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
)

func linkedNavigationTree(t *testing.T, s *session) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "linked")
	creationGit(t, s.repo.Path, "worktree", "add", "--detach", path, "HEAD~1")
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	s.worktrees, err = s.repo.Worktrees(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSourceNavigationRemembersRepositoryPageAndWorktree(t *testing.T) {
	a, home, source, wait := catalogActivationFixture(t)
	s := a.current()
	path := linkedNavigationTree(t, s)
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	todo := s.current()
	// The Todo belongs to the original worktree even as the first slot changes.
	readRun(t, a, wait, "worktree.activate", tabExample{Path: path})
	linked := s.current()
	if linked == home || s.pages.At(0) != linked || linked.repo.Path != path || s.workPages[home.repo.Path] != home {
		t.Fatal("original main lost during switch")
	}
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: todo.ID()})
	readRun(t, a, wait, "repo.open", sourceExample{Path: path})
	if todo.repo.Location() != home.repo.Location() || s.current() != todo || s.pages.At(0) != linked {
		t.Fatal("rediscovering source rebound a sibling page", todo.repo.Location())
	}
	peer := openOtherNavigationRepo(t, a, wait)
	readRun(t, a, wait, "catalog.activate", cmdexec.Address{Repository: source.SourceID})
	if a.current() != s || s.current() != todo || s.pages.At(0) != linked {
		t.Fatal("source activation replaced remembered page")
	}
	readRun(t, a, wait, "repo.activate", cmdexec.Address{Repository: peer.repo.Identity()})
	readRun(t, a, wait, "repo.activate", cmdexec.Address{Repository: source.SourceID})
	readRun(t, a, wait, "worktree.activate", tabExample{Path: home.repo.Path})
	if s.current() != home || s.pages.At(0) != home || s.pages.At(1) != todo || s.workPages[path] != linked {
		t.Fatal("worktree return did not select original instance")
	}
}

func TestSourceNavigationRestartAndColdMainRevisit(t *testing.T) {
	a, home, source, wait := catalogActivationFixture(t)
	s := a.current()
	path := linkedNavigationTree(t, s)
	home.timeline = home.timeline.WithDraft(home.timeline.Draft().WithText("main draft"))
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: home.ID()})
	readRun(t, a, wait, "worktree.activate", tabExample{Path: path})
	linked := s.current()
	linked.timeline = linked.timeline.WithDraft(linked.timeline.Draft().WithText("linked draft"))
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	todo := s.current()
	peer := openOtherNavigationRepo(t, a, wait)
	bOwner := a.current()
	readRun(t, a, wait, "repo.activate", cmdexec.Address{Repository: source.SourceID})
	if a.current() != s || s.current() != todo {
		t.Fatal("fixture")
	}
	trail := slices.Clone(trailPageIDs(s))
	if err := a.checkpoint(true); err != nil {
		t.Fatal(err)
	}
	a.resume.store.Close()
	a.catalog.Store().Close()
	b := &App{}
	b.load()
	catalogLoadForTest(t, b)
	queue := fileSelectionQueue(b)
	b.queueWorkspaceStartup(nil)
	b.nextOpen()
	for b.openJob.Busy {
		fileSelectionApply(t, queue)
	}
	t.Cleanup(func() {
		for _, owner := range b.sessions.All() {
			owner.stop()
		}
	})
	bs := b.current()
	if bs == nil || bs.current().ID() != todo.ID() || bs.pages.At(0).ID() != linked.ID() || bs.repo.Path != path || !slices.Equal(trailPageIDs(bs), trail) || b.commands.Len() != 0 {
		t.Fatal("startup did not restore the selected repository, page and visits")
	}
	bw := waitReadQueue(b, queue, t)
	readRun(t, b, bw, "repo.activate", cmdexec.Address{Repository: bOwner.repo.Identity()})
	if b.current().current().ID() != peer.ID() {
		t.Fatal("peer repository lost its reading")
	}
	readRun(t, b, bw, "repo.activate", cmdexec.Address{Repository: source.SourceID})
	// Navigate through the persisted trail while the original main is still dormant.
	for bs.current().ID() != home.ID() && bs.navigation.Can(-1) {
		readRun(t, b, bw, "navigation.back", cmdexec.Empty{})
	}
	if bs.current().ID() != home.ID() || bs.pages.At(0) != bs.current() || bs.repo.Location() != home.repo.Location() || bs.current().repo.Location() != bs.repo.Location() || bs.current().timeline.Draft().Text() != "main draft" || bs.pages.Len() != 2 {
		t.Fatal("cold visit lost its worktree, slot or reading")
	}
	readRun(t, b, bw, "worktree.activate", tabExample{Path: path})
	if bs.current().ID() != linked.ID() || bs.current().timeline.Draft().Text() != "linked draft" || bs.pages.At(1).ID() != todo.ID() {
		t.Fatal("linked main or secondary tab lost on return")
	}
}

func TestSourceNavigationLateOpenPreservesReturnedMain(t *testing.T) {
	for _, mode := range []string{"open", "startup", "worktree"} {
		t.Run(mode, func(t *testing.T) {
			a, home, wait := readingFixture(t)
			s := a.current()
			path := linkedNavigationTree(t, s)
			peer := openOtherNavigationRepo(t, a, wait)
			readRun(t, a, wait, "repo.activate", cmdexec.Address{Repository: home.repo.Identity()})
			q := fileSelectionQueue(a)
			var cmd cmdexec.Result
			switch mode {
			case "open":
				cmd = a.ExecuteUICommand(a.pageExportRequest("repo.open", sourceExample{Path: path}))
			case "worktree":
				cmd = a.ExecuteUICommand(a.pageExportRequest("worktree.activate", tabExample{Path: path}))
			default:
				a.readRepositorySnapshot(path)
			}
			late := receiveProfileCallback(t, q)
			readRun(t, a, wait, "repo.activate", cmdexec.Address{Repository: peer.repo.Identity()})
			readRun(t, a, wait, "repo.activate", cmdexec.Address{Repository: home.repo.Identity()})
			visits := workspaceVisits(t, a)
			late()
			if mode != "startup" {
				cmd, _ = a.UICommandResult(cmd.RequestID)
				done := waitReadLifecycle(t, a, q, cmd)
				if done.Status != "canceled" || len(presentationFacts(done, "repository.activated")) != 0 || len(presentationFacts(done, "repository.worktree.applied")) != 0 {
					t.Fatal("superseded switch reported an arrival", done.Status)
				}
			}
			if a.current() != s || s.current() != home || s.pages.At(0) != home || s.repo.Location() != home.repo.Location() || visits != workspaceVisits(t, a) {
				t.Fatal("late worktree result displaced the returned main or changed visits")
			}
		})
	}
}

func TestSourceNavigationStartupKeepsNewerSelection(t *testing.T) {
	a, home, wait := readingFixture(t)
	first := a.current()
	peer := openOtherNavigationRepo(t, a, wait)
	readRun(t, a, wait, "repo.activate", cmdexec.Address{Repository: home.repo.Identity()})
	// The saved foreground is A, which is already installed. A final new
	// repository is still being discovered when the user explicitly selects B.
	later := secondSourceRepo(t)
	a.startup = a.startup.WithPending(later)
	a.startup = a.startup.WithActive(home.repo.Location())
	q := fileSelectionQueue(a)
	a.readRepositorySnapshot(later)
	late := receiveProfileCallback(t, q)
	readRun(t, a, wait, "repo.activate", cmdexec.Address{Repository: peer.repo.Identity()})
	oldTrail := slices.Clone(trailPageIDs(first))
	peerTrail := slices.Clone(trailPageIDs(a.current()))
	late()
	if a.current() == first || a.current().current() != peer || a.sessions.Len() != 3 || a.startup.Active() != "" {
		t.Fatal("startup final selection displaced a later navigation")
	}
	if first.current() != home || a.sessions.At(2).navigation.Len() != 0 || !slices.Equal(trailPageIDs(first), oldTrail) || !slices.Equal(trailPageIDs(a.current()), peerTrail) {
		t.Fatal("startup recorded a visit or lost the original page")
	}
	t.Cleanup(a.sessions.At(2).stop)
}

func TestSourceNavigationExplicitBackgroundWorktree(t *testing.T) {
	a, home, wait := readingFixture(t)
	owner := a.current()
	path := linkedNavigationTree(t, owner)
	peer := openOtherNavigationRepo(t, a, wait)
	before := workspaceVisits(t, a)
	r := readRun(t, a, wait, "worktree.activate", tabExample{Page: home.ID(), Path: path})
	if len(presentationFacts(r, "repository.worktree.applied")) != 1 || owner.repo.Path != path || owner.pages.At(0) != owner.workPages[path] || owner.workPages[home.repo.Path] != home || a.current().current() != peer || workspaceVisits(t, a) != before {
		t.Fatal("explicit background switch missed its owner, steered focus or recorded visits")
	}
}

func TestSourceNavigationColdVisitRejectsChangedWorktree(t *testing.T) {
	for _, mode := range []string{"identity", "cancel", "leave", "replaced visit"} {
		t.Run(mode, func(t *testing.T) {
			a, home, wait := readingFixture(t)
			s := a.current()
			path := linkedNavigationTree(t, s)
			readRun(t, a, wait, "page.activate", cmdexec.Address{Page: home.ID()})
			readRun(t, a, wait, "worktree.activate", tabExample{Path: path})
			readRun(t, a, wait, "worktree.activate", tabExample{Path: home.repo.Path})
			a.restoreSession(s, captureSessionReading(s))
			first := s.current()
			if mode == "identity" {
				if err := os.Rename(path, path+"-old"); err != nil {
					t.Fatal(err)
				}
				other := secondSourceRepo(t)
				if err := os.Rename(other, path); err != nil {
					t.Fatal(err)
				}
			}
			q := fileSelectionQueue(a)
			r := a.ExecuteUICommand(a.pageExportRequest("navigation.back", cmdexec.Empty{}))
			if r.Status != "accepted" || !s.workJob.Busy {
				t.Fatal("validation was not admitted", r.Status)
			}
			late := receiveProfileCallback(t, q)
			switch mode {
			case "cancel":
				cancel := a.jobCancelRequest(&s.workJob)
				if cancel == nil || a.ExecuteUICommand(*cancel).Status != "completed" {
					t.Fatal("worktree read did not cancel")
				}
			case "leave":
				readRun(t, a, waitReadQueue(a, q, t), "todo.open", cmdexec.Empty{})
			case "replaced visit":
				// Same page and index, different immutable checkpoint. The
				// successful verification belongs to the original visit.
				at := s.navigation.Index() - 1
				stop := s.navigation.At(at)
				replacement := *stop.Saved
				stop.Saved = &replacement
				s.navigation = s.navigation.Replaced(at, stop)
			}
			current, visits := s.current(), workspaceVisits(t, a)
			late()
			r, _ = a.UICommandResult(r.RequestID)
			if r.Status != "failed" && r.Status != "canceled" || len(presentationFacts(r, "navigation.applied")) != 0 || s.current() != current || s.pages.At(0) != first || s.repo.Path != home.repo.Path || workspaceVisits(t, a) != visits {
				t.Fatal("failed or superseded verification moved the slot or cursor", mode, r.Status)
			}
		})
	}
}

func TestSourceNavigationReturnsToSavedCatalogSource(t *testing.T) {
	a, home, ref, wait := catalogActivationFixture(t)
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	todo := a.current().current()
	r := readRun(t, a, wait, "repo.source.configure", sourceExample{Repository: ref.SourceID, Path: secondSourceRepo(t)})
	other := a.current()
	if !r.Data.(catalogSourceResult).ReadingReady || other.pages.At(0).ID() == home.ID() {
		t.Fatal("new source has no independent main")
	}
	r = readRun(t, a, wait, "repo.source.select", sourceExample{Repository: ref.EntryID, Target: ref.SourceID})
	s := a.current()
	if !r.Data.(catalogSourceResult).ReadingReady || s == other || s.pages.At(0).ID() != home.ID() || s.current().ID() != todo.ID() || s.repo.Location() != home.repo.Location() || len(presentationFacts(r, "repository.reconfigured")) != 1 {
		t.Fatal("selecting saved source did not restore both page identities", r.Data)
	}
}

func TestWorktreeMetadataUpdatesHiddenMainAndItsOpenPages(t *testing.T) {
	a, home, _, wait := catalogActivationFixture(t)
	s := a.current()
	linkedPath := linkedNavigationTree(t, s)
	readRun(t, a, wait, "todo.open", cmdexec.Address{Page: home.ID()})
	todo := s.current()
	readRun(t, a, wait, "worktree.activate", tabExample{Path: linkedPath})
	linked := s.repo
	creationGit(t, home.repo.Path, "commit", "--allow-empty", "-m", "new head on inactive worktree")
	fresh, err := gitread.Open(t.Context(), home.repo.Path)
	if err != nil {
		t.Fatal(err)
	}
	if home.repo.Head == fresh.Head || s.pages.Contains(home) {
		t.Fatal("expected a hidden main with an older head")
	}
	focus := a.navigationFocus()
	s.updateWorktreeRepository(fresh)
	if home.repo != fresh || todo.repo != fresh || s.repo != linked || s.current().repo != linked || a.navigationFocus() != focus {
		t.Fatal("worktree metadata crossed worktrees or missed a live page")
	}
}
