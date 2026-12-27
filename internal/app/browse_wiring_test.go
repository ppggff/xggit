package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdexec"
	"xggit/internal/connectionui"
	"xggit/internal/connectionview"
	"xggit/internal/feature/browse"
	"xggit/internal/feature/catalog"
	"xggit/internal/gitread"
)

func TestBrowserStartsBesideTheLocalRepository(t *testing.T) {
	a, repo, wait := appSSHFixture(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	open := func(id string, args cmdexec.Payload) {
		t.Helper()
		r := a.ExecuteUICommand(a.pageCommandRequest(id, string(cmdexec.EncodeArgs(args))))
		if r.Status == "accepted" {
			r = wait(r.RequestID)
		}
		if r.Status != "completed" {
			t.Fatal(id, r.Status, r.Error)
		}
	}
	shown := func() string { return a.browse.Report(a.browseHost()).Path }
	beside, err := filepath.EvalSymlinks(filepath.Dir(repo))
	if err != nil {
		t.Fatal(err)
	}
	open("repo.open", sourceExample{Path: repo})
	open("repo.open", cmdexec.Empty{})
	if shown() != beside {
		t.Error("beside a local repository", shown())
	}
	open("repo.browse", browseExample{Mode: "close"})
	open("repo.ssh.open", sourceExample{Host: "host-a", Path: repo, Adapter: "ssh-native"})
	open("repo.open", cmdexec.Empty{})
	if shown() != home {
		t.Error("with a remote repository in front", shown())
	}

	session := a.browse.State.Session()
	open("repo.open", cmdexec.Empty{})
	if a.browse.State.Session() != session {
		t.Error("the open window started over")
	}
	open("repo.browse", browseExample{Mode: "close"})
	a.chooseJob = cmdexec.Slot{Busy: true}
	a.ExecuteUICommand(a.pageCommandRequest("repo.open", `{}`))
	if a.browse.State.Open() {
		t.Error("opened while another file is chosen")
	}
	a.chooseJob = cmdexec.Slot{}
}

func TestReportOfAnEarlierBrowserIsLeftOut(t *testing.T) {
	a, _, wait := appSSHFixture(t)
	t.Setenv("HOME", t.TempDir())
	r := a.ExecuteUICommand(a.pageCommandRequest("repo.open", `{}`))
	if r = wait(r.RequestID); r.Status != "completed" {
		t.Fatal(r.Status, r.Error)
	}
	var frame connectionview.Snapshot
	_ = ui.NewTester(func(c *ui.Context) { frame = a.browseFrame(c) }, 800, 650)
	auxiliaryRun(t, a, "repo.browse", browseExample{Mode: "close"})
	r = a.ExecuteUICommand(a.pageCommandRequest("repo.open", `{}`))
	wait(r.RequestID)
	roots := a.commands.Len()
	v := frame.Values()
	stale := connectionui.Report{Actions: []connectionui.Action{{Kind: connectionview.ActionKind(0), Source: "button", Scene: v.Scene, DraftToken: a.browse.Report(a.browseHost()).Token}}}
	if err := a.consumeBrowseReport(frame, stale); err != nil || a.commands.Len() != roots {
		t.Error("used a report of the closed window", err)
	}
}

func TestVisitsAreKeptOnlyAfterTheyAreSaved(t *testing.T) {
	a, _, _ := operationFixture(t)
	kept := []browse.Visit{{Source: "local", Path: "/kept"}}
	a.prefs.RepositoryBrowserHistory = kept
	install, err := browseSettings{a}.SaveVisits([]browse.Visit{{Source: "local", Path: "/new"}})
	if err != nil || a.prefs.RepositoryBrowserHistory[0] != kept[0] {
		t.Fatal("in use before the command has committed", err)
	}
	install()
	if a.prefs.RepositoryBrowserHistory[0].Path != "/new" {
		t.Fatal(a.prefs.RepositoryBrowserHistory)
	}
	if err := os.Remove(prefPath()); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(prefPath(), 0700); err != nil {
		t.Fatal(err)
	}
	if install, err := (browseSettings{a}).SaveVisits(kept); err == nil || install != nil {
		t.Fatal("a failure to save is not reported")
	}
}

func TestOnlyAnEditableDraftIsFilled(t *testing.T) {
	a, _, _ := draftCatalogFixture(t)
	openCatalogWindow(t, a)
	folders := catalogFolders{a}
	if _, ok := folders.Draft(); !ok {
		t.Fatal("the window edits a repository")
	}
	for name, change := range map[string]func(bool){
		"closed": func(on bool) { setCatalogOpen(a, !on) },
		"another section": func(on bool) {
			setCatalog(a, func(v *catalog.SavedWindow) { v.Section = map[bool]string{true: "connections"}[on] })
		},
		"verifying": func(on bool) { a.catalog.Slot().Busy = on },
	} {
		change(true)
		if _, ok := folders.Draft(); ok {
			t.Error("fills a draft while", name)
		}
		change(false)
	}
}

func TestFilledDraftKeepsProgramsOfTheSameKindOfSource(t *testing.T) {
	a, _, _ := draftCatalogFixture(t)
	openCatalogWindow(t, a)
	catalogRun(t, a, "catalog.select", map[string]any{"repository": "new"})
	catalogRun(t, a, "catalog.draft", map[string]any{"repository": "new", "kind": "local-git", "path": "/old", "git": "/my/git"})
	folders := catalogFolders{a}
	fill := func(choice browse.Choice) (catalog.Draft, int) {
		t.Helper()
		draft, ok := folders.Draft()
		if !ok {
			t.Fatal("no draft")
		}
		filling, err := folders.Fill(draft, choice)
		if err != nil {
			t.Fatal(err)
		}
		filling.Install()
		_, d := a.catalog.Draft("new")
		return d, len(filling.Effects)
	}
	if d, effects := fill(browse.Choice{Path: "/chosen"}); d.Path != "/chosen" || d.Git != "/my/git" || effects != 1 {
		t.Error("another folder of this computer", d.Path, d.Git, effects)
	}
	if _, effects := fill(browse.Choice{Path: "/chosen"}); effects != 0 {
		t.Error("the same folder is no change", effects)
	}
	server := gitread.SSHConfig{Host: "far", User: "me", Port: 2200, Git: "/far/git", Python: "/far/python"}
	if d, _ := fill(browse.Choice{Path: "/remote", Server: server}); d.Host != "far" || d.Port != "2200" || d.Git != "/far/git" || d.Python != "/far/python" {
		t.Errorf("%+v", d)
	}
	catalogRun(t, a, "catalog.draft", map[string]any{"repository": "new", "git": "/typed/git"})
	server.Port = 0
	if d, _ := fill(browse.Choice{Path: "/remote/2", Server: server}); d.Port != "" || d.Git != "/typed/git" {
		t.Errorf("%+v", d)
	}
}

func TestFoldersThatAreReadAreNamedInTheLogs(t *testing.T) {
	a, repo, wait := appSSHFixture(t)
	t.Setenv("HOME", t.TempDir())
	cfg := gitread.SSHConfig{Host: "host-a", User: "dev", Adapter: "ssh-native"}
	a.prefs.SSHProfiles = map[string]gitread.SSHConfig{cfg.ID(): cfg}
	wait(a.ExecuteUICommand(a.pageCommandRequest("repo.open", `{}`)).RequestID)
	auxiliaryRun(t, a, "repo.browse", browseExample{Mode: "address", Value: repo})
	for _, c := range []struct {
		args cmdexec.Payload
		want string
	}{
		{browseExample{Mode: "go"}, repo},
		{browseExample{Mode: "source", Target: cfg.ID()}, cfg.Location("")},
	} {
		r := a.ExecuteUICommand(a.pageCommandRequest("repo.browse", string(cmdexec.EncodeArgs(c.args))))
		if at := a.chooseJob.Location; r.Status != "accepted" || at != c.want {
			t.Errorf("%s %q, not %q", r.Status, at, c.want)
		}
		wait(r.RequestID)
	}
}

func TestFolderOfTheCatalogIsReadAsItsSource(t *testing.T) {
	a, p, ref, wait := catalogActivationFixture(t)
	t.Setenv("HOME", t.TempDir())
	wait(a.ExecuteUICommand(a.pageCommandRequest("repo.open", `{}`)))
	for folder, want := range map[string]string{p.repo.Path: ref.SourceID, filepath.Dir(p.repo.Path): ""} {
		auxiliaryRun(t, a, "repo.browse", browseExample{Mode: "address", Value: folder})
		r := wait(a.ExecuteUICommand(a.pageCommandRequest("repo.browse", `{"mode":"go"}`)))
		if r.Status != "completed" || len(r.Tasks) != 1 || r.Tasks[0].SourceID != want || a.chooseJob.SourceID != want {
			t.Errorf("%s read as %q, not %q: %+v", folder, a.chooseJob.SourceID, want, r)
		}
	}
}

func TestOnlyWhatTheBrowserShowsIsOpenedFromIt(t *testing.T) {
	a, repo, wait := appSSHFixture(t)
	t.Setenv("HOME", filepath.Dir(repo))
	run := func(id string, args cmdexec.Payload) cmdexec.Result {
		r := a.ExecuteUICommand(a.pageCommandRequest(id, string(cmdexec.EncodeArgs(args))))
		if r.Status == "accepted" {
			r = wait(r.RequestID)
		}
		return r
	}
	run("repo.open", cmdexec.Empty{})
	run("repo.browse", browseExample{Mode: "select", Target: filepath.Base(repo)})
	shown, ready := a.browse.Opening(a.browseHost())
	if !ready || shown.Command != "repo.open" {
		t.Fatal(shown, ready)
	}
	args := tabExample{Path: t.TempDir(), ProjectionToken: shown.Token}
	if r := run("repo.open", args); r.Status == "completed" || !a.browse.State.Open() || a.current() != nil {
		t.Fatal("opened a folder that is not the chosen one", r.Status)
	}
	args.Path = shown.Path
	if r := run("repo.open", args); r.Status != "completed" || a.browse.State.Open() || a.current() == nil {
		t.Fatal(r.Status, r.Error)
	}
}
