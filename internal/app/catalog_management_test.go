package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"

	"github.com/egoist/mygo/ui"
)

func catalogRun(t *testing.T, a *App, id string, args map[string]any) cmdexec.Result {
	t.Helper()
	raw, _ := json.Marshal(args)
	result := a.ExecuteUICommand(a.pageCommandRequest(id, string(raw)))
	if result.Error != nil || result.Status == "failed" {
		t.Fatalf("%s: %+v", id, result)
	}
	return result
}
func TestCatalogManagementOfflineMetadataProfilesAndDetachedDraft(t *testing.T) {
	a, s, _ := operationFixture(t)
	a.prefs.RecentRepos = []string{"/repo", "/other"}
	a.save()
	catalogLoadForTest(t, a)
	a.syncCatalog(s.repo)
	ref, _ := a.catalog.Store().Snapshot().Resolve("/repo")
	a.openQueue = []string{"/pending-restore"}
	if result := a.ExecuteUICommand(a.pageCommandRequest("catalog.close", `{"repository":"/repo"}`)); result.Error == nil || a.sessions.Len() != 1 || len(a.openQueue) != 1 {
		t.Fatal("close discarded pending restoration", result)
	}
	a.openQueue = nil
	catalogRun(t, a, "catalog.edit", map[string]any{"repository": ref.EntryID, "name": "My Repo", "group": "Work", "favorite": true})
	if repoName(s) != "My Repo" {
		t.Fatal("tab name not synchronized")
	}
	catalogRun(t, a, "catalog.filter", map[string]any{"query": "My", "mode": "favorites", "sort": "name"})
	if entries := catalogEntries(a); len(entries) != 1 || entries[0].ID != ref.EntryID {
		t.Fatal(entries)
	}
	catalogRun(t, a, "catalog.draft", map[string]any{"repository": ref.EntryID, "name": "Unsubmitted", "group": ""})
	state := a.UIState()
	state.Catalog.Panel.Drafts[ref.SourceID].Name = "mutated"
	if shownCatalog(a).Drafts[ref.SourceID].Name != "Unsubmitted" {
		t.Fatal("query aliased draft")
	}
	catalogRun(t, a, "catalog.edit", map[string]any{"repository": ref.EntryID, "group": ""})
	_, e, source, _ := a.catalog.Store().Snapshot().Lookup(ref.EntryID)
	if e.Group != "" || e.Name != "My Repo" {
		t.Fatal(e)
	}
	// A source-local execution survives legacy sync; another source keeps app default.
	if err := a.catalogUpdate(func(c *repocatalog.Catalog) error {
		p := repocatalog.ExecutionProfile{Backend: repocatalog.LocalGit, Adapter: "local", Git: "/custom/git"}
		p.ID = repocatalog.ExecutionID(p)
		c.Executions[p.ID] = p
		_, err := c.Manage(ref.EntryID, nil, nil, nil, p.ID, nil)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	a.prefs.GitExecutable = "/app/git"
	a.syncCatalog(s.repo)
	if a.executionForLocation("/repo").Executable != "/custom/git" || a.executionForLocation("/other").Executable != "/app/git" {
		t.Fatal("profile overwritten/leaked", source)
	}
	a.taskSourceID = ref.SourceID
	a.taskExecutor = &gitread.Executor{Executable: "/captured/git"}
	if a.executionForLocation("/repo").Executable != "/captured/git" || a.executionForLocation("/other").Executable != "/app/git" {
		t.Fatal("continuation crossed sources")
	}
}
func TestCatalogCloseArchiveRecoveryAndDraftsDoNotReplay(t *testing.T) {
	a, s, p := operationFixture(t)
	a.prefs.RecentRepos = []string{"/repo"}
	a.save()
	catalogLoadForTest(t, a)
	a.syncCatalog(s.repo)
	ref, _ := a.catalog.Store().Snapshot().Resolve("/repo")
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted search"))
	p.installPageState(p.WithPath("remember.go"))
	catalogRun(t, a, "catalog.draft", map[string]any{"repository": "new", "path": "/never/probe", "git": "/bad/candidate", "name": "unfinished"})
	catalogRun(t, a, "catalog.filter", map[string]any{"query": "keep input", "mode": "all"})
	catalogRun(t, a, "catalog.remove", map[string]any{"repository": ref.EntryID})
	if a.sessions.Len() != 0 {
		t.Fatal("archive did not close")
	}
	saved, ok := a.catalogReading(ref)
	if !ok || saved.Pages[0].Inputs.Text != "unsubmitted search" {
		t.Fatal("closed reading lost", saved)
	}
	if result := a.ExecuteUICommand(a.pageCommandRequest("repo.open", `{"path":"/repo"}`)); result.Error == nil {
		t.Fatal("archived repo opened")
	}
	catalogRun(t, a, "catalog.restore", map[string]any{"repository": ref.EntryID})
	if a.sessions.Len() != 0 {
		t.Fatal("restore replayed open")
	}
	setCatalogOpen(a, true)
	if err := a.checkpoint(true); err != nil {
		t.Fatal(err)
	}
	a.catalog.Store().Close()
	a.resume.store.Close()
	b := &App{}
	b.load()
	catalogLoadForTest(t, b)
	b.restorePanels()
	if !shownCatalog(b).Open || shownCatalog(b).Query != "keep input" || shownCatalog(b).Drafts["new"].Git != "/bad/candidate" || b.catalog.Slot().Busy || b.openJob.Busy {
		t.Fatal("draft restore replayed/lost")
	}
	if _, ok := b.catalogReading(ref); !ok {
		t.Fatal("reading not persisted")
	}
	// A crash between archive commit and closing session: catalog wins at startup.
	b.prefs.OpenSessions = []savedSession{saved}
	yes := true
	if err := b.catalogUpdate(func(c *repocatalog.Catalog) error {
		_, err := c.Manage(ref.EntryID, nil, nil, nil, "", &yes)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	b.catalogPrepareRestore()
	if len(b.prefs.OpenSessions) != 0 {
		t.Fatal("archived startup session resurrected")
	}
}
func TestCatalogRealGitRegistrationConfigFailureAndReopen(t *testing.T) {
	a, p, wait := readingFixture(t)
	catalogLoadForTest(t, a)
	a.syncCatalog(p.repo)
	t.Cleanup(func() {
		a.catalog.Slot().Stop()
		for _, s := range a.sessions.All() {
			s.stop()
		}
	})
	run := func(id string, args map[string]any) cmdexec.Result {
		t.Helper()
		raw, _ := json.Marshal(args)
		return wait(a.ExecuteUICommand(a.pageCommandRequest(id, string(raw))))
	}
	result := run("catalog.add", map[string]any{"kind": "local-git", "path": p.repo.Path, "name": "Fixture", "favorite": true, "git": "git"})
	if result.Status != "completed" {
		t.Fatal(result)
	}
	c := a.catalog.Store().Snapshot()
	ref, _ := c.Resolve(p.repo.Path)
	_, e, source, _ := c.Lookup(ref.EntryID)
	if !e.Favorite || source.ExecutionID == repocatalog.LocalDefaultExecution || repoName(a.current()) != "Fixture" {
		t.Fatal(e, source)
	}
	before := a.catalog.Store().Snapshot()
	result = run("catalog.edit", map[string]any{"repository": ref.EntryID, "git": "/does/not/exist"})
	if result.Status != "failed" || a.catalog.Store().Snapshot().Revision != before.Revision || a.current().current() != p {
		t.Fatal("failed config modified state", result)
	}
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("keep reopening"))
	catalogRun(t, a, "catalog.close", map[string]any{"repository": ref.EntryID})
	result = run("catalog.activate", map[string]any{"repository": ref.EntryID})
	if result.Status != "completed" || a.current().current().timeline.Draft().Text() != "keep reopening" || len(a.sourceReadings.Capture()) != 0 {
		t.Fatal("reading reopen failed", result)
	}
	catalogRun(t, a, "catalog.close", map[string]any{"repository": ref.EntryID})
	latest, _ := a.catalogReading(ref)
	if latest.Pages[0].Inputs.Text != "keep reopening" {
		t.Fatal("stale saved reading won")
	}
}
func TestCatalogWorkspaceV1BackupAndNativeView(t *testing.T) {
	a, _, _ := operationFixture(t)
	os.MkdirAll(workspacePath(), 0700)
	raw := []byte(`{"Version":1,"Panels":{"PathInput":"original"}}`)
	if err := os.WriteFile(filepath.Join(workspacePath(), "session.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	catalogLoadForTest(t, a)
	a.restorePanels()
	openCatalogWindow(t, a)
	a.refreshTheme()
	tt := ui.NewTester(a.view, 1100, 800)
	tt.Frame()
	tt.Frame()
	if err := a.checkpoint(true); err != nil {
		t.Fatal(err)
	}
	backups, _ := filepath.Glob(filepath.Join(workspacePath(), "schema-backups", "session-v1-*.json"))
	if len(backups) != 1 {
		t.Fatal(backups)
	}
	got, _ := os.ReadFile(backups[0])
	if !bytes.Equal(got, raw) {
		t.Fatal("original migration backup differs")
	}
}

func TestCatalogAsyncSaveConflictAndCancelKeepCatalog(t *testing.T) {
	for _, scenario := range []string{"conflict", "cancel"} {
		t.Run(scenario, func(t *testing.T) {
			a, p, wait := readingFixture(t)
			catalogLoadForTest(t, a)
			a.syncCatalog(p.repo)
			t.Cleanup(a.catalog.Slot().Stop)
			setCatalogOpen(a, true)
			raw, _ := json.Marshal(map[string]any{"kind": "local-git", "path": p.repo.Path, "name": "should not commit"})
			pending := a.ExecuteUICommand(a.pageCommandRequest("catalog.add", string(raw)))
			if pending.Status != "accepted" {
				t.Fatal(pending)
			}
			before := a.catalog.Store().Snapshot()
			if scenario == "conflict" {
				if err := a.catalogUpdate(func(c *repocatalog.Catalog) error { c.Sort = "name"; return nil }); err != nil {
					t.Fatal(err)
				}
			} else {
				catalogRun(t, a, "catalog.open", map[string]any{"visible": false})
			}
			result := wait(pending)
			if result.Status == "completed" {
				t.Fatal("stale/canceled save committed", result)
			}
			ref, _ := before.Resolve(p.repo.Path)
			_, entry, _, _ := a.catalog.Store().Snapshot().Lookup(ref.EntryID)
			if entry.Name == "should not commit" {
				t.Fatal("stale name applied")
			}
		})
	}
}
func TestCatalogSameSSHConnectionKeepsPerRepoPrograms(t *testing.T) {
	a, _, _ := operationFixture(t)
	ep := gitread.SSHConfig{Host: "same-host", Git: "/shared/git", Python: "python3"}
	a.prefs.SSHProfiles = map[string]gitread.SSHConfig{ep.ID(): ep}
	a.prefs.RecentRepos = []string{ep.Location("/one"), ep.Location("/two")}
	a.save()
	catalogLoadForTest(t, a)
	if err := a.catalogUpdate(func(c *repocatalog.Catalog) error {
		ref, _, _, err := c.Lookup(ep.Location("/one"))
		if err != nil {
			return err
		}
		p := repocatalog.ExecutionProfile{Backend: repocatalog.SSHGit, Adapter: "ssh-helper", Git: "/one/git", Python: "/one/python"}
		p.ID = repocatalog.ExecutionID(p)
		c.Executions[p.ID] = p
		_, err = c.Manage(ref.EntryID, nil, nil, nil, p.ID, nil)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	a.prefs.SSHProfiles[ep.ID()] = gitread.SSHConfig{Host: ep.Host, Git: "/legacy/new", Python: "python3"}
	a.syncCatalog(nil)
	one, two := a.executionForLocation(ep.Location("/one")), a.executionForLocation(ep.Location("/two"))
	if one.SSH.Git != "/one/git" || two.SSH.Git != "/shared/git" {
		t.Fatal("same connection programs leaked", one, two)
	}
}

func TestCatalogLayoutStartsAtTopAndAdaptsToNarrowWindow(t *testing.T) {
	a, s, _ := operationFixture(t)
	a.save()
	catalogLoadForTest(t, a)
	a.syncCatalog(s.repo)
	a.refreshTheme()
	openCatalogWindow(t, a)
	for _, width := range []float32{1100, 600} {
		tt := ui.NewTester(func(c *ui.Context) { a.beginKeyboardInputs(); a.catalogView(c) }, int(width), 800)
		tt.Frame()
		tt.Frame()
		title, ok := tt.Find("仓库管理")
		if !ok {
			t.Fatal("title")
		}
		row, ok := tt.Find("repo")
		if !ok || row.Y > title.Y+120 {
			t.Fatal("list vertically centered", width, title, row)
		}
		field, ok := tt.Find("仓库路径")
		if !ok || field.X < 0 || field.X+field.W > width || field.Y > title.Y+320 {
			t.Fatal("form overflow/centered", width, field)
		}
	}
}

func TestCatalogArchivedCommandOpenNeverProbes(t *testing.T) {
	a, s, _ := operationFixture(t)
	a.save()
	catalogLoadForTest(t, a)
	a.syncCatalog(s.repo)
	yes := true
	if err := a.catalogUpdate(func(c *repocatalog.Catalog) error { _, err := c.Manage("/repo", nil, nil, nil, "", &yes); return err }); err != nil {
		t.Fatal(err)
	}
	queue := make(chan func(), 4)
	a.uiPost = func(fn func()) { queue <- fn }
	r := a.ExecuteUICommand(a.pageCommandRequest("repo.open", `{"path":"/repo"}`))
	if r.Status != "rejected" || a.openJob.Busy || len(queue) != 0 || a.current() != s {
		t.Fatal("archived command bypassed admission", r)
	}
}
