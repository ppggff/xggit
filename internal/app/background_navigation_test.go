package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"xggit/internal/feature/discussion"

	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/gitread"
)

// Include every repository, including the last selected page of an inactive
// repository. A foreground-only state query would miss writes to its trail.
func workspaceVisits(t *testing.T, a *App) string {
	t.Helper()
	var trails []savedTrail
	for _, s := range a.sessions.All() {
		trails = append(trails, captureTrail(s))
	}
	b, err := json.Marshal([]any{trails, a.prefs.NavigatorRecent, a.prefs.Recent})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestBackgroundRangeReadKeepsNavigation(t *testing.T) {
	for _, command := range []string{"history.scope", "history.locate"} {
		for _, route := range []string{"hidden", "page-return", "repo-return", "hidden-at-start"} {
			t.Run(command+"/"+route, func(t *testing.T) {
				a, p, q := historyReadFixture(t)
				wait := waitReadQueue(a, q, t)
				s := a.current()
				ensureUndoStorage(t, a)
				target := p.timeline.ID(1)
				creationGit(t, p.repo.Path, "branch", "scope-background", target)
				refs, err := p.repo.Refs(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				s.refs = refs
				readRun(t, a, wait, "todo.open", cmdexec.Empty{})
				todo := s.current()
				readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
				var peer *page
				if route == "repo-return" {
					peer = openOtherNavigationRepo(t, a, wait)
					readRun(t, a, wait, "repo.activate", cmdexec.Address{Repository: p.repo.Identity()})
				}
				if route == "hidden-at-start" {
					readRun(t, a, wait, "page.activate", cmdexec.Address{Page: todo.ID()})
				}
				args := actionExample{Page: p.ID(), Mode: "only", Target: "refs/heads/scope-background"}
				if command == "history.locate" {
					args.Mode, args.Target = "", "HEAD~1" // resolves in Git even with a loaded window
				}
				r := a.ExecuteUICommand(a.pageExportRequest(command, args))
				if r.Status != "accepted" {
					t.Fatal(r)
				}
				switch route {
				case "hidden", "page-return":
					readRun(t, a, wait, "page.activate", cmdexec.Address{Page: todo.ID()})
				case "repo-return":
					readRun(t, a, wait, "repo.activate", cmdexec.Address{Repository: peer.repo.Identity()})
				}
				if route == "page-return" || route == "hidden-at-start" {
					readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
				} else if route == "repo-return" {
					readRun(t, a, wait, "repo.activate", cmdexec.Address{Repository: p.repo.Identity()})
				}
				before, focus, sibling := workspaceVisits(t, a), a.navigationFocus(), capturePage(todo)
				done := waitReadLifecycle(t, a, q, r)
				if done.Status != "completed" || p.CommitID() != target || command == "history.scope" && (p.timeline.Len() != 1 || !p.timeline.Included()[args.Target]) {
					t.Fatal("original range not installed", done.Status, done.Error, p.CommitSubject(), p.timeline.Len())
				}
				if a.navigationFocus() != focus || !reflect.DeepEqual(sibling, capturePage(todo)) || workspaceVisits(t, a) != before {
					t.Fatal("range result changed focus, sibling, or recorded visits", s.navigation.Index(), trailPageIDs(s))
				}
			})
		}
	}
}

func TestHiddenRefreshInstallsOnlyOwner(t *testing.T) {
	for _, route := range []string{"page", "repository"} {
		t.Run(route, func(t *testing.T) {
			a, p, wait := readingFixture(t)
			s := a.current()
			readRun(t, a, wait, "workspace.open", cmdexec.Empty{})
			work := s.current()
			if err := os.WriteFile(filepath.Join(p.repo.Path, "other.txt"), []byte("before\n"), 0600); err != nil {
				t.Fatal(err)
			}
			readRun(t, a, wait, "page.refresh", cmdexec.Address{Page: work.ID()})
			readRun(t, a, wait, "file.select", fileSelectionInput{Page: work.ID(), Path: "other.txt"})
			if string(work.fileBody.Raw()) != "before\n" {
				t.Fatal("working page not loaded", work.CurrentPath())
			}
			var front *page
			if route == "repository" {
				front = openOtherNavigationRepo(t, a, wait)
			} else {
				readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
				front = p
			}
			if err := os.WriteFile(filepath.Join(p.repo.Path, "other.txt"), []byte("owner only\n"), 0600); err != nil {
				t.Fatal(err)
			}
			before, focus, sibling, body := workspaceVisits(t, a), a.navigationFocus(), capturePage(front), front.fileBody.Model()
			r := readRun(t, a, wait, "page.refresh", cmdexec.Address{Page: work.ID()})
			if len(presentationFacts(r, "repository.refreshed")) != 1 || string(work.fileBody.Raw()) != "owner only\n" {
				t.Fatal("refresh missed owner", r.Status, work.CurrentPath(), string(work.fileBody.Raw()))
			}
			if a.navigationFocus() != focus || a.current().current() != front || !reflect.DeepEqual(sibling, capturePage(front)) || body != front.fileBody.Model() || workspaceVisits(t, a) != before {
				t.Fatal("hidden refresh changed foreground or recorded visits")
			}
		})
	}
}

func TestExternalDisplayExpiresAcrossRoundTrip(t *testing.T) {
	for _, phase := range []string{"observation", "history", "working"} {
		for _, route := range []string{"page", "repository", "window"} {
			t.Run(phase+"/"+route, func(t *testing.T) {
				a, p, q := historyReadFixture(t)
				wait := waitReadQueue(a, q, t)
				s := a.current()
				var peer *page
				if route == "repository" {
					peer = openOtherNavigationRepo(t, a, wait)
					readRun(t, a, wait, "repo.activate", cmdexec.Address{Repository: p.repo.Identity()})
				}
				readRun(t, a, wait, "todo.open", cmdexec.Empty{})
				todo := s.current()
				readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
				a.setExternalForeground(true)
				if phase == "working" {
					readRun(t, a, wait, "workspace.open", cmdexec.Empty{})
					p = s.current()
					if err := os.WriteFile(filepath.Join(p.repo.Path, "other.txt"), []byte("observed working edit\n"), 0600); err != nil {
						t.Fatal(err)
					}
				} else {
					creationGit(t, p.repo.Path, "commit", "--allow-empty", "-m", "new external commit")
					fresh, err := gitread.Open(t.Context(), p.repo.Path)
					if err != nil {
						t.Fatal(err)
					}
					s.refs, err = fresh.Refs(t.Context())
					if err != nil {
						t.Fatal(err)
					}
				}
				p.externalDirty = phase != "observation"
				a.maintainExternalReads()
				if !s.externalJob.Busy && !p.primaryJob.Busy && !p.detailJob.Busy {
					t.Fatal("fixture did not start read")
				}
				deliver := receiveProfileCallback(t, q)
				switch route {
				case "page":
					readRun(t, a, wait, "page.activate", cmdexec.Address{Page: todo.ID()})
					readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
				case "repository":
					readRun(t, a, wait, "repo.activate", cmdexec.Address{Repository: peer.repo.Identity()})
					readRun(t, a, wait, "repo.activate", cmdexec.Address{Repository: p.repo.Identity()})
				case "window":
					a.setExternalForeground(false)
					a.setExternalForeground(true)
				}
				before, focus, body, checked := workspaceVisits(t, a), a.navigationFocus(), p.fileBody.Model(), s.external.Checked()
				count := p.timeline.Len()
				deliver()
				if p.fileBody.Model() != body || p.timeline.Len() != count || !s.external.Checked().Equal(checked) || phase != "observation" && !p.externalDirty || focus != a.navigationFocus() || before != workspaceVisits(t, a) {
					t.Fatal("an expired external display updated the page, observation, or visits")
				}
				a.maintainExternalReads()
				externalDrain(t, a, p, q)
				if phase == "working" && p.fileBody.Text() != "observed working edit\n" || phase == "history" && (p.timeline.Len() != 3 || p.externalDirty) || phase == "observation" && s.external.Checked().IsZero() {
					t.Fatal("current display did not receive fresh data", p.timeline.Len(), p.externalDirty, p.CurrentPath(), s.external.Issue())
				}
				if before != workspaceVisits(t, a) || focus != a.navigationFocus() {
					t.Fatal("fresh external result changed visits or focus")
				}
			})
		}
	}
}

func TestDerivedDisplayReadsRestartAfterRoundTrip(t *testing.T) {
	for _, kind := range []string{"references", "directory"} {
		for _, failed := range []bool{false, true} {
			t.Run(kind+map[bool]string{false: "/success", true: "/failure"}[failed], func(t *testing.T) {
				a, p, wait := readingFixture(t)
				s := a.current()
				readRun(t, a, wait, "todo.open", cmdexec.Empty{})
				other := s.current()
				readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
				maintain := a.maintainSidebarReferenceReads
				switch kind {
				case "references":
					p.sidebar = p.sidebar.WithMode("仅引用")
					refs, err := p.repo.Refs(t.Context())
					if err != nil {
						t.Fatal(err)
					}
					s.refs = refs
				case "directory":
					readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
					p.files = p.files.Opening("deep")
					maintain = a.maintainDirectoryReads
				}
				if failed {
					a.prefs.GitExecutable = "/xggit-test-missing-display-git"
				}
				q := fileSelectionQueue(a)
				maintain()
				old := receiveProfileCallback(t, q)
				readRun(t, a, wait, "page.activate", cmdexec.Address{Page: other.ID()})
				readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
				before, model, focus := workspaceVisits(t, a), p.files.Directory(), a.navigationFocus()
				old()
				if p.membership.Key() != "" || p.membership.Visible() != nil || p.referenceJob.Err != "" || p.files.Directory() != model || p.treeJob.Err != "" || before != workspaceVisits(t, a) || focus != a.navigationFocus() {
					t.Fatal("stale derived read published")
				}
				if failed {
					a.prefs.GitExecutable = ""
				}
				maintain()
				fileSelectionApply(t, q)
				if kind == "references" && len(p.membership.Visible()) == 0 || kind == "directory" && len(p.files.Directory().Folders()["deep"]) == 0 || before != workspaceVisits(t, a) || focus != a.navigationFocus() {
					t.Fatal("fresh display did not load its own data")
				}
			})
		}
	}
}

func TestExternalWorkingCommentResultKeepsOriginalDisplay(t *testing.T) {
	a, history, wait := collaborationFixture(t)
	if err := os.WriteFile(filepath.Join(history.repo.Path, "other.txt"), []byte("line for discussion\n"), 0600); err != nil {
		t.Fatal(err)
	}
	readRun(t, a, wait, "workspace.open", cmdexec.Empty{})
	s := a.current()
	p := s.current()
	anchor, err := discussionContent(p).Line("new", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	editor := anchorEditor(anchor)
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: editor})
	draft, cmd, err := discussion.DraftRequest(a.collaboration.snapshot(), a.collaborationSpace(s), p.ID(), editor)
	if err != nil {
		t.Fatal(err)
	}
	draft.Body = "External display test"
	collabRun(t, a, p, "collaboration.draft", draft)
	published := wait(collabRun(t, a, p, cmd, draft))
	if published.Status != "completed" {
		t.Fatal(published.Error)
	}
	q := fileSelectionQueue(a)
	a.maintainWorkingCommentLocations(s, p)
	late := receiveProfileCallback(t, q)
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: history.ID()})
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
	visits, generation, focus := workspaceVisits(t, a), p.workingCommentLocations.Revision(), a.navigationFocus()
	late()
	if p.workingCommentLocations.Revision() != generation || workspaceVisits(t, a) != visits {
		t.Fatal("old comment-location display was applied")
	}
	a.maintainWorkingCommentLocations(s, p)
	fileSelectionApply(t, q)
	if p.workingCommentLocations.Count() != 1 || p.workingCommentLocations.Revision() != generation+1 || workspaceVisits(t, a) != visits || focus != a.navigationFocus() {
		t.Fatal("fresh display failed to install comment location")
	}
}

