package app

import (
	"context"
	"testing"

	"xggit/internal/cmdexec"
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
	roots := len(a.commands.executions)
	favorite := true
	args := cmdexec.Args{Repository: ref.SourceID, Path: "/owned-unobserved-source-target", Favorite: &favorite, Present: map[string]bool{"repository": true, "path": true, "favorite": true}}
	v, err := a.resolveCatalogSource("repo.source.configure", args)
	if err != nil {
		t.Fatal(err)
	}
	favorite = false
	args.Present["git"] = true
	if !v.change.FromWindow() || v.binding == nil || v.change.Reference().SourceID != "" || len(v.owners) != 1 || v.owners[0].owner != a.current() || v.owners[0].active != p || !a.catalogSourceOwnersValid(v) {
		t.Fatal("preparation borrowed raw state or lost the original target")
	}
	if cmdkernel.Key(a.catalog.Store().Snapshot()) != before || len(a.commands.executions) != roots || a.catalog.Slot().Busy || p.primaryJob.Busy {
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
	v, err := a.resolveCatalogSource("repo.source.configure", cmdexec.Args{Repository: ref.SourceID, Git: "/owned-candidate-program", Present: map[string]bool{"repository": true, "git": true}})
	if err != nil {
		t.Fatal(err)
	}
	if v.change.Executor().Executable != "/owned-candidate-program" || v.change.Expected() != p.repo.Identity() || v.change.Reference() != ref {
		t.Fatal("explicit program edit was silently replaced by old shared profile")
	}
	v, err = a.resolveCatalogSource("repo.source.configure", cmdexec.Args{Repository: ref.SourceID, Execution: current.Execution, Git: "inactive raw program", Present: map[string]bool{"repository": true, "execution": true, "git": true}})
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
	a.sourceReadings = map[string]savedSession{catalogSessionKey(ref): saved}
	v, err := a.resolveCatalogSource("repo.source.select", cmdexec.Args{Repository: ref.EntryID, Target: ref.SourceID})
	if err != nil {
		t.Fatal(err)
	}
	if v.change.Reference() != ref || v.change.Expected() != p.repo.Identity() || v.change.Location() != saved.Path || v.change.FromWindow() || len(v.owners) != 1 || v.owners[0].ref != ref {
		t.Fatal("retained source selected a different identity/reading")
	}
	if _, err := a.resolveCatalogSource("repo.source.select", cmdexec.Args{Repository: ref.EntryID, Target: "unknown-other-source"}); err == nil {
		t.Fatal("missing source accepted")
	}
}

func TestCatalogSourcePreparationFencesRuntimeReplacementAndKeepsBusyUndo(t *testing.T) {
	a, p, ref, _ := catalogActivationFixture(t)
	s := a.current()
	args := cmdexec.Args{Repository: ref.SourceID, Path: "/owned-source-target", Present: map[string]bool{"repository": true, "path": true}}
	canceled := 0
	s.undoRun.busy = true
	s.undoRun.cancel = func() { canceled++ }
	if _, err := a.resolveCatalogSource("repo.source.configure", args); err == nil || canceled != 0 || !s.undoRun.busy {
		t.Fatal("source preparation consumed in-flight inverse work")
	}
	s.undoRun.busy = false
	v, err := a.resolveCatalogSource("repo.source.configure", args)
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
	replacement.id = p.id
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
	v, err := a.resolveCatalogSource("repo.source.configure", cmdexec.Args{Repository: ref.SourceID, Path: target, Present: map[string]bool{"repository": true, "path": true}})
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
	selected, err := v.change.Observed(catalogFound(r))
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
	args := cmdexec.Args{Repository: ref.SourceID, Path: "/owned-source-choice", Present: map[string]bool{"repository": true, "path": true}}
	v, err := a.resolveCatalogSource("repo.source.configure", args)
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
