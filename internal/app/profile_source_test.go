package app

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/feature/catalog"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"

	"github.com/egoist/mygo/ui"
)

func secondSourceRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, args := range [][]string{{"init", "-q", dir}, {"-C", dir, "-c", "user.name=Source", "-c", "user.email=source@example.test", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-qm", "Different source"}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	return dir
}
func profileRun(t *testing.T, a *App, wait func(cmdexec.Result) cmdexec.Result, id string, args map[string]any) cmdexec.Result {
	t.Helper()
	raw, _ := json.Marshal(args)
	return wait(a.ExecuteUICommand(a.pageCommandRequest(id, string(raw))))
}
func TestSourceSwitchRealGitReadingIsolationFailureAndReturn(t *testing.T) {
	a, p, wait := readingFixture(t)
	catalogLoadForTest(t, a)
	a.syncCatalog(p.repo)
	t.Cleanup(func() {
		a.catalog.Slot().Stop()
		for _, s := range a.sessions.All() {
			s.stop()
		}
	})
	c := a.catalog.Store().Snapshot()
	base, _ := c.Resolve(p.repo.Identity())
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("original draft"))
	original := a.current()
	target := secondSourceRepo(t)
	r := profileRun(t, a, wait, "repo.source.configure", map[string]any{"repository": base.EntryID, "path": target})
	if r.Status != "completed" {
		t.Fatal(r)
	}
	reconfigured := false
	for _, receipt := range r.Receipts {
		for _, effect := range receipt.Effects {
			if effect.Kind == "repository.reconfigured" && feature.LifecycleFact.In(effect.After).Location == a.current().repo.Location() {
				reconfigured = true
			}
		}
	}
	if !reconfigured || len(a.prefs.RecentRepos) == 0 || a.prefs.RecentRepos[0] != a.current().repo.Location() {
		t.Fatal("source replacement bypassed navigation receipts")
	}
	bookmarks := a.prefs.Recent[a.current().repo.Identity()]
	if len(bookmarks) == 0 || bookmarks[0].Target != a.current().current().CommitID() || bookmarks[0].Label != "Different source" {
		t.Fatal("source primary body bypassed navigation receipt", bookmarks)
	}
	c = a.catalog.Store().Snapshot()
	newRef, _ := c.Resolve(target)
	if newRef.EntryID != base.EntryID || newRef.SourceID == base.SourceID || a.sessions.Len() != 1 || a.current() == original || a.current().current().timeline.Draft().Text() != "" {
		t.Fatal("source state leaked", newRef)
	}
	saved, ok := a.catalogReading(base)
	if !ok || saved.Pages[0].Inputs.Text != "original draft" {
		t.Fatal("old reading lost")
	}
	if draft := draftOf(a, shownCatalog(a).Selected); draft.Path != target && draft.Path != a.current().repo.Path {
		t.Fatal("editor stayed on previous source", draft.Path)
	}
	current := a.current()
	revision := c.Revision
	r = profileRun(t, a, wait, "repo.source.configure", map[string]any{"repository": base.EntryID, "path": "/missing/source"})
	if r.Status != "failed" || a.current() != current || a.catalog.Store().Snapshot().Revision != revision {
		t.Fatal("invalid source replaced page", r)
	}
	r = profileRun(t, a, wait, "repo.source.select", map[string]any{"repository": base.EntryID, "target": base.SourceID})
	if r.Status != "completed" || a.current().current().timeline.Draft().Text() != "original draft" {
		t.Fatal("return did not restore", r)
	}
	if len(a.catalog.Store().Snapshot().Entries[base.EntryID].Sources) != 2 {
		t.Fatal("old source discarded")
	}
}
func TestSharedExecutionProfileCRUDAndSourceBinding(t *testing.T) {
	a, p, wait := readingFixture(t)
	catalogLoadForTest(t, a)
	a.syncCatalog(p.repo)
	t.Cleanup(a.catalog.Slot().Stop)
	r := profileRun(t, a, wait, "execution.configure", map[string]any{"name": "Shared Local", "kind": "local-git", "git": "git"})
	if r.Status != "completed" {
		t.Fatal(r)
	}
	id := a.connections.State.Check().Target
	ref, _ := a.catalog.Store().Snapshot().Resolve(p.repo.Identity())
	r = profileRun(t, a, wait, "repo.source.configure", map[string]any{"repository": ref.EntryID, "execution": id})
	if r.Status != "completed" {
		t.Fatal(r)
	}
	if got, ok := a.catalogExecutor(p.repo.Location()); !ok || got.Executable != "" {
		t.Fatal(got)
	}
	program, _ := exec.LookPath("git")
	r = profileRun(t, a, wait, "execution.configure", map[string]any{"target": id, "git": program})
	if r.Status != "completed" {
		t.Fatal(r)
	}
	if got, _ := a.catalogExecutor(p.repo.Location()); got.Executable != program {
		t.Fatal("profile not effective", got)
	}
	raw, _ := json.Marshal(map[string]any{"target": id})
	if r := a.ExecuteUICommand(a.pageCommandRequest("execution.remove", string(raw))); r.Error == nil {
		t.Fatal("referenced profile removed")
	}
	r = profileRun(t, a, wait, "execution.configure", map[string]any{"name": "Unused", "kind": "local-git"})
	if r.Status != "completed" {
		t.Fatal(r)
	}
	unused := a.connections.State.Check().Target
	catalogRun(t, a, "execution.remove", map[string]any{"target": unused})
	if _, exists := a.catalog.Store().Snapshot().Executions[unused]; exists {
		t.Fatal("unused profile not removed")
	}
	raw, _ = json.Marshal(map[string]any{"repository": ref.EntryID, "execution": "sh -c bad"})
	if r := a.ExecuteUICommand(a.pageCommandRequest("repo.source.configure", string(raw))); r.Error == nil {
		t.Fatal("profile ID interpreted as executable")
	}
}
func TestSourceChangeRecoveryAndProfileDraftNoReplay(t *testing.T) {
	a, s, p := operationFixture(t)
	a.save()
	catalogLoadForTest(t, a)
	a.syncCatalog(s.repo)
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("old source draft"))
	a.captureSessions()
	saved := a.prefs.OpenSessions[0]
	base, _ := a.catalog.Store().Snapshot().Resolve(s.repo.Identity())
	var selected repocatalog.Reference
	if err := a.catalogUpdate(func(c *repocatalog.Catalog) error {
		var err error
		selected, err = c.BindSource(base.EntryID, repocatalog.Source{Kind: repocatalog.LocalGit, Local: &repocatalog.LocalLocation{Path: "/new"}, ExecutionID: repocatalog.LocalDefaultExecution, CanonicalIdentity: "/new/.git", TargetObserved: true}, []string{"/new"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	a.prefs.OpenSessions = []savedSession{saved}
	a.prefs.ActiveRepo = saved.Path
	a.catalogPrepareRestore()
	if len(a.prefs.OpenSessions) != 1 || a.prefs.OpenSessions[0].Path != "/new" || a.prefs.OpenSessions[0].SourceID != selected.SourceID || a.prefs.ActiveRepo != "/new" {
		t.Fatal("interrupted switch reopened old target", a.prefs.OpenSessions)
	}
	if old, ok := a.catalogReading(base); !ok || old.Pages[0].Inputs.Text != "old source draft" {
		t.Fatal("old interrupted reading lost")
	}
	catalogRun(t, a, "catalog.section", map[string]any{"mode": "connections"})
	catalogRun(t, a, "catalog.profile.draft", map[string]any{"kind": "connection", "target": "new", "host": "incomplete-", "port": "22unfinished", "name": "Unsubmitted"})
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
	if shownCatalog(b).Section != "connections" || b.catalog.Profile("connection", "new").Port != "22unfinished" || b.catalog.Slot().Busy || b.connections.State.Check() != nil {
		t.Fatal("profile restore replayed/lost")
	}
	state := b.UIState()
	state.Catalog.Panel.ProfileDrafts["connection/new"].Host = "mutated"
	if b.catalog.Profile("connection", "new").Host == "mutated" {
		t.Fatal("profile query not detached")
	}
	b.refreshTheme()
	tt := ui.NewTester(b.view, 1100, 800)
	tt.Frame()
}
func TestSourceConfigureCancelAndConflictRetainOldPage(t *testing.T) {
	for _, scenario := range []string{"cancel", "conflict"} {
		t.Run(scenario, func(t *testing.T) {
			a, p, wait := readingFixture(t)
			catalogLoadForTest(t, a)
			a.syncCatalog(p.repo)
			t.Cleanup(a.catalog.Slot().Stop)
			ref, _ := a.catalog.Store().Snapshot().Resolve(p.repo.Identity())
			setCatalogOpen(a, true)
			original := a.current()
			target := secondSourceRepo(t)
			raw, _ := json.Marshal(map[string]any{"repository": ref.EntryID, "path": target})
			pending := a.ExecuteUICommand(a.pageCommandRequest("repo.source.configure", string(raw)))
			if pending.Status != "accepted" {
				t.Fatal(pending)
			}
			if scenario == "cancel" {
				catalogRun(t, a, "catalog.open", map[string]any{"visible": false})
			} else {
				if err := a.catalogUpdate(func(c *repocatalog.Catalog) error { c.Sort = "name"; return nil }); err != nil {
					t.Fatal(err)
				}
			}
			r := wait(pending)
			if r.Status == "completed" || a.current() != original || len(a.catalog.Store().Snapshot().Entries[ref.EntryID].Sources) != 1 {
				t.Fatal("late source switch applied", r)
			}
		})
	}
}
func TestRetainedSourceIdentityFailureDoesNotShowAnotherRepo(t *testing.T) {
	a, p, wait := readingFixture(t)
	catalogLoadForTest(t, a)
	a.syncCatalog(p.repo)
	t.Cleanup(a.catalog.Slot().Stop)
	base, _ := a.catalog.Store().Snapshot().Resolve(p.repo.Identity())
	originalPath := p.repo.Path
	target := secondSourceRepo(t)
	if r := profileRun(t, a, wait, "repo.source.configure", map[string]any{"repository": base.EntryID, "path": target}); r.Status != "completed" {
		t.Fatal(r)
	}
	moved := filepath.Join(t.TempDir(), "moved")
	if err := os.Rename(originalPath, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, originalPath); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(originalPath); os.Rename(moved, originalPath) })
	current := a.current()
	r := profileRun(t, a, wait, "repo.source.select", map[string]any{"repository": base.EntryID, "target": base.SourceID})
	if r.Status != "failed" || a.current() != current {
		t.Fatal("changed target accepted", r)
	}
}

func TestSourceReturnRestoresLastLinkedWorktree(t *testing.T) {
	a, p, wait := readingFixture(t)
	catalogLoadForTest(t, a)
	a.syncCatalog(p.repo)
	t.Cleanup(a.catalog.Slot().Stop)
	linked := filepath.Join(t.TempDir(), "linked")
	if out, err := exec.Command("git", "-C", p.repo.Path, "worktree", "add", "-q", "-b", "reading-linked", linked).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	r, err := gitread.Open(context.Background(), linked)
	if err != nil {
		t.Fatal(err)
	}
	a.current().repo = r
	p.repo = r
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("linked draft"))
	a.syncCatalog(r)
	base, _ := a.catalog.Store().Snapshot().Resolve(r.Identity())
	target := secondSourceRepo(t)
	result := profileRun(t, a, wait, "repo.source.configure", map[string]any{"repository": base.EntryID, "path": target})
	if result.Status != "completed" {
		t.Fatal(result)
	}
	result = profileRun(t, a, wait, "repo.source.select", map[string]any{"repository": base.EntryID, "target": base.SourceID})
	if result.Status != "completed" || a.current().repo.Path != r.Path || a.current().current().timeline.Draft().Text() != "linked draft" {
		t.Fatal("linked reading lost", result, a.current().repo.Path)
	}
}

