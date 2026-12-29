package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
	"xggit/internal/feature/navigator"

	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
)

func rememberRecentPage(t *testing.T, a *App, p *page) navVisit {
	t.Helper()
	a.executeNavigator(navCandidate{Kind: "page", Owner: a.current(), Page: p, Common: p.repo.Identity(), Worktree: p.repo.Path, Title: p.Title()})
	if a.prefs.NavigatorRecent.Len() == 0 || a.prefs.NavigatorRecent.At(0).PageKind != p.Kind() {
		t.Fatal("page activation did not remember its target")
	}
	return a.prefs.NavigatorRecent.At(0)
}

func TestRecentPagesRealGitReopenReuseAndPersistence(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		for _, kind := range []string{"file", "blame"} {
			t.Run(format+"/"+kind, func(t *testing.T) {
				a, origin, wait := readingFixture(t, format)
				rev := origin.CommitID()
				command := "file.history"
				if kind == "blame" {
					command = "file.blame"
				}
				readRun(t, a, wait, command, tabExample{Revision: rev, Path: "other.txt"})
				p := a.current().current()
				visit := rememberRecentPage(t, a, p)
				id := navigator.RecordID(visit)
				s := a.current()
				closePageForTest(t, a, s)
				if s.current() != origin {
					t.Fatal("close did not return to origin")
				}
				// A prefs round trip preserves the stable target without opening it.
				data, err := json.Marshal(a.prefs.NavigatorRecent)
				if err != nil {
					t.Fatal(err)
				}
				a.prefs.NavigatorRecent = navRecents{}
				if err = json.Unmarshal(data, &a.prefs.NavigatorRecent); err != nil {
					t.Fatal(err)
				}
				before := s.pages.Len()
				states := a.UIState().Repositories[0].RecentPages
				if len(states) != 1 || states[0].ID != id || states[0].Disabled != "" || states[0].PageID != "" || s.pages.Len() != before {
					t.Fatal("query/prefs restore changed pages or lost target", states)
				}
				matches := []navCandidate{}
				for _, c := range a.navigatorSources() {
					if c.RecentID == id {
						matches = append(matches, c)
					}
				}
				if len(matches) != 1 || matches[0].Disabled != "" || !matches[0].Recent {
					t.Fatal("bookmark and recent page did not merge", matches)
				}
				a.executeNavigator(matches[0])
				request := a.commands.LatestID()
				accepted, _ := a.UICommandResult(request)
				if accepted.CommandID != "navigation.recent.open" || accepted.Status != "accepted" || s.current() != origin || s.pages.Len() != before {
					t.Fatal("candidate bypassed command or published before reading", accepted)
				}
				if got := wait(accepted); got.Status != "completed" {
					t.Fatal(got)
				}
				p = s.current()
				if string(p.Kind()) != kind || pageIdentityFor(p).Key != rev || p.timeline.Query().Path != "other.txt" || s.pages.Len() != before+1 {
					t.Fatal("reopened another target", p.Kind(), pageIdentityFor(p).Key, p.timeline.Query().Path)
				}
				if kind == "blame" && (len(p.blame.Lines()) != 1 || p.blame.Lines()[0].OID != rev) || kind == "file" && (p.timeline.Len() != 2 || !p.hasDiff()) {
					t.Fatal("primary reading data missing")
				}
				// The same stable command reuses the page and keeps its reading.
				p.files = p.files.WithOptions(p.files.Options().WithFilter("unsubmitted filter"))
				readRun(t, a, wait, "navigation.recent.open", navigatorInput{Target: navigator.RecordID(a.prefs.NavigatorRecent.At(0))})
				if s.current() != p || s.pages.Len() != before+1 || p.files.Options().Filter() != "unsubmitted filter" {
					t.Fatal("reuse duplicated/reset the page")
				}
			})
		}
	}
}

