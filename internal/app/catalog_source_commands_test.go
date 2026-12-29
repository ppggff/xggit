package app

import (
	"context"
	"testing"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature/catalog"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

// Preparation is pure even though the public source IDs use the same resolved
// contract for persistence, installation and all required reads.
func TestCatalogSourcePreparationOwnsParametersAndIgnoresForeignRawDraft(t *testing.T) {
	a, p, ref, _ := catalogActivationFixture(t)
	openCatalogWindow(t, a)
	raw := a.catalog.Fresh(ref.SourceID)
	raw.Name = "unsubmitted source name"
	setCatalog(a, func(v *catalog.SavedWindow) { v.Selected, v.Drafts[ref.SourceID] = ref.SourceID, &raw })
	before := cmdkernel.Key(a.catalog.Store().Snapshot())
	roots := a.commands.Count()
	favorite := true
	args := map[string]any{"repository": ref.SourceID, "path": "/owned-unobserved-source-target", "favorite": &favorite}
	v, err := a.sourceRequest("repo.source.configure", args)
	if err != nil {
		t.Fatal(err)
	}
	favorite = false
	args["git"] = ""
	if !v.change.FromWindow() || v.binding == nil || v.change.Reference().SourceID != "" || len(v.owners) != 1 || v.owners[0].Session() != a.current() || v.owners[0].Active() != p || !a.catalogSourceOwnersValid(v) {
		t.Fatal("preparation borrowed raw state or lost the original target")
	}
	if cmdkernel.Key(a.catalog.Store().Snapshot()) != before || a.commands.Count() != roots || a.catalog.Slot().Busy || p.primaryJob.Busy {
		t.Fatal("preparation executed or published business state")
	}
}

func TestCatalogSourcePreparationProgramEditDetachesExplicitChoiceOnly(t *testing.T) {
	a, p, ref, _ := catalogActivationFixture(t)
	before := a.catalog.Store().Snapshot()
	if err := a.catalog.Store().Update(before.Revision, nil, func(c *repocatalog.Catalog) error {
		id := c.InternExecution(repocatalog.ExecutionProfile{Backend: repocatalog.LocalGit, Adapter: "local", Git: "/usr/bin/git"})
		_, err := c.Manage(ref.SourceID, nil, nil, nil, id, nil)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	current := a.catalog.Fresh(ref.SourceID)
	v, err := a.sourceRequest("repo.source.configure", map[string]any{"repository": ref.SourceID, "git": "/owned-candidate-program"})
	if err != nil {
		t.Fatal(err)
	}
	if v.change.Executor().Executable != "/owned-candidate-program" || v.change.Expected() != p.repo.Identity() || v.change.Reference() != ref {
		t.Fatal("explicit program edit was silently replaced by old shared profile")
	}
	v, err = a.sourceRequest("repo.source.configure", map[string]any{"repository": ref.SourceID, "execution": current.Execution, "git": "inactive raw program"})
	if err != nil {
		t.Fatal(err)
	}
	if v.change.Executor().Executable != "/usr/bin/git" {
		t.Fatal("explicit shared choice did not own its effective program")
	}
}

func TestCatalogSourcePreparationSelectUsesSavedLinkedReadingAndStableIdentity(t *testing.T) {
	a, p, ref, _ := catalogActivationFixture(t)
	target := secondSourceRepo(t)
	r, err := gitread.Open(context.Background(), target)
	if err != nil {
		t.Fatal(err)
	}
	c := a.catalog.Store().Snapshot()
	if err := a.catalog.Store().Update(c.Revision, nil, func(c *repocatalog.Catalog) error {
		_, err := c.BindSource(ref.SourceID, repocatalog.Source{Kind: repocatalog.LocalGit, Local: &repocatalog.LocalLocation{Path: r.Path}, ExecutionID: repocatalog.LocalDefaultExecution, CanonicalIdentity: r.Identity(), TargetObserved: true}, []string{r.Location()})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// This is an unprobed saved locator; resolving a command must not read it.
	saved := savedSession{EntryID: ref.EntryID, SourceID: ref.SourceID, Path: p.repo.Path + "/saved-linked-worktree"}
	a.sourceReadings.Install(map[string]savedSession{catalog.SessionKey(ref): saved})
	v, err := a.sourceRequest("repo.source.select", map[string]any{"repository": ref.EntryID, "target": ref.SourceID})
	if err != nil {
		t.Fatal(err)
	}
	if v.change.Reference() != ref || v.change.Expected() != p.repo.Identity() || v.change.Location() != saved.Path || v.change.FromWindow() || len(v.owners) != 1 || v.owners[0].Reference() != ref {
		t.Fatal("retained source selected a different identity/reading")
	}
	if _, err := a.sourceRequest("repo.source.select", map[string]any{"repository": ref.EntryID, "target": "unknown-other-source"}); err == nil {
		t.Fatal("missing source accepted")
	}
}

func TestCatalogSourcePreparationFencesRuntimeReplacementAndKeepsBusyUndo(t *testing.T) {
	a, p, ref, _ := catalogActivationFixture(t)
	s := a.current()
	args := map[string]any{"repository": ref.SourceID, "path": "/owned-source-target"}
	canceled := 0
	s.undoRun.progress = s.undoRun.progress.Begin()
	s.undoRun.cancel = func() { canceled++ }
	if _, err := a.sourceRequest("repo.source.configure", args); err == nil || canceled != 0 || !s.undoRun.progress.Busy() {
		t.Fatal("source preparation consumed in-flight inverse work")
	}
	s.undoRun.progress = s.undoRun.progress.Moved()
	v, err := a.sourceRequest("repo.source.configure", args)
	if err != nil {
		t.Fatal(err)
	}
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("raw input after admission"))
	if !a.catalogSourceOwnersValid(v) {
		t.Fatal("raw input was mistaken for target replacement")
	}
	kept := p.timeline.Selected()
	p.timeline = p.timeline.Selecting([]string{"another"})
	if a.catalogSourceOwnersValid(v) {
		t.Fatal("replaced business selection retained the source lease")
	}
	p.timeline = p.timeline.WithSelected(kept)
	replacement := newPage(p.repo, "replacement with same public ID", "history")
	replacement.installPageState(replacement.WithID(p.ID()))
	s.pages.Replace(0, replacement)
	if a.catalogSourceOwnersValid(v) {
		t.Fatal("replacement page reused the original source lease")
	}
}

func TestCatalogSourceObservedPlanRequiresActualValidationAndPreservesOmittedMetadata(t *testing.T) {
	a, _, ref, _ := catalogActivationFixture(t)
	c := a.catalog.Store().Snapshot()
	name, group, favorite := "Applied source entry", "Applied source group", true
	if err := a.catalog.Store().Update(c.Revision, nil, func(c *repocatalog.Catalog) error {
		_, err := c.Manage(ref.SourceID, &name, &group, &favorite, "", nil)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	target := secondSourceRepo(t)
	v, err := a.sourceRequest("repo.source.configure", map[string]any{"repository": ref.SourceID, "path": target})
	if err != nil {
		t.Fatal(err)
	}
	r, err := gitread.Open(gitread.WithBinding(context.Background(), v.binding), target)
	if err != nil {
		t.Fatal(err)
	}
	before := cmdkernel.Key(a.catalog.Store().Snapshot())
	if _, err := v.change.Save(); err == nil {
		t.Fatal("saved what nobody has read")
	}
	selected, err := v.change.Observed(catalog.Discovery(r))
	if err != nil || cmdkernel.Key(a.catalog.Store().Snapshot()) != before {
		t.Fatal("the plan wrote the catalog", err)
	}
	old := a.catalog.Snapshot()
	if _, err := v.change.Save(); err != nil {
		t.Fatal(err)
	}
	next := a.catalog.Snapshot()
	entry := next.Entries[ref.EntryID]
	if selected.EntryID != ref.EntryID || selected.SourceID == ref.SourceID || entry.DefaultSourceID != selected.SourceID || len(entry.Sources) != 2 || entry.Name != name || entry.Group != group || !entry.Favorite || next.Executions[repocatalog.LocalDefaultExecution] != old.Executions[repocatalog.LocalDefaultExecution] {
		t.Fatal("observed source plan merged entries or lost metadata/source")
	}
}

func TestCatalogSourcePreparedScopeRejectsPanelReplacementStoreChangeAndNavigationABA(t *testing.T) {
	a, _, ref, _ := catalogActivationFixture(t)
	openCatalogWindow(t, a)
	args := map[string]any{"repository": ref.SourceID, "path": "/owned-source-choice"}
	v, err := a.sourceRequest("repo.source.configure", args)
	if err != nil || a.catalogSourceValid(v) != nil {
		t.Fatal("valid prepared source rejected", err)
	}
	v.focusCanceled = true
	if a.catalogSourceValid(v) == nil {
		t.Fatal("later navigation back to original source kept steering lease")
	}
	v.focusCanceled = false
	setCatalogOpen(a, false)
	if a.catalogSourceValid(v) == nil {
		t.Fatal("closed original source panel kept validation lease")
	}
	setCatalogOpen(a, true)
	c := a.catalog.Store().Snapshot()
	if err := a.catalog.Store().Update(c.Revision, nil, func(c *repocatalog.Catalog) error { c.Sort = "name"; return nil }); err != nil {
		t.Fatal(err)
	}
	if a.catalogSourceValid(v) == nil {
		t.Fatal("new catalog revision reused original source plan")
	}
}
