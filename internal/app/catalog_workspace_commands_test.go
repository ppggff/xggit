package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"xggit/internal/feature/catalog"

	"xggit/internal/cmdkernel"
	"xggit/internal/workspacenav"
)

func TestCatalogWorkspaceSnapshotPreparationDoesNotPublishSessionMirror(t *testing.T) {
	a, s, p := operationFixture(t)
	a.save()
	a.loadWorkspace()
	if a.resume == nil || a.resume.blocked || a.resume.store == nil {
		t.Fatal("snapshot fixture storage unavailable")
	}
	t.Cleanup(a.resume.store.Close)
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted current search"))
	a.prefs.OpenSessions = []savedSession{{Path: "/old/persisted/mirror"}}
	a.prefs.ActiveRepo = "/old/persisted/mirror"
	before := cmdkernel.Key(a.prefs)
	data, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var snapshot workspaceState
	if err = json.Unmarshal(data, &snapshot); err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Sessions) != 1 || snapshot.Sessions[0].Path != s.repo.Location() || snapshot.ActiveRepo != s.repo.Location() || snapshot.Sessions[0].Pages[0].Inputs.Text != p.timeline.Draft().Text() {
		t.Fatal("snapshot did not project current reading")
	}
	if cmdkernel.Key(a.prefs) != before || a.commands.Count() != 0 {
		t.Fatal("snapshot preparation published a session mirror or ran a command")
	}
	snapshot.Sessions[0].Pages[0].Inputs.Text = "external mutation"
	if p.timeline.Draft().Text() != "unsubmitted current search" {
		t.Fatal("encoded snapshot shared writable reading state")
	}
	if err = a.checkpoint(true); err != nil {
		t.Fatal(err)
	}
	if cmdkernel.Key(a.prefs) != before {
		t.Fatal("checkpoint preparation rewrote applied preferences")
	}
	a.resume.store.Close()
	b := &App{}
	b.load()
	b.loadWorkspace()
	t.Cleanup(func() {
		if b.resume != nil && b.resume.store != nil {
			b.resume.store.Close()
		}
	})
	if b.resume == nil || b.resume.blocked || len(b.prefs.OpenSessions) != 1 || b.prefs.OpenSessions[0].Path != s.repo.Location() || b.prefs.ActiveRepo != s.repo.Location() || b.prefs.OpenSessions[0].Pages[0].Inputs.Text != "unsubmitted current search" {
		t.Fatal("restart did not install actual snapshot")
	}
	if b.commands.Count() != 0 || b.catalog.Slot().Busy || b.openJob.Busy {
		t.Fatal("snapshot installation replayed a user operation")
	}
}

func TestCatalogClosingSnapshotPersistsBeforePublicationAndRestart(t *testing.T) {
	a, s, p := operationFixture(t)
	a.save()
	catalogLoadForTest(t, a)
	a.syncCatalog(s.repo)
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("closed but unsent reading"))
	ref, _ := a.catalog.Store().Snapshot().Resolve(s.repo.Identity())
	before := cmdkernel.Key(a.prefs)
	plan, err := a.prepareCatalogClosingSnapshot([]*session{s})
	if err != nil {
		t.Fatal(err)
	}
	if a.sessions.Len() != 1 || cmdkernel.Key(a.prefs) != before || len(a.sourceReadings.Capture()) != 0 {
		t.Fatal("close preparation published state")
	}
	if len(plan.state.Sessions) != 0 || plan.state.ActiveRepo != "" || plan.state.SourceReadings[catalog.SessionKey(ref)].Pages[0].Inputs.Text != p.timeline.Draft().Text() {
		t.Fatal("close snapshot lost source reading")
	}
	if err = a.persistCatalogClosingSnapshot(plan); err != nil {
		t.Fatal(err)
	}
	if a.sessions.Len() != 1 {
		t.Fatal("persistence performed UI model publication")
	}
	a.installCatalogClosingSnapshot(plan)
	releaseCatalogClosedSessions(plan)
	if a.sessions.Len() != 0 || a.prefs.ActiveRepo != "" || a.sourceReadings.Capture()[catalog.SessionKey(ref)].Pages[0].Inputs.Text != p.timeline.Draft().Text() {
		t.Fatal("close model did not consume prepared snapshot")
	}
	a.catalog.Store().Close()
	a.resume.store.Close()
	b := &App{}
	b.load()
	catalogLoadForTest(t, b)
	b.restorePanels()
	if len(b.prefs.OpenSessions) != 0 || b.commands.Count() != 0 || b.catalog.Slot().Busy || b.openJob.Busy || b.sourceReadings.Capture()[catalog.SessionKey(ref)].Pages[0].Inputs.Text != "closed but unsent reading" {
		t.Fatal("closed reading restarted as a pending action or was lost")
	}
}

func TestCatalogClosingSnapshotSaveFailuresKeepOpenScene(t *testing.T) {
	for _, stage := range []string{"settings", "filtered-workspace"} {
		t.Run(stage, func(t *testing.T) {
			a, s, p := operationFixture(t)
			a.save()
			catalogLoadForTest(t, a)
			a.syncCatalog(s.repo)
			p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("keep after failed close"))
			if err := a.checkpoint(true); err != nil {
				t.Fatal(err)
			}
			plan, err := a.prepareCatalogClosingSnapshot([]*session{s})
			if err != nil {
				t.Fatal(err)
			}
			path := prefPath()
			expected := "settings_save_failed"
			if stage == "filtered-workspace" {
				path = filepath.Join(workspacePath(), "session.json")
				expected = "workspace_save_failed"
			}
			original, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err = os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if err = os.Mkdir(path, 0700); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { os.Remove(path); os.WriteFile(path, original, 0600) })
			before := cmdkernel.Key(a.prefs)
			err = a.persistCatalogClosingSnapshot(plan)
			failure, ok := err.(*configurationWriteError)
			if !ok || failure.code != expected || a.sessions.Len() != 1 || a.current() != s || cmdkernel.Key(a.prefs) != before || len(a.sourceReadings.Capture()) != 0 {
				t.Fatal("failed close changed the live scene", err)
			}
			// Restore the last-good file and prove it still describes the open scene.
			if err = os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(path, original, 0600); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(filepath.Join(workspacePath(), "session.json"))
			if err != nil {
				t.Fatal(err)
			}
			var kept workspaceState
			if err = json.Unmarshal(data, &kept); err != nil {
				t.Fatal(err)
			}
			if len(kept.Sessions) != 1 || kept.Sessions[0].Pages[0].Inputs.Text != p.timeline.Draft().Text() {
				t.Fatal("save failure destroyed last-good reading")
			}
		})
	}
}

func TestCatalogClosingSnapshotRejectsIncompleteSourceCollection(t *testing.T) {
	a, s, _ := operationFixture(t)
	a.save()
	catalogLoadForTest(t, a)
	a.syncCatalog(s.repo)
	duplicate := &session{repo: s.repo, pages: workspacenav.Of(newPage(s.repo, "duplicate", "history"))}
	a.sessions.Append(duplicate)
	if _, err := a.prepareCatalogClosingSnapshot([]*session{s}); err == nil {
		t.Fatal("partial source closure would disagree with its durable snapshot")
	}
	if a.sessions.Len() != 2 {
		t.Fatal("rejected close changed runtime sessions")
	}
}