func TestRecentPagesKindsAnchorAndInvalidSource(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a := navFixture()
	s := a.current()
	id := strings.Repeat("a", 40)
	file := navVisit{Common: s.repo.Identity(), Worktree: s.repo.Path, Kind: "page", PageKind: "file", Target: id, Path: "same.go", Label: "file"}
	blame := file
	blame.PageKind, blame.Label = "blame", "blame"
	a.prefs.NavigatorRecent = navigator.Records([]navVisit{file, blame})
	seen := map[string]bool{}
	for _, c := range a.navigatorSources() {
		if c.RecentID != "" {
			seen[c.ID] = true
		}
	}
	if len(seen) != 2 {
		t.Fatal("history and blame collided")
	}
	snapshot := a.UIState()
	token := snapshot.Token
	snapshot.Repositories[0].RecentPages[0].Path = "changed-copy"
	if a.UIState().Token != token || a.UIState().Repositories[0].RecentPages[0].Path != "same.go" {
		t.Fatal("recent state query aliases or mutates preferences")
	}
	p := newPage(s.repo, "file", "file")
	{
		nextQuery := p.timeline.Query()
		nextQuery.Tips, p.State, nextQuery.Path = []string{id}, p.WithRevision(strings.Repeat("b", 40)), file.Path
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	s.pages.Append(p)
	if pageIdentityFor(p).Key != id || recentPageMatch(s, file) != p {
		t.Fatal("selected commit replaced history anchor")
	}
	file.SourceID = "a-different-source"
	a.prefs.NavigatorRecent = navigator.Records([]navVisit{file})
	for _, c := range a.navigatorSources() {
		if c.RecentID == navigator.RecordID(file) && (c.Disabled == "" || c.Page != nil) {
			t.Fatal("source ownership bypassed through existing page", c)
		}
	}
	state := a.recentPageStates(s)[0]
	if state.Disabled == "" || state.PageID != "" {
		t.Fatal("query exposed an unrelated open page", state)
	}
	for _, invalid := range []string{"../same.go", "/same.go", ".", "dir/../same.go"} {
		bad := blame
		bad.Path = invalid
		a.prefs.NavigatorRecent = navigator.Records([]navVisit{bad})
		if _, err := a.recentPageVisit(s, navigator.RecordID(bad)); err == nil {
			t.Fatal("unsafe target accepted", invalid)
		}
	}
}

func TestRecentPagesFailureAndLateCompletionKeepOrigin(t *testing.T) {
	for _, mode := range []string{"missing", "missing-revision", "cancel", "switch-away-back", "reuse-current", "reuse-recent-current", "remove-record", "switch-source", "search-navigation", "undo", "redo", "background-origin"} {
		t.Run(mode, func(t *testing.T) {
			a, origin, wait := readingFixture(t)
			s := a.current()
			if mode == "reuse-recent-current" {
				readRun(t, a, wait, "file.blame", tabExample{Revision: s.repo.Head, Path: "other.txt"})
				origin = s.current()
			}
			v := navVisit{Common: s.repo.Identity(), Worktree: s.repo.Path, Kind: "page", PageKind: "blame", Target: s.repo.Head, Path: "other.txt", Label: "blame"}
			if mode == "missing" {
				v.Path = "absent.txt"
			}
			if mode == "missing-revision" {
				v.Target = strings.Repeat("e", 40)
			}
			a.prefs.NavigatorRecent = navigator.Records([]navVisit{v})
			if mode == "reuse-recent-current" {
				other := v
				v.Path = "README.md"
				a.prefs.NavigatorRecent = navigator.Records([]navVisit{v, other})
			}
			if mode == "undo" || mode == "redo" {
				ensureUndoStorage(t, a)
				// A valid filter-undo fixture isolates the navigation boundary;
				// undo production semantics have their own real-Git regressions.
				after := currentFilter(s, origin)
				before := after
				before.Query.Text = ""
				s.pushUndo(undoCommand{Stored: savedUndo{Kind: "filter", PageID: origin.ID(), Worktree: s.repo.Path, Before: before, After: after}})
				if mode == "redo" {
					readRun(t, a, wait, "history.undo", cmdexec.Empty{})
				}
			}
			if mode == "missing" || mode == "missing-revision" {
				r := wait(a.ExecuteUICommand(a.pageCommandRequest("navigation.recent.open", string(cmdexec.EncodeArgs(navigatorInput{Target: navigator.RecordID(v)})))))
				if r.Status != "failed" || s.current() != origin || s.pages.Len() != 1 || s.recentJob.Err == "" {
					t.Fatal("failure replaced origin", r)
				}
				return
			}
			queue := make(chan func(), 100)
			a.uiPost = func(fn func()) { queue <- fn }
			r := a.ExecuteUICommand(a.pageCommandRequest("navigation.recent.open", string(cmdexec.EncodeArgs(navigatorInput{Target: navigator.RecordID(v)}))))
			var callback func()
			select {
			case callback = <-queue:
			case <-time.After(10 * time.Second):
				t.Fatal("read did not complete")
			}
			switch mode {
			case "cancel":
				c := a.ExecuteUICommand(a.pageCommandRequest("page.cancel", `{}`))
				if c.Status != "completed" {
					t.Fatal(c)
				}
			case "switch-away-back":
				other := newPage(s.repo, "other", "compare")
				s.pages.Append(other)
				a.invokeCommand("page.activate", "test", cmdexec.Address{Page: s.pages.At(1).ID()})
				a.invokeCommand("page.activate", "test", cmdexec.Address{Page: s.pages.At(0).ID()})
			case "reuse-current":
				// Another successful navigation, even to the current page,
				// supersedes the pending opening.
				a.executeNavigator(navCandidate{Kind: "page", Owner: s, Page: origin, Common: s.repo.Identity(), Worktree: s.repo.Path})
			case "reuse-recent-current":
				other := a.prefs.NavigatorRecent.At(1)
				steering := a.ExecuteUICommand(a.pageCommandRequest("navigation.recent.open", string(cmdexec.EncodeArgs(navigatorInput{Target: navigator.RecordID(other)}))))
				if steering.Status != "completed" {
					t.Fatal(steering)
				}
			case "remove-record":
				a.prefs.NavigatorRecent = navRecents{}
			case "switch-source":
				s.repo = &gitread.Repo{Common: "/different/.git", Path: s.repo.Path}
			case "search-navigation", "undo", "redo":
				command, args := "search.navigate", navigatorInput{Direction: "next"}
				if mode == "undo" || mode == "redo" {
					command, args = "history."+mode, navigatorInput{}
				}
				steering := a.ExecuteUICommand(a.pageCommandRequest(command, string(cmdexec.EncodeArgs(args))))
				if steering.Status == "rejected" || steering.Status == "failed" {
					t.Fatal("steering fixture is not executable", steering)
				}
			case "background-origin":
				// An automatic origin load is not an explicit navigation.
				origin.installPageState(origin.WithPath("README.md"))
				origin.installPageState(origin.WithCommit(gitread.Commit{OID: strings.Repeat("b", 40)}))
			}
			before := s.pages.Len()
			callback()
			got, _ := a.UICommandResult(r.RequestID)
			if mode == "background-origin" {
				if got.Status != "completed" || s.current().Kind() != "blame" || s.pages.Len() != before+1 {
					t.Fatal("background loading vetoed navigation", got)
				}
			} else if got.Status != "canceled" || s.current() != origin || s.pages.Len() != before {
				t.Fatal("late read overrode a newer action", got)
			}
		})
	}
}
