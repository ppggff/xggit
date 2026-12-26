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
	p.draft = p.draft.WithText("needle")
	p.query.Path = "src"
	p.folds["merge"] = true
	s := &session{repo: r, pages: workspacenav.Of(p)}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	s.current().sidebar = s.current().sidebar.WithSort("名称")
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	s.current().included = map[string]bool{"refs/heads/main": true}
	s.current().hidden = map[string]bool{}
	s.current().referenceMode = "selected"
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
	a.restore = loaded.OpenSessions
	a.restoreSession(fresh)
	if fresh.pages.At(0).draft.Text() != "needle" || fresh.pages.At(0).query.Path != "src" || !fresh.pages.At(0).folds["merge"] || !fresh.current().included["refs/heads/main"] {
		t.Fatal("query state lost")
	}
}

func TestSavedPagesRetainVersionsAndWorktree(t *testing.T) {
	r := &gitread.Repo{Path: "/fixture", Common: "/fixture/.git"}
	main := newPage(r, "history", "history")
	other := &gitread.Repo{Path: "/other", Common: r.Common}
	p := newPage(other, "comparison", "compare")
	p.Comparison = gitread.Comparison{Old: "old", New: "new"}
	p.currentPath = "src/renamed.go"
	p.Side = 1
	p.mode = 1
	s := &session{repo: r, pages: workspacenav.Restore([]*page{main, p}, 1)}
	a := &App{sessions: workspacenav.Of(s), prefs: defaults()}
	a.captureSessions()
	fresh := &session{repo: r, pages: workspacenav.Of(newPage(r, "history", "history"))}
	a.restore = a.prefs.OpenSessions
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
	p.selected.Add("old")
	p.selected.Add("new")
	p.files = p.files.Opening("src")
	p.files = p.files.Opening("src/internal")
	p.Comparison = gitread.Comparison{Old: "old", New: "new"}
	p.commit.OID = "new"
	saved := capturePage(p)
	fresh := newPage(p.repo, p.title, p.kind)
	applyPageInputs(fresh, saved)
	if fresh.selected.Len() != 2 || !fresh.selected.Has("old") || !fresh.selected.Has("new") {
		t.Fatal("comparison selection lost")
	}
	if !fresh.files.Opened("src/internal") || fresh.Comparison.Old != "old" {
		t.Fatal("directory/comparison lost")
	}
}

func TestInactiveWorktreeHistorySurvivesRestart(t *testing.T) {
	r := &gitread.Repo{Path: "/main", Common: "/common"}
	main := newPage(r, "history", "history")
	secondary := newPage(&gitread.Repo{Path: "/secondary", Common: r.Common}, "history", "history")
	secondary.draft = secondary.draft.WithText("retained query")
	a := &App{prefs: defaults(), sessions: workspacenav.Of(&session{repo: r, pages: workspacenav.Of(main), workPages: map[string]*page{r.Path: main, "/secondary": secondary}})}
	a.captureSessions()
	s := &session{repo: r, pages: workspacenav.Of(newPage(r, "history", "history"))}
	a.restore = a.prefs.OpenSessions
	a.restoreSession(s)
	if s.workPages["/secondary"] == nil || s.workPages["/secondary"].parkedReading().Path != "/secondary" || s.workPages["/secondary"].draft.Text() != "retained query" {
		t.Fatal("inactive worktree state lost")
	}
}