func TestHiddenRefreshOfUnavailablePageKeepsForegroundRepository(t *testing.T) {
	for _, route := range []string{"hidden", "left", "returned", "foreground"} {
		t.Run(route, func(t *testing.T) {
			a, p, wait := readingFixture(t)
			a.captureSessions()
			saved := a.prefs.OpenSessions[0]
			peer := openOtherNavigationRepo(t, a, wait)
			readRun(t, a, wait, "repo.close", cmdexec.Address{Repository: p.repo.Identity()})
			a.addUnavailable(saved, os.ErrNotExist, route != "hidden")
			placeholder := a.sessions.At(a.sessions.Len() - 1)
			q := fileSelectionQueue(a)
			r := a.ExecuteUICommand(a.pageExportRequest("page.refresh", cmdexec.Address{Page: placeholder.current().ID()}))
			if r.Status != "accepted" {
				t.Fatal(r)
			}
			if route == "left" || route == "returned" {
				readRun(t, a, wait, "repo.activate", cmdexec.Address{Repository: peer.repo.Identity()})
			}
			if route == "returned" {
				readRun(t, a, wait, "repo.activate", cmdexec.Address{Repository: placeholder.repo.Identity()})
			}
			before, visit, body := a.navigationFocus(), string(navigationJSON(t, a)), peer.fileBody.Model()
			recents := append([]string(nil), a.prefs.RecentRepos...)
			done := waitReadLifecycle(t, a, q, r)
			restored := a.sessions.At(a.sessions.Len() - 1)
			if done.Status != "completed" || restored.unavailable.Present() || restored.current().ID() != p.ID() {
				t.Fatal("placeholder did not recover", done.Status, done.Error)
			}
			switch route {
			case "foreground":
				if a.current() != restored || len(a.prefs.RecentRepos) == 0 || a.prefs.RecentRepos[0] != p.repo.Location() {
					t.Fatal("foreground retry lost its original arrival")
				}
			case "returned":
				if a.current() != restored || !reflect.DeepEqual(recents, a.prefs.RecentRepos) {
					t.Fatal("returning to the placeholder recorded a new arrival")
				}
			default:
				if a.current().current() != peer || a.navigationFocus() != before || peer.fileBody.Model() != body || string(navigationJSON(t, a)) != visit || !reflect.DeepEqual(recents, a.prefs.RecentRepos) {
					t.Fatal("background repository retry changed foreground or recent visits")
				}
			}
		})
	}
}

func TestFrozenVisitKeepsLoadedWorkingPageWarm(t *testing.T) {
	a, p, wait := readingFixture(t)
	if err := os.WriteFile(filepath.Join(p.repo.Path, "other.txt"), []byte("still loaded\n"), 0600); err != nil {
		t.Fatal(err)
	}
	readRun(t, a, wait, "workspace.open", cmdexec.Empty{})
	s := a.current()
	work := s.current()
	readRun(t, a, wait, "page.refresh", cmdexec.Address{Page: work.ID()})
	body := work.fileBody.Model()
	if string(work.fileBody.Raw()) != "still loaded\n" || body == nil {
		t.Fatal("missing loaded working page")
	}
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	r := readRun(t, a, wait, "navigation.back", cmdexec.Empty{})
	if s.current() != work || work.fileBody.Model() != body || len(r.Tasks) != 0 {
		t.Fatal("frozen visit re-read a loaded working page", len(r.Tasks))
	}
}
