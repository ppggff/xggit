package app

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	"xggit/internal/bookmark"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
	"xggit/internal/workspacenav"
)

func catalogLoadForTest(t *testing.T, a *App) {
	t.Helper()
	a.loadWorkspace()
	if a.resume.store != nil {
		t.Cleanup(a.resume.store.Close)
	}
	a.loadCatalog()
	if a.catalog.Store() != nil {
		t.Cleanup(a.catalog.Store().Close)
	}
	if a.catalog.Broken() != "" {
		t.Fatal(a.catalog.Broken())
	}
}

func TestCatalogMigrationKeepsThreeRepositoriesAndReadingInputs(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	p := defaults()
	p.GitExecutable = "/opt/git/bin/git"
	p.RecentRepos = []string{"/repos/sample-core", "/repos/sample-tools", "/repos/sample-workflows"}
	p.Stars["/repos/sample-core/.git"] = []bookmark.Bookmark{{Kind: "commit", Target: "fixed", Label: "saved"}}
	p.Recent["/repos/sample-core/.git"] = []bookmark.Bookmark{{Kind: "branch", Target: "main"}}
	settings, _ := json.Marshal(p)
	if err := os.WriteFile(prefPath(), settings, 0600); err != nil {
		t.Fatal(err)
	}
	saved := savedSession{Path: p.RecentRepos[0], Active: 2, SideFilter: "draft ref", Pages: []savedPage{
		{PageID: "history", Path: p.RecentRepos[0], Kind: "history", Title: "历史", Commit: "fixed", Inputs: &pageInputs{Text: "未提交搜索", FilterDraft: gitread.HistoryFilter{Path: "src/"}}, Reading: &pageReading{GraphX: 12}},
		{PageID: "outside", Path: p.RecentRepos[0], Kind: "revision", Title: "筛选外", Commit: "other"},
		{PageID: "work", Path: p.RecentRepos[0], Kind: "work", Title: "未提交"},
		{PageID: "blame", Path: p.RecentRepos[0], Kind: "blame", Title: "Blame", CurrentPath: "src/file.c", BlameLine: 9},
	}}
	w := workspaceState{Version: workspaceVersion, Sessions: []savedSession{saved, {Path: p.RecentRepos[1]}, {Path: p.RecentRepos[2]}}, ActiveRepo: saved.Path, Inputs: map[string]inputPosition{"page/history/search": {Anchor: 1, Caret: 3}}, Panels: savedPanels{Settings: true, AutoLimitText: "unfinished", PathInput: "another draft"}}
	if err := os.MkdirAll(workspacePath(), 0700); err != nil {
		t.Fatal(err)
	}
	workspace, _ := json.Marshal(w)
	if err := os.WriteFile(filepath.Join(workspacePath(), "session.json"), workspace, 0600); err != nil {
		t.Fatal(err)
	}
	a := &App{}
	a.load()
	catalogLoadForTest(t, a)
	legacyBefore, _ := json.Marshal(a.prefs)
	before := a.catalog.Store().Snapshot()
	r := &gitread.Repo{Path: saved.Path, Common: saved.Path + "/.git"}
	a.syncCatalog(r)
	if a.catalog.Broken() != "" {
		t.Fatal(a.catalog.Broken())
	}
	c := a.catalog.Store().Snapshot()
	if len(c.Entries) != 3 || len(before.Entries) != 4 {
		t.Fatal("discovery must merge common-key provisional entry", len(c.Entries), len(before.Entries))
	}
	ref, ok := c.Resolve(saved.Path)
	common, _ := c.Resolve(r.Identity())
	if !ok || ref != common || c.Entries[ref.EntryID].Name != "sample-core" {
		t.Fatal(ref, common)
	}
	legacyAfter, _ := json.Marshal(a.prefs)
	if !bytes.Equal(legacyBefore, legacyAfter) || !reflect.DeepEqual(a.prefs.OpenSessions, w.Sessions) {
		t.Fatal("migration changed legacy reading state")
	}
	for name, want := range map[string][]byte{"settings.json": settings, "session.json": workspace} {
		got, err := os.ReadFile(filepath.Join(filepath.Dir(prefPath()), "catalog-legacy-backup", name))
		if err != nil || !bytes.Equal(got, want) {
			t.Fatal("original backup differs", name, err)
		}
	}
	for name, want := range map[string][]byte{prefPath(): settings, filepath.Join(workspacePath(), "session.json"): workspace} {
		got, _ := os.ReadFile(name)
		if !bytes.Equal(got, want) {
			t.Fatal("migration rewrote source", name)
		}
	}
	a.startup = a.startup.WithSessions(a.prefs.OpenSessions)
	s := &session{repo: r, pages: workspacenav.Of(newPage(r, "历史", "history"))}
	a.restoreSession(s)
	if s.pages.Len() != 4 || s.pages.Index() != 2 || s.pages.At(0).timeline.Draft().Text() != "未提交搜索" || s.pages.At(3).restoreSnapshot().BlameLine != 9 || a.resume.panels.AutoLimitText != "unfinished" {
		t.Fatal("reading/input restoration changed")
	}
	a.catalog.Store().Close()
	a.resume.store.Close()
	b := &App{}
	b.load()
	catalogLoadForTest(t, b)
	if after := b.catalog.Store().Snapshot(); !reflect.DeepEqual(c, after) {
		t.Fatal("restart migration changed stable IDs or revision")
	}
}