func TestStartupPrefersExistingDefaultReadingAndLegacySSHUsesActualSource(t *testing.T) {
	a, s, _ := operationFixture(t)
	a.save()
	catalogLoadForTest(t, a)
	a.syncCatalog(s.repo)
	base, _ := a.catalog.Store().Snapshot().Resolve(s.repo.Identity())
	ep := gitread.SSHConfig{Host: "retained-host", Git: "/source/a/git", Python: "python3"}
	var remote repocatalog.Reference
	if err := a.catalogUpdate(func(c *repocatalog.Catalog) error {
		execution, connection, err := (catalog.Draft{Kind: "ssh-git"}).Profiles(c, gitread.Executor{SSH: ep})
		if err != nil {
			return err
		}
		remote, err = c.BindSource(base.EntryID, repocatalog.Source{Kind: repocatalog.SSHGit, SSH: &repocatalog.SSHLocation{ConnectionID: connection, Path: "/remote"}, ExecutionID: execution, CanonicalIdentity: ep.Location("/remote/.git"), TargetObserved: true}, []string{ep.Location("/remote")})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	old := savedSession{EntryID: base.EntryID, SourceID: base.SourceID, Path: "/repo", Pages: []savedPage{{Title: "Old"}}}
	fresh := savedSession{EntryID: remote.EntryID, SourceID: remote.SourceID, Path: ep.Location("/remote"), Pages: []savedPage{{Title: "Full default", Inputs: &pageInputs{Text: "keep full"}}}}
	a.prefs.OpenSessions = []savedSession{old, fresh}
	a.catalogPrepareRestore()
	if len(a.prefs.OpenSessions) != 1 || a.prefs.OpenSessions[0].Pages[0].Title != "Full default" {
		t.Fatal("default reading shadowed", a.prefs.OpenSessions)
	}
	// Return local default while retaining the SSH source, then invoke old SSH save.
	if err := a.catalogUpdate(func(c *repocatalog.Catalog) error {
		e := c.Entries[base.EntryID]
		e.DefaultSourceID = base.SourceID
		c.Entries[e.ID] = e
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	r := &gitread.Repo{Path: "/remote", Common: "/remote/.git", Endpoint: ep}
	before := a.catalog.Store().Snapshot().Entries[base.EntryID].Sources[base.SourceID].ExecutionID
	if err := a.recordCatalogSSH(r); err != nil {
		t.Fatal(err)
	}
	c := a.catalog.Store().Snapshot()
	if c.Entries[base.EntryID].Sources[base.SourceID].ExecutionID != before || c.Executions[c.Entries[remote.EntryID].Sources[remote.SourceID].ExecutionID].Git != ep.Git {
		t.Fatal("legacy SSH wrote onto default source")
	}
}

func TestRealSSHSharedProfilesAndSourceConfiguration(t *testing.T) {
	host, path := os.Getenv("XGGIT_SSH_TEST_HOST"), os.Getenv("XGGIT_SSH_TEST_REPO")
	if host == "" || path == "" {
		t.Skip("opt-in real SSH")
	}
	a, s, _ := operationFixture(t)
	a.save()
	catalogLoadForTest(t, a)
	a.syncCatalog(s.repo)
	a.refreshTheme()
	queue := make(chan func(), 256)
	a.uiPost = func(fn func()) { queue <- fn }
	t.Cleanup(func() {
		a.catalog.Slot().Stop()
		for _, s := range a.sessions.All() {
			s.stop()
		}
	})
	wait := func(result cmdexec.Result) cmdexec.Result {
		deadline := time.After(60 * time.Second)
		for result.Status == "accepted" {
			select {
			case fn := <-queue:
				fn()
			case <-deadline:
				t.Fatal("SSH command timed out", result)
			}
			result, _ = a.UICommandResult(result.RequestID)
		}
		return result
	}
	run := func(id string, args map[string]any) cmdexec.Result { return profileRun(t, a, wait, id, args) }
	result := run("connection.configure", map[string]any{"name": "Shared real SSH", "host": host})
	if result.Status != "completed" {
		t.Fatal(result)
	}
	conn := a.connections.State.Check().Target
	revision := a.catalog.Store().Snapshot().Revision
	result = run("connection.probe", map[string]any{"target": conn})
	if result.Status != "completed" || a.catalog.Store().Snapshot().Revision != revision {
		t.Fatal("probe saved config", result)
	}
	result = run("execution.configure", map[string]any{"name": "Remote Git", "kind": "ssh-git", "connection": conn, "python": "python3"})
	if result.Status != "completed" {
		t.Fatal(result)
	}
	execution := a.connections.State.Check().Target
	base, _ := a.catalog.Store().Snapshot().Resolve("/repo")
	result = run("repo.source.configure", map[string]any{"repository": base.EntryID, "kind": "ssh-git", "path": path, "connection": conn, "execution": execution})
	if result.Status != "completed" || a.current().repo.Endpoint.Host != host || len(a.current().refs) != 4 || len(a.current().worktrees) != 2 {
		t.Fatal("real source bind", result)
	}
	c := a.catalog.Store().Snapshot()
	chosen := c.Entries[base.EntryID].Sources[c.Entries[base.EntryID].DefaultSourceID]
	if chosen.SSH.ConnectionID != conn || chosen.ExecutionID != execution {
		t.Fatal("shared references not saved")
	}
	result = run("execution.configure", map[string]any{"target": execution, "git": "/missing/xggit-qa-git"})
	if result.Status != "failed" || a.catalog.Store().Snapshot().Revision != c.Revision {
		t.Fatal("failed program changed shared config", result)
	}
	raw, _ := json.Marshal(map[string]any{"target": conn, "host": "must-not-contact"})
	if rejected := a.ExecuteUICommand(a.pageCommandRequest("connection.configure", string(raw))); rejected.Error == nil {
		t.Fatal("referenced host changed")
	}
	result = run("connection.configure", map[string]any{"target": conn, "name": "Renamed offline"})
	if result.Status != "completed" {
		t.Fatal(result)
	}
}

func TestSourceDraftOwnershipAndOfflineMetadataAfterNormalization(t *testing.T) {
	a, s, _ := operationFixture(t)
	a.save()
	catalogLoadForTest(t, a)
	a.syncCatalog(s.repo)
	ref, _ := a.catalog.Store().Snapshot().Resolve(s.repo.Identity())
	catalogRun(t, a, "catalog.select", map[string]any{"repository": ref.EntryID})
	if shownCatalog(a).Selected != ref.SourceID {
		t.Fatal("entry selection did not resolve source")
	}
	if err := a.catalogUpdate(func(c *repocatalog.Catalog) error {
		e := c.Entries[ref.EntryID]
		source := e.Sources[ref.SourceID]
		source.Local.Path = "/canonical/repo"
		e.Sources[source.ID] = source
		c.Entries[e.ID] = e
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	setCatalog(a, func(v *catalog.SavedWindow) {
		d := draftOf(a, v.Selected)
		d.Name = "Offline rename"
		v.Drafts[v.Selected] = &d
	})
	openCatalogWindow(t, a)
	tt := ui.NewTester(a.catalogView, 1100, 800)
	if err := tt.Click(a.tr("保存")); err != nil {
		t.Fatal(err)
	}
	if a.catalog.Store().Snapshot().Entries[ref.EntryID].Name != "Offline rename" || a.catalog.Slot().Busy {
		t.Fatal("metadata unexpectedly revalidated normalized path")
	}
}
