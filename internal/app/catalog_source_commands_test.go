package app

import (
	"context"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

// Preparation is pure even though the public source IDs use the same resolved
// contract for persistence, installation and all required reads.
func TestCatalogSourcePreparationOwnsParametersAndIgnoresForeignRawDraft(t *testing.T) {
	a, p, ref, _ := catalogActivationFixture(t)
	installCatalogPanelFixture(t, a)
	a.catalog.panel.Selected = ref.SourceID
	raw := a.initialCatalogDraft(ref.SourceID)
	raw.Name = "unsubmitted source name"
	a.catalog.panel.Drafts[ref.SourceID] = &raw
	before := cmdkernel.Key(a.catalog.store.Snapshot())
	roots := len(a.commands.executions)
	favorite := true
	args := cmdexec.Args{Repository: ref.SourceID, Path: "/owned-unobserved-source-target", Favorite: &favorite, Present: map[string]bool{"repository": true, "path": true, "favorite": true}}
	v, err := a.resolveCatalogSource("repo.source.configure", args)
	if err != nil {
		t.Fatal(err)
	}
	favorite = false
	args.Present["git"] = true
	if v.candidate.Name == raw.Name || !v.candidate.Favorite || v.ownsDraft || !v.fromPanel || !*v.args.Favorite || v.args.Present["git"] || v.binding == nil || v.target.SourceID != "" || len(v.owners) != 1 || v.owners[0].owner != a.current() || v.owners[0].active != p || !a.catalogSourceOwnersValid(v) {
		t.Fatal("preparation borrowed raw state or lost the original target")
	}
	if cmdkernel.Key(a.catalog.store.Snapshot()) != before || len(a.commands.executions) != roots || a.catalog.job.Busy || p.historyJob.Busy {
		t.Fatal("preparation executed or published business state")
	}
}

func TestCatalogSourcePreparationProgramEditDetachesExplicitChoiceOnly(t *testing.T) {
	a, p, ref, _ := catalogActivationFixture(t)
	before := a.catalog.store.Snapshot()
	if err := a.catalog.store.Update(before.Revision, nil, func(c *repocatalog.Catalog) error {
		id := c.InternExecution(repocatalog.ExecutionProfile{Backend: repocatalog.LocalGit, Adapter: "local", Git: "/usr/bin/git"})
		_, err := c.Manage(ref.SourceID, nil, nil, nil, id, nil)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	current := a.initialCatalogDraft(ref.SourceID)
	v, err := a.resolveCatalogSource("repo.source.configure", cmdexec.Args{Repository: ref.SourceID, Git: "/owned-candidate-program", Present: map[string]bool{"repository": true, "git": true}})
	if err != nil {
		t.Fatal(err)
	}
	if v.candidate.Execution != "" || v.executor.Executable != "/owned-candidate-program" || v.expected != p.repo.Identity() || v.target != ref {
		t.Fatal("explicit program edit was silently replaced by old shared profile")
	}
	v, err = a.resolveCatalogSource("repo.source.configure", cmdexec.Args{Repository: ref.SourceID, Execution: current.Execution, Git: "inactive raw program", Present: map[string]bool{"repository": true, "execution": true, "git": true}})
	if err != nil {
		t.Fatal(err)
	}
	if v.candidate.Execution != current.Execution || v.executor.Executable != "/usr/bin/git" {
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
	c := a.catalog.store.Snapshot()
	if err := a.catalog.store.Update(c.Revision, nil, func(c *repocatalog.Catalog) error {
		_, err := c.BindSource(ref.SourceID, repocatalog.Source{Kind: repocatalog.LocalGit, Local: &repocatalog.LocalLocation{Path: r.Path}, ExecutionID: repocatalog.LocalDefaultExecution, CanonicalIdentity: r.Identity(), TargetObserved: true}, []string{r.Location()})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// This is an unprobed saved locator; resolving a command must not read it.
	saved := savedSession{EntryID: ref.EntryID, SourceID: ref.SourceID, Path: p.repo.Path + "/saved-linked-worktree"}
	a.catalog.readings = map[string]savedSession{catalogSessionKey(ref): saved}
	v, err := a.resolveCatalogSource("repo.source.select", cmdexec.Args{Repository: ref.EntryID, Target: ref.SourceID})
	if err != nil {
		t.Fatal(err)
	}
	if v.target != ref || v.expected != p.repo.Identity() || v.location != saved.Path || v.ownsDraft || len(v.owners) != 1 || v.owners[0].ref != ref {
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
	s.undo.busy = true
	s.undo.cancel = func() { canceled++ }
	if _, err := a.resolveCatalogSource("repo.source.configure", args); err == nil || canceled != 0 || !s.undo.busy {
		t.Fatal("source preparation consumed in-flight inverse work")
	}
	s.undo.busy = false
	v, err := a.resolveCatalogSource("repo.source.configure", args)
	if err != nil {
		t.Fatal(err)
	}
	p.draft = p.draft.WithText("raw input after admission")
	if !a.catalogSourceOwnersValid(v) {
		t.Fatal("raw input was mistaken for target replacement")
	}
	p.selected.revision++
	if a.catalogSourceOwnersValid(v) {
		t.Fatal("replaced business selection retained the source lease")
	}
	p.selected.revision--
	replacement := newPage(p.repo, "replacement with same public ID", "history")
	replacement.id = p.id
	s.pages.Replace(0, replacement)
	if a.catalogSourceOwnersValid(v) {
		t.Fatal("replacement page reused the original source lease")
	}
}

func TestCatalogSourceObservedPlanRequiresActualValidationAndPreservesOmittedMetadata(t *testing.T) {
	a, _, ref, _ := catalogActivationFixture(t)
	c := a.catalog.store.Snapshot()
	name, group, favorite := "Applied source entry", "Applied source group", true
	if err := a.catalog.store.Update(c.Revision, nil, func(c *repocatalog.Catalog) error {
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
	before := cmdkernel.Key(a.catalog.store.Snapshot())
	if _, _, err := a.prepareObservedCatalogSource(v, r); err == nil {
		t.Fatal("unvalidated observation accepted")
	}
	v.result.Validated = true
	v.validatedIdentity = "wrong-validation-target"
	if _, _, err := a.prepareObservedCatalogSource(v, r); err == nil {
		t.Fatal("different actual validation accepted")
	}
	v.validatedIdentity = r.Identity()
	next, selected, err := a.prepareObservedCatalogSource(v, r)
	if err != nil {
		t.Fatal(err)
	}
	entry := next.Entries[ref.EntryID]
	if selected.EntryID != ref.EntryID || selected.SourceID == ref.SourceID || entry.DefaultSourceID != selected.SourceID || len(entry.Sources) != 2 || entry.Name != name || entry.Group != group || !entry.Favorite || cmdkernel.Key(a.catalog.store.Snapshot()) != before || next.Executions[repocatalog.LocalDefaultExecution] != v.before.Executions[repocatalog.LocalDefaultExecution] {
		t.Fatal("observed source plan merged entries, lost metadata/source, or wrote Store")
	}
}

func TestCatalogSourcePreparedScopeRejectsPanelReplacementStoreChangeAndNavigationABA(t *testing.T) {
	a, _, ref, _ := catalogActivationFixture(t)
	installCatalogPanelFixture(t, a)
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
	a.catalog.panel.Open = false
	if a.catalogSourceValid(v) == nil {
		t.Fatal("closed original source panel kept validation lease")
	}
	a.catalog.panel.Open = true
	c := a.catalog.store.Snapshot()
	if err := a.catalog.store.Update(c.Revision, nil, func(c *repocatalog.Catalog) error { c.Sort = "name"; return nil }); err != nil {
		t.Fatal(err)
	}
	if a.catalogSourceValid(v) == nil {
		t.Fatal("new catalog revision reused original source plan")
	}
}