func TestCatalogSSHAndLocalConfigsStayDistinctAndStateCommandDetached(t *testing.T) {
	a, s, _ := operationFixture(t)
	ep := gitread.SSHConfig{Host: "test-host", User: "dev", Port: 2222, Git: "/remote/bin/git", Python: "/remote/bin/python3"}
	a.prefs.GitExecutable = "/local/bin/git"
	a.prefs.SSHProfiles = map[string]gitread.SSHConfig{ep.ID(): ep}
	a.prefs.RecentRepos = []string{s.repo.Location(), ep.Location("/repo")}
	a.save()
	catalogLoadForTest(t, a)
	a.syncCatalog(s.repo)
	before := a.UIState()
	if before.Repositories[0].EntryID == "" || before.Repositories[0].SourceID == "" || before.Repositories[0].Provider != "local-git" {
		t.Fatal("missing stable query identity")
	}
	c := before.Catalog.Data
	local, _ := c.Resolve("/repo")
	remote, _ := c.Resolve(ep.Location("/repo"))
	if local == remote || c.Executions[repocatalog.LocalDefaultExecution].Git != "/local/bin/git" {
		t.Fatal("config/identity collision")
	}
	so := c.Entries[remote.EntryID].Sources[remote.SourceID]
	if c.Executions[so.ExecutionID].Git != ep.Git || c.Connections[so.SSH.ConnectionID].Port != ep.Port {
		t.Fatal("remote programs or connection lost")
	}
	result := a.ExecuteUICommand(a.pageCommandRequest("ui.state", "{}"))
	data, _ := json.Marshal(result)
	if !bytes.Contains(data, []byte(local.EntryID)) || len(a.UICommands()) != len(commandDefinitions()) {
		t.Fatal("state command missing catalog or registered command declarations")
	}
	mutated := a.UIState()
	v := mutated.Catalog.Data.Entries[local.EntryID]
	source := v.Sources[local.SourceID]
	source.Local.Path = "/changed"
	delete(mutated.Catalog.Data.Aliases, "/repo")
	if after := a.UIState(); after.Token != before.Token {
		t.Fatal("returned catalog aliases application state")
	}
}

func TestCatalogMigrationGuardsInvalidFilesAndBusyWorkspace(t *testing.T) {
	for _, scenario := range []string{"unknown-catalog", "broken-settings", "busy-workspace"} {
		t.Run(scenario, func(t *testing.T) {
			a, _, _ := operationFixture(t)
			a.prefs.RecentRepos = []string{"/offline/repository"}
			a.save()
			a.loadWorkspace()
			defer a.resume.store.Close()
			name := filepath.Join(filepath.Dir(prefPath()), "catalog.json")
			raw := []byte(`{"version":999}`)
			switch scenario {
			case "unknown-catalog":
				if err := os.WriteFile(name, raw, 0600); err != nil {
					t.Fatal(err)
				}
			case "broken-settings":
				if err := os.WriteFile(prefPath(), []byte(`{broken`), 0600); err != nil {
					t.Fatal(err)
				}
			case "busy-workspace":
				a.loadWorkspace()
				if !a.resume.blocked {
					t.Fatal("second workspace writer permitted")
				}
			}
			a.loadCatalog()
			if a.catalog.Store() != nil || a.catalog.Broken() == "" || a.UIState().Catalog.Available {
				t.Fatal("unsafe migration allowed")
			}
			got, err := os.ReadFile(name)
			if scenario == "unknown-catalog" && (err != nil || !bytes.Equal(got, raw)) {
				t.Fatal("unsupported catalog overwritten")
			}
			if scenario != "unknown-catalog" && !os.IsNotExist(err) {
				t.Fatal("catalog created despite migration guard")
			}
		})
	}
}

func TestCatalogRealGitLinkedWorktreeObservation(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.sessions = workspacenav.Tabs[*session]{}
	dir := t.TempDir()
	repo, linked := filepath.Join(dir, "repo"), filepath.Join(dir, "linked")
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git fixture: %v: %s", err, out)
		}
	}
	git("init", "-q", repo)
	git("-C", repo, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-qm", "fixture")
	git("-C", repo, "worktree", "add", "-q", "-b", "linked", linked)
	a.prefs.RecentRepos = []string{repo, linked}
	a.save()
	catalogLoadForTest(t, a)
	if len(a.catalog.Store().Snapshot().Entries) != 2 {
		t.Fatal("unproven paths merged")
	}
	for _, location := range []string{repo, linked} {
		r, err := gitread.Open(context.Background(), location)
		if err != nil {
			t.Fatal(err)
		}
		a.syncCatalog(r, location)
		if a.catalog.Broken() != "" {
			t.Fatal(a.catalog.Broken())
		}
	}
	c := a.catalog.Store().Snapshot()
	base, _ := c.Resolve(repo)
	worktree, _ := c.Resolve(linked)
	if base != worktree || len(c.Entries) != 1 {
		t.Fatal("actual Git common identity did not merge worktrees")
	}
}

