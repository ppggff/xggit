package app

import (
	"fmt"
	"slices"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/repocatalog"
)

type catalogClosureIntent struct {
	id           string
	ref          repocatalog.Reference
	store        *repocatalog.Store
	before, next repocatalog.Catalog
	targets      []*session
}
type catalogClosureResult struct {
	EntryID      string `json:"entryId"`
	SourceID     string `json:"sourceId"`
	CatalogSaved bool   `json:"catalogSaved"`
	Archived     bool   `json:"archived"`
	Closed       int    `json:"closed"`
}

func catalogClosureCommand(id string) bool {
	switch id {
	case "catalog.close", "catalog.remove", "catalog.restore":
		return true
	}
	return false
}
func (a *App) catalogClosureDisabled() string { return a.catalogChangeDisabled() }
func (a *App) catalogClosureTargets(id string, ref repocatalog.Reference) []*session {
	if id == "catalog.restore" {
		return nil
	}
	var out []*session
	for _, s := range a.sessions.All() {
		candidate, ok := a.catalogRefForSession(s)
		if ok && (id == "catalog.remove" && candidate.EntryID == ref.EntryID || id == "catalog.close" && candidate == ref) {
			out = append(out, s)
		}
	}
	return out
}
func catalogClosureTarget(c repocatalog.Catalog, ref repocatalog.Reference, id, phase string) cmdkernel.Target {
	fact := feature.DescribeCatalog(c)
	entry := c.Entries[ref.EntryID]
	source := entry.Sources[ref.SourceID]
	fact.EntryID, fact.SourceID, fact.Archived = ref.EntryID, ref.SourceID, entry.Archived
	fact.EntryName, fact.EntryGroup, fact.EntryFavorite, fact.ExecutionProfileID = entry.Name, entry.Group, entry.Favorite, source.ExecutionID
	lifecycle := feature.LifecycleSummary{Operation: id, Phase: phase, SourceID: ref.SourceID, Repository: source.CanonicalIdentity, Location: catalogSourceLocation(c, source)}
	return cmdkernel.Target{Facts: cmdkernel.Facts{feature.CatalogFact.Of(&fact), feature.LifecycleFact.Of(&lifecycle)}}
}
func (a *App) resolveCatalogClosure(id string, args cmdexec.Args) (*auxiliaryIntent, error) {
	if !catalogClosureCommand(id) {
		return nil, fmt.Errorf("未知目录关闭命令")
	}
	if reason := a.catalogClosureDisabled(); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	if args.ProjectionToken != "" && args.ProjectionToken != a.catalogPanelToken() {
		return nil, fmt.Errorf("仓库管理状态已变化，请重新查询")
	}
	c := a.catalog.store.Snapshot()
	ref, entry, _, err := c.Lookup(args.Repository)
	if err != nil {
		return nil, err
	}
	v := &catalogClosureIntent{id: id, ref: ref, store: a.catalog.store, before: c, next: c.Clone(), targets: a.catalogClosureTargets(id, ref)}
	if len(v.targets) > 0 && (a.resume == nil || a.resume.blocked || a.resume.store == nil) {
		return nil, fmt.Errorf("会话状态存储不可用，当前窗口已保留")
	}
	if id != "catalog.close" {
		archived := id == "catalog.remove"
		if archived != entry.Archived {
			if _, err := v.next.Manage(ref.SourceID, nil, nil, nil, "", &archived); err != nil {
				return nil, err
			}
		}
	}
	if current := a.current(); current != nil && slices.Contains(v.targets, current) {
		if err := a.handoffCollaborationInput(current, current.current()); err != nil {
			return nil, err
		}
	}
	return &auxiliaryIntent{catalogClosure: v, before: catalogClosureTarget(c, ref, id, "registered"), after: catalogClosureTarget(v.next, ref, id, "requested")}, nil
}
func (a *App) validateCatalogClosure(v *catalogClosureIntent) error {
	if v == nil || a.closing || a.catalog.store == nil || a.catalog.store != v.store || a.catalog.store.Snapshot().Revision != v.before.Revision {
		return fmt.Errorf("仓库目录或目标已变化，请重新查询")
	}
	if !slices.Equal(a.catalogClosureTargets(v.id, v.ref), v.targets) {
		return fmt.Errorf("仓库会话已变化，请重新查询")
	}
	return nil
}
func (a *App) applyCatalogClosure(e *cmdexec.Execution, v *catalogClosureIntent) error {
	if v == nil || e == nil || e.Result.CommandID != v.id || !catalogClosureCommand(v.id) {
		return fmt.Errorf("缺少正式目录关闭合同")
	}
	if err := a.validateCatalogClosure(v); err != nil {
		return err
	}
	outcome := catalogClosureResult{EntryID: v.ref.EntryID, SourceID: v.ref.SourceID, Archived: v.before.Entries[v.ref.EntryID].Archived}
	e.Result.Data = outcome
	// Preserve the open reading before any durable archive decision. Snapshot
	// preparation itself has no business publication or preference-mirror write.
	if len(v.targets) > 0 {
		if err := a.checkpoint(true); err != nil {
			return a.catalogClosureFailure(e, "workspace_save_failed", err)
		}
	}
	before := catalogClosureTarget(v.before, v.ref, v.id, "registered")
	if cmdkernel.Key(v.before) != cmdkernel.Key(v.next) {
		if err := a.catalog.store.Update(v.before.Revision, nil, func(c *repocatalog.Catalog) error { *c = v.next.Clone(); return nil }); err != nil {
			return a.catalogClosureFailure(e, "catalog_save_failed", err)
		}
		current := a.catalog.store.Snapshot()
		kind, phase := "catalog.restored", "restored"
		if v.id == "catalog.remove" {
			kind, phase = "catalog.archived", "archived"
		}
		after := catalogClosureTarget(current, v.ref, v.id, phase)
		if err := e.Kernel.Commit(cmdkernel.Guard{}, []cmdkernel.Effect{{Kind: kind, Before: before, After: after}}, func() cmdkernel.StateToken { a.navigator.dirty = true; return a.uiStateToken() }); err != nil {
			return err
		}
		outcome.CatalogSaved = true
		outcome.Archived = current.Entries[v.ref.EntryID].Archived
		e.Result.Data = outcome
	}
	if len(v.targets) == 0 {
		return nil
	}
	// Build after our own catalog publication, so reading/sequence checkpoints
	// include the real saved prefix. No unrelated user operation is created.
	plan, err := a.prepareCatalogClosingSnapshot(v.targets)
	if err != nil {
		return a.catalogClosureFailure(e, "workspace_save_failed", err)
	}
	if err = a.persistCatalogClosingSnapshot(plan); err != nil {
		code := "workspace_save_failed"
		if failure, ok := err.(*configurationWriteError); ok {
			code = failure.code
		}
		return a.catalogClosureFailure(e, code, err)
	}
	effects := make([]cmdkernel.Effect, 0, len(plan.closed))
	for _, s := range plan.closed {
		ref, ok := a.catalogRefForSession(s)
		if !ok {
			return a.catalogClosureFailure(e, "invalid_target", fmt.Errorf("仓库来源已变化"))
		}
		b := a.lifecycleValue(s, s.current(), s.repo, "open")
		b.Operation = v.id
		b.SourceID = ref.SourceID
		z := b
		z.Phase = "closed"
		z.PageID, z.PageKind = "", ""
		before := cmdkernel.Target{Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&b), workspaceFact.Of(a.workspaceTabs(nil).value(a, s, s.current()))}}
		after := cmdkernel.Target{Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&z), workspaceFact.Of(plan.tabs.value(a, s, s.current()))}}
		effects = append(effects, cmdkernel.Effect{Kind: "repository.closed", Before: before, After: after})
	}

	previous := a.current()
	successor := plan.tabs.repositories.Current()
	if previous != successor && successor != nil {
		b := feature.LifecycleSummary{Phase: "open"}
		if previous != nil {
			b = a.lifecycleValue(previous, previous.current(), previous.repo, "open")
		}
		z := a.lifecycleValue(successor, successor.current(), successor.repo, "activated")
		b.Operation, z.Operation = v.id, v.id
		effects = append(effects, cmdkernel.Effect{Kind: "repository.activated", Before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&b)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&z)}}})
	}
	if err = e.Kernel.Commit(cmdkernel.Guard{}, effects, func() cmdkernel.StateToken { a.installCatalogClosingSnapshot(plan); return a.uiStateToken() }); err != nil {
		return err
	}
	releaseCatalogClosedSessions(plan)
	outcome.Closed = len(plan.closed)
	e.Result.Data = outcome
	return nil
}
func (a *App) catalogClosureFailure(e *cmdexec.Execution, code string, err error) error {
	if outcome, ok := e.Result.Data.(catalogClosureResult); ok && outcome.CatalogSaved && outcome.Closed == 0 {
		err = fmt.Errorf("%s%w", a.tr("仓库目录已保存，关闭尚未完成："), err)
	}
	e.Fail(code, err.Error())
	return err
}
