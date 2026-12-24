package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/browse"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"

	"github.com/egoist/mygo/ui"
)

func TestRepositoryBrowserLocalAndSavedSSH(t *testing.T) {
	a, repo, wait := appSSHFixture(t)
	root := filepath.Dir(repo)
	t.Setenv("HOME", root)
	for _, name := range []string{".hidden", "Other"} {
		if err := os.Mkdir(filepath.Join(root, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "ordinary-file"), []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(repo, filepath.Join(root, "Link to repo")); err != nil {
		t.Fatal(err)
	}
	const older, newer = 1560000000, 1600000000
	for name, stamp := range map[string]int64{"Other": older, "repository": newer} {
		modified := time.Unix(stamp, 0)
		if err := os.Chtimes(filepath.Join(root, name), modified, modified); err != nil {
			t.Fatal(err)
		}
	}
	cfg := gitread.SSHConfig{Host: "host-a", User: "dev", Adapter: "ssh-native"}
	a.prefs.SSHProfiles = map[string]gitread.SSHConfig{cfg.ID(): cfg}
	run := func(id string, args cmdexec.Args) cmdexec.Result {
		t.Helper()
		r := a.ExecuteUICommand(a.pageCommandRequest(id, string(cmdexec.EncodeArgs(args))))
		if r.Status == "accepted" {
			r = wait(r.RequestID)
		}
		if r.Status != "completed" {
			t.Fatalf("%s %s: %s: %v", id, args.Mode, r.Status, r.Error)
		}
		return r
	}
	run("repo.open", cmdexec.Args{})
	state := a.browse.Report(a.browseHost())
	if state.Source != "local" || state.Path != root || state.Busy || slices.Contains(state.Names, ".hidden") || slices.Contains(state.Names, "ordinary-file") {
		t.Fatalf("initial local directory: %+v", state)
	}
	checkMetadata := func(state browse.Report) {
		t.Helper()
		if !slices.ContainsFunc(state.Entries, func(e gitread.RepositoryDirectory) bool { return e.Name == "repository" && e.Modified == newer }) ||
			!slices.ContainsFunc(state.Entries, func(e gitread.RepositoryDirectory) bool { return e.Name == "Other" && e.Modified == older }) ||
			!slices.ContainsFunc(state.Entries, func(e gitread.RepositoryDirectory) bool { return e.Name == "Link to repo" && e.Symlink }) {
			t.Fatalf("missing or misaligned directory metadata: %+v", state.Entries)
		}
	}
	checkMetadata(state)
	tt := ui.NewTester(a.browseView, 800, 650)
	tt.SetLocale("en")
	if !tt.HasText("Other") || !tt.HasText("repository") || !tt.HasText("Local") {
		t.Fatal("local folders or source are missing from browser")
	}
	if err := tt.Click("Filter folders by name"); err != nil {
		t.Fatal(err)
	}
	tt.Type("REPOS")
	if !slices.Equal(a.browse.Report(a.browseHost()).Names, []string{"repository"}) || a.browse.Report(a.browseHost()).Token != state.Token {
		t.Fatal("filter failed to narrow the loaded list without restarting the read", a.browse.Report(a.browseHost()))
	}
	run("repo.browse", cmdexec.Args{Mode: "filter", Value: ""})
	if err := tt.Click("Show hidden folders"); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(a.browse.Report(a.browseHost()).Names, ".hidden") {
		t.Fatal("hidden folders did not become visible")
	}
	if err := tt.Click("Sort folders"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Newest modified first"); err != nil {
		t.Fatal(err)
	}
	sorted := a.browse.Report(a.browseHost())
	if sorted.Sort != "modified-desc" || slices.Index(sorted.Names, "repository") >= slices.Index(sorted.Names, "Other") || sorted.Token != state.Token {
		t.Fatalf("modification sorting did not reorder the loaded directory: %+v", sorted)
	}
	run("repo.browse", cmdexec.Args{Mode: "enter", Target: "Other"})
	if a.browse.Report(a.browseHost()).Path != filepath.Join(root, "Other") {
		t.Fatal("could not enter folder", a.browse.Report(a.browseHost()).Path)
	}
	if !slices.Equal(a.browse.Report(a.browseHost()).History, []string{filepath.Join(root, "Other"), root}) {
		t.Fatal("history did not record successful visits in order", a.browse.Report(a.browseHost()).History)
	}
	tt.Frame()
	if !tt.HasText("..") {
		t.Fatal("parent directory is missing from the list")
	}
	run("repo.browse", cmdexec.Args{Mode: "select", Target: ".."})
	if _, ready := a.browse.Opening(a.browseHost()); ready {
		t.Fatal("parent row was offered as a repository to open")
	}
	tt.Frame()
	if err := tt.Click("Folder history"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(root); err != nil {
		t.Fatal(err)
	}
	if result := wait(a.commands.order[len(a.commands.order)-1]); result.Status != "completed" {
		t.Fatal(result.Error)
	}
	if a.browse.Report(a.browseHost()).Path != root {
		t.Fatal("could not go up", a.browse.Report(a.browseHost()).Path)
	}
	run("repo.browse", cmdexec.Args{Mode: "source", Target: cfg.ID()})
	remote := a.browse.Report(a.browseHost())
	wantRemoteRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	if remote.Source != cfg.ID() || remote.Path != wantRemoteRoot || !slices.Contains(remote.Names, "repository") {
		t.Fatalf("SSH-backed list: %+v", remote)
	}
	checkMetadata(remote)
	if !slices.Equal(remote.History, []string{wantRemoteRoot}) || remote.Sort != "modified-desc" {
		t.Fatal("switching to SSH leaked local history or reset the active sort", remote.History, remote.Sort)
	}
	run("repo.browse", cmdexec.Args{Mode: "select", Target: "repository"})
	opening, ready := a.browse.Opening(a.browseHost())
	id := opening.Command
	args := cmdexec.Args{Path: opening.Path, ProjectionToken: opening.Token, Host: opening.Host, User: opening.User, Port: opening.Port, Git: opening.Git, Python: opening.Python, Adapter: opening.Adapter}
	if !ready || id != "repo.ssh.open" || args.Host != cfg.Host || filepath.Base(args.Path) != "repository" {
		t.Fatalf("SSH selection: %s %+v", id, args)
	}
	run(id, args)
	if a.browse.State.Open() || a.current() == nil || a.current().repo.Endpoint.Host != cfg.Host {
		t.Fatal("browser did not hand off the selected SSH repository")
	}
	run("repo.open", cmdexec.Args{})
	if a.browse.Report(a.browseHost()).Source != "local" || a.browse.Report(a.browseHost()).Query != "" || a.browse.Report(a.browseHost()).ShowHidden {
		t.Fatal("reopening restored temporary browsing state", a.browse.Report(a.browseHost()))
	}
	if state := a.browse.Report(a.browseHost()); state.Sort != "name-asc" || !slices.Equal(state.History, []string{root, filepath.Join(root, "Other")}) {
		t.Fatal("reopening reset history or retained the old temporary sort", state.Sort, state.History)
	}
	var restored App
	restored.load()
	visits := func(source string) []string {
		var paths []string
		for _, v := range restored.prefs.RepositoryBrowserHistory {
			if v.Source == source {
				paths = append(paths, v.Path)
			}
		}
		return paths
	}
	if !slices.Equal(visits("local"), []string{root, filepath.Join(root, "Other")}) || !slices.Equal(visits(cfg.ID()), []string{wantRemoteRoot}) || restored.browse.State.Open() {
		t.Fatal("saving and loading preferences did not restore separate histories")
	}
	stale := a.ExecuteUICommand(a.pageCommandRequest("repo.browse", string(cmdexec.EncodeArgs(cmdexec.Args{Mode: "filter", Value: "old", ProjectionToken: remote.Token}))))
	if stale.Status == "completed" || a.browse.Report(a.browseHost()).Query != "" {
		t.Fatal("old browser token reached a reopened window")
	}
	run("repo.browse", cmdexec.Args{Mode: "close"})
	if a.browse.State.Open() || !strings.HasPrefix(a.current().repo.Location(), "ssh://") {
		t.Fatal("closing browser changed the open SSH repository")
	}
}

func TestRepositoryBrowserFillsOnlyTheOriginalCatalogDraft(t *testing.T) {
	a, repo, wait := appSSHFixture(t)
	root := filepath.Dir(repo)
	t.Setenv("HOME", root)
	catalogLoadForTest(t, a)
	if err := a.catalogUpdate(func(c *repocatalog.Catalog) error {
		c.Connections["remote"] = repocatalog.ConnectionProfile{ID: "remote", Name: "Remote", Host: "host-a", User: "dev"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	installCatalogPanelFixture(t, a)
	catalogRun(t, a, "catalog.select", map[string]any{"repository": "new"})
	catalogRun(t, a, "catalog.draft", map[string]any{"repository": "new", "name": "Unsubmitted name"})
	storeBefore := cmdkernel.Key(a.catalog.store.Snapshot())
	run := func(mode string, args cmdexec.Args) cmdexec.Result {
		t.Helper()
		args.Mode = mode
		result := a.ExecuteUICommand(a.pageCommandRequest("repo.browse", string(cmdexec.EncodeArgs(args))))
		if result.Status == "accepted" {
			result = wait(result.RequestID)
		}
		if result.Status != "completed" {
			t.Fatalf("%s: %s: %v", mode, result.Status, result.Error)
		}
		return result
	}
	tt := ui.NewTester(func(c *ui.Context) { a.catalogView(c); a.browseView(c) }, 1100, 830)
	tt.SetLocale("en")
	count := len(a.commands.order)
	if err := tt.Click("Browse…"); err != nil {
		t.Fatal(err)
	}
	if len(a.commands.order) == count {
		t.Fatal("Browse did not submit a command", a.error)
	}
	if result := wait(a.commands.order[len(a.commands.order)-1]); result.Status != "completed" || a.browse.Report(a.browseHost()).Catalog != "new" {
		t.Fatal("catalog path field did not launch the browser", result.CommandID, result.Status, result.Error)
	}
	run("select", cmdexec.Args{Target: "repository"})
	local := run("choose", cmdexec.Args{})
	_, draft := a.catalogDraftValue("new")
	if len(presentationFacts(local, "catalog.draft.applied")) != 1 || a.browse.State.Open() || draft.Path != repo || draft.Name != "Unsubmitted name" || draft.Kind != "local-git" {
		t.Fatal("local folder was not returned to its original draft", draft)
	}
	run("catalog", cmdexec.Args{Repository: "new"})
	run("source", cmdexec.Args{Target: "saved:remote"})
	run("select", cmdexec.Args{Target: "repository"})
	run("choose", cmdexec.Args{})
	_, draft = a.catalogDraftValue("new")
	if draft.Kind != "ssh-git" || draft.Connection != "remote" || draft.Host != "host-a" || filepath.Base(draft.Path) != "repository" || draft.Name != "Unsubmitted name" {
		t.Fatal("selected SSH source was not returned with its path", draft)
	}
	if cmdkernel.Key(a.catalog.store.Snapshot()) != storeBefore || a.sessions.Len() != 0 {
		t.Fatal("the chooser saved or opened a repository")
	}
	run("catalog", cmdexec.Args{Repository: "new"})
	if a.browse.Report(a.browseHost()).Source != "saved:remote" || a.browse.Report(a.browseHost()).Path != draft.Path {
		t.Fatal("browser did not start with the draft connection and folder")
	}
	catalogRun(t, a, "catalog.draft", map[string]any{"repository": "new", "name": "Edited while browsing"})
	rejected := a.ExecuteUICommand(a.pageCommandRequest("repo.browse", `{"mode":"choose"}`))
	if rejected.Status == "completed" {
		t.Fatal("stale picker altered a newer draft", rejected)
	}
	run("close", cmdexec.Args{})
	_, draft = a.catalogDraftValue("new")
	if draft.Name != "Edited while browsing" || a.browse.State.Open() {
		t.Fatal("closing a stale picker altered the current draft", draft)
	}
}