// Opt-in: copy live JSON into a test-owned directory. No live locks, probes or writes.
func TestCatalogCurrentStateCopyMigration(t *testing.T) {
	source := os.Getenv("XGGIT_CATALOG_SOURCE_STATE_DIR")
	if source == "" {
		t.Skip("opt-in current-state copy")
	}
	target := t.TempDir()
	t.Setenv("XGGIT_STATE_DIR", target)
	for _, name := range []string{"settings.json", "workspace/session.json"} {
		data, err := os.ReadFile(filepath.Join(source, name))
		if err != nil {
			t.Fatal(err)
		}
		dest := filepath.Join(target, name)
		if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dest, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	a := &App{}
	a.load()
	catalogLoadForTest(t, a)
	prefsBefore, _ := json.Marshal(a.prefs)
	panelsBefore, _ := json.Marshal(a.resume.panels)
	c := a.catalog.Store().Snapshot()
	for _, saved := range a.prefs.OpenSessions {
		if _, ok := c.Resolve(saved.Path); !ok {
			t.Fatal("current session missing from imported catalog")
		}
	}
	input, err := a.catalogLegacySnapshot(nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.catalog.Store().Update(c.Revision, nil, func(c *repocatalog.Catalog) error { return c.ImportLegacy(input) }); err != nil {
		t.Fatal(err)
	}
	if got := a.catalog.Store().Snapshot(); !reflect.DeepEqual(got, c) {
		t.Fatal("current-state import not idempotent")
	}
	verified := 0
	if os.Getenv("XGGIT_CATALOG_VERIFY_LOCAL") == "1" {
		for _, saved := range a.prefs.OpenSessions {
			ep, _, err := gitread.ParseLocation(saved.Path)
			if err != nil {
				t.Fatal(err)
			}
			if ep.Host != "" {
				continue
			}
			r, err := gitread.Open(context.Background(), saved.Path)
			if err != nil {
				t.Fatal(err)
			}
			a.syncCatalog(r, saved.Path)
			if a.catalog.Broken() != "" {
				t.Fatal(a.catalog.Broken())
			}
			verified++
		}
	}
	prefsAfter, _ := json.Marshal(a.prefs)
	panelsAfter, _ := json.Marshal(a.resume.panels)
	if !bytes.Equal(prefsBefore, prefsAfter) || !bytes.Equal(panelsBefore, panelsAfter) {
		t.Fatal("migration changed current reading/drafts")
	}
	c = a.catalog.Store().Snapshot()
	t.Logf("copied state: %d open repositories, %d catalog entries, %d aliases, %d real local Git observations; reading/drafts unchanged", len(a.prefs.OpenSessions), len(c.Entries), len(c.Aliases), verified)
}

func TestCatalogMigrationRetryKeepsOriginalBackupAndUpgradeBytes(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.prefs.GitExecutable = "invalid-relative-path"
	a.save()
	original, err := os.ReadFile(prefPath())
	if err != nil {
		t.Fatal(err)
	}
	a.loadWorkspace()
	defer a.resume.store.Close()
	a.loadCatalog()
	if a.catalog.Store() == nil || a.catalog.Broken() == "" {
		t.Fatal("invalid input accepted")
	}
	defer a.catalog.Store().Close()
	a.prefs.GitExecutable = ""
	a.save()
	a.syncCatalog(nil)
	if a.catalog.Broken() != "" || a.error != "" {
		t.Fatal(a.catalog.Broken())
	}
	a.catalogFailure(os.ErrPermission)
	a.error = "a newer unrelated error"
	a.syncCatalog(nil)
	if a.catalog.Broken() != "" || a.error != "a newer unrelated error" {
		t.Fatal("recovery cleared another module's error")
	}
	got, err := os.ReadFile(filepath.Join(filepath.Dir(prefPath()), "catalog-legacy-backup", "settings.json"))
	if err != nil || !bytes.Equal(got, original) {
		t.Fatal("retry replaced initial migration input backup", err)
	}
	// An upgrade must back up uninterpreted catalog bytes, rather than the last
	// successfully decoded snapshot. Test only in this isolated state directory.
	raw := []byte(`{"version":999,"unknown":"keep"}`)
	if err := os.WriteFile(filepath.Join(filepath.Dir(prefPath()), "catalog.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err := a.checkpoint(true); err != nil {
		t.Fatal(err)
	}
	files, err := a.captureUpdateStateFiles()
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if file.Path == "catalog.json" {
			if !file.Exists || !bytes.Equal(file.Data, raw) {
				t.Fatal("upgrade changed catalog bytes")
			}
			return
		}
	}
	t.Fatal("catalog not included in upgrade backup")
}
