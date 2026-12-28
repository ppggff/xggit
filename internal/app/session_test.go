package app

import (
	"encoding/json"
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"
)

func TestSessionQueryRoundTrip(t *testing.T) {
	r := &gitread.Repo{Path: "/fixture", Common: "/fixture/.git"}
	p := newPage(r, "history", "history")
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("needle"))
	{
		nextQuery := p.timeline.Query()
		nextQuery.Path = "src"
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	{
		nextFolds := p.timeline.Folds()
		nextFolds["merge"] = true
		p.timeline = p.timeline.WithFolds(nextFolds)
	}
	s := &session{repo: r, pages: workspacenav.Of(p)}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	s.current().sidebar = s.current().sidebar.WithSort("名称")
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	s.current().timeline = s.current().timeline.WithIncluded(map[string]bool{"refs/heads/main": true})
	s.current().timeline = s.current().timeline.WithHidden(map[string]bool{})
	s.current().timeline = s.current().timeline.WithReferenceMode("selected")
	a := &App{sessions: workspacenav.Of(s), prefs: defaults()}
	a.captureSessions()
	b, e := json.Marshal(a.prefs)
	if e != nil {
		t.Fatal(e)
	}
	var loaded prefs
	if e = json.Unmarshal(b, &loaded); e != nil {
		t.Fatal(e)
	}
	fresh := &session{repo: r, pages: workspacenav.Of(newPage(r, "history", "history"))}
	a.startup = a.startup.WithSessions(loaded.OpenSessions)
	a.restoreSession(fresh)
	if fresh.pages.At(0).timeline.Draft().Text() != "needle" || fresh.pages.At(0).timeline.Query().Path != "src" || !fresh.pages.At(0).timeline.Folds()["merge"] || !fresh.current().timeline.Included()["refs/heads/main"] {
		t.Fatal("query state lost")
	}
}

func TestSavedPagesRetainVersionsAndWorktree(t *testing.T) {
	r := &gitread.Repo{Path: "/fixture", Common: "/fixture/.git"}
	main := newPage(r, "history", "history")
	other := &gitread.Repo{Path: "/other", Common: r.Common}
	p := newPage(other, "comparison", "compare")
	p.installPageState(p.WithComparison(gitread.Comparison{Old: "old", New: "new"}))
	p.installPageState(p.WithPath("src/renamed.go"))
	p.installPageState(p.WithSide(1))
	p.installPageState(p.WithMode(1))
	s := &session{repo: r, pages: workspacenav.Restore([]*page{main, p}, 1)}
	a := &App{sessions: workspacenav.Of(s), prefs: defaults()}
	a.captureSessions()
	// A saved page can point at another worktree without making that
	// worktree the owner of the whole session.
	only := newPage(other, "history", "history")
	peer := &session{repo: other, pages: workspacenav.Of(only)}
	a.restoreSession(peer, a.prefs.OpenSessions...)
	if peer.pages.Len() != 1 || peer.current() != only {
		t.Fatal("restored the parent session into a linked worktree")
	}
	fresh := &session{repo: r, pages: workspacenav.Of(newPage(r, "history", "history"))}
	a.startup = a.startup.WithSessions(a.prefs.OpenSessions)
	a.restoreSession(fresh)
	if fresh.pages.Index() != 1 || fresh.pages.Len() != 2 {
		t.Fatal("tab order lost")
	}
	v := fresh.pages.At(1).parkedReading()
	if v == nil || v.Path != "/other" || v.Comparison.Old != "old" || v.Comparison.New != "new" || v.CurrentPath != "src/renamed.go" || v.Side != 1 {
		t.Fatalf("identity lost: %+v", v)
	}
	// Saving again before an inactive page loads must not replace its worktree.
	a.sessions = workspacenav.Of(fresh)
	a.captureSessions()
	if a.prefs.OpenSessions[0].Pages[1].Path != "/other" {
		t.Fatal("unloaded page rebound")
	}
}

func TestRestoreSelectionAndExpandedDirectories(t *testing.T) {
	p := newPage(&gitread.Repo{Path: "/fixture"}, "history", "history")
	p.timeline = p.timeline.Adding("old")
	p.timeline = p.timeline.Adding("new")
	p.files = p.files.Opening("src")
	p.files = p.files.Opening("src/internal")
	p.installPageState(p.WithComparison(gitread.Comparison{Old: "old", New: "new"}))
	{
		updatedCommit := p.Commit()
		updatedCommit.OID = "new"
		p.installPageState(p.WithCommit(updatedCommit))
	}
	saved := capturePage(p)
	fresh := newPage(p.repo, p.Title(), p.Kind())
	applyPageInputs(fresh, saved)
	if fresh.timeline.Selected().Len() != 2 || !fresh.timeline.Selected().Has("old") || !fresh.timeline.Selected().Has("new") {
		t.Fatal("comparison selection lost")
	}
	if !fresh.files.Opened("src/internal") || fresh.Comparison().Old != "old" {
		t.Fatal("directory/comparison lost")
	}
}

func TestInactiveWorktreeHistorySurvivesRestart(t *testing.T) {
	r := &gitread.Repo{Path: "/main", Common: "/common"}
	main := newPage(r, "history", "history")
	secondary := newPage(&gitread.Repo{Path: "/secondary", Common: r.Common}, "history", "history")
	secondary.timeline = secondary.timeline.WithDraft(secondary.timeline.Draft().WithText("retained query"))
	a := &App{prefs: defaults(), sessions: workspacenav.Of(&session{repo: r, pages: workspacenav.Of(main), workPages: map[string]*page{r.Path: main, "/secondary": secondary}})}
	a.captureSessions()
	s := &session{repo: r, pages: workspacenav.Of(newPage(r, "history", "history"))}
	a.startup = a.startup.WithSessions(a.prefs.OpenSessions)
	a.restoreSession(s)
	if s.workPages["/secondary"] == nil || s.workPages["/secondary"].parkedReading().Path != "/secondary" || s.workPages["/secondary"].timeline.Draft().Text() != "retained query" {
		t.Fatal("inactive worktree state lost")
	}
}
