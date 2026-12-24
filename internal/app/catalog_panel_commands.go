package app

import (
	"fmt"
	"maps"
	"strings"

	"xggit/internal/catalogstate"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/connectionform"
	"xggit/internal/feature"
	"xggit/internal/repocatalog"
)

type catalogInputRename struct{ from, to string }
type catalogPanelIntent struct {
	id, key               string
	before, after         catalogstate.State
	drafts                map[string]*catalogDraft
	profiles              map[string]*connectionform.Draft
	renames               []catalogInputRename
	beforeFact, afterFact feature.PanelSummary
	storeBefore           repocatalog.Catalog
	sort                  string
	persistSort, stopJob  bool
	jobGeneration         uint64
	epoch                 uint64
}

func catalogPanelCommand(id string) bool {
	switch id {
	case "catalog.open", "catalog.filter", "catalog.select", "catalog.section", "catalog.profile.select":
		return true
	}
	return false
}
func (a *App) catalogPanelDisabled(id string) string {
	if a.closing {
		return "应用正在关闭"
	}
	if id == "catalog.open" {
		if !a.catalog.panel.Open && (a.palette || a.otherWorkspacePanelOpen()) {
			return "请先关闭当前面板"
		}
		return ""
	}
	if a.catalog.store == nil || a.catalog.err != "" {
		return "仓库目录不可用"
	}
	if id != "catalog.filter" && a.catalog.job.Busy {
		return "请等待仓库验证结束，或关闭管理窗口取消"
	}
	if id != "catalog.filter" && (a.openJob.Busy || len(a.openQueue) > 0) {
		return "请等待仓库读取结束"
	}
	return ""
}
func (a *App) catalogPanelKey() string {
	revision := uint64(0)
	if a.catalog.store != nil {
		revision = a.catalog.store.Snapshot().Revision
	}
	return cmdkernel.Key(struct {
		Run             string
		State           catalogstate.State
		Drafts          map[string]*catalogDraft
		Profiles        map[string]*connectionform.Draft
		Revision, Epoch uint64
	}{a.commandRun(), a.catalog.panel.State, a.catalog.panel.Drafts, a.catalog.panel.ProfileDrafts, revision, a.catalog.panelEpoch})
}
func (a *App) catalogPanelToken() string { return "catalog-panel:" + a.catalogPanelKey() }
func cloneCatalogDrafts(in map[string]*catalogDraft) map[string]*catalogDraft {
	out := maps.Clone(in)
	for k, v := range out {
		if v != nil {
			x := *v
			out[k] = &x
		}
	}
	return out
}
func cloneProfileDrafts(in map[string]*connectionform.Draft) map[string]*connectionform.Draft {
	out := maps.Clone(in)
	for k, v := range out {
		if v != nil {
			x := *v
			out[k] = &x
		}
	}
	return out
}
func catalogPanelFact(state catalogstate.State, drafts map[string]*catalogDraft, profiles map[string]*connectionform.Draft, epoch uint64) feature.PanelSummary {
	return feature.PanelSummary{Panel: "catalog", Visible: state.Open, Category: state.Section, Selected: state.Selected, ProfileSelected: state.ProfileSelected, Mode: state.Mode, Session: epoch, Count: len(drafts) + len(profiles), Key: cmdkernel.Key(struct {
		State    catalogstate.State
		Drafts   map[string]*catalogDraft
		Profiles map[string]*connectionform.Draft
	}{state, drafts, profiles})}
}
func (a *App) resolveCatalogPanel(id string, args cmdexec.Args) (*auxiliaryIntent, error) {
	if reason := a.catalogPanelDisabled(id); reason != "" && !(id == "catalog.open" && args.Visible != nil && !*args.Visible && !a.closing) {
		return nil, fmt.Errorf("%s", reason)
	}
	if args.ProjectionToken != "" && args.ProjectionToken != a.catalogPanelToken() {
		return nil, fmt.Errorf("仓库管理状态已变化，请重新查询")
	}
	in := catalogstate.Intent{ID: id, Visible: args.Visible == nil || *args.Visible, Mode: args.Mode, Repository: args.Repository, Kind: args.Kind, Target: args.Target}
	if args.Query != nil {
		in.SetQuery = true
		in.Query = *args.Query
	}
	if id == "catalog.open" && in.Visible && !a.catalog.panel.Open && (a.palette || a.otherWorkspacePanelOpen()) {
		return nil, fmt.Errorf("请先关闭当前面板")
	}
	c := repocatalog.New()
	if a.catalog.store != nil {
		c = a.catalog.store.Snapshot()
	}
	if id == "catalog.select" && args.Repository != "new" {
		ref, _, _, err := c.Lookup(args.Repository)
		if err != nil {
			return nil, err
		}
		in.Repository = ref.SourceID
	}
	if id == "catalog.profile.select" && args.Target != "new" {
		if args.Kind == "connection" {
			if _, ok := c.Connections[args.Target]; !ok {
				return nil, fmt.Errorf("连接配置不存在")
			}
		} else if args.Kind == "execution" {
			if _, ok := c.Executions[args.Target]; !ok {
				return nil, fmt.Errorf("执行配置不存在")
			}
		}
	}
	if args.Sort != "" {
		if a.catalog.job.Busy {
			return nil, fmt.Errorf("请等待仓库验证结束")
		}
		if args.Sort != "recent" && args.Sort != "name" && args.Sort != "custom" {
			return nil, fmt.Errorf("未知仓库排序")
		}
	}
	plan, err := catalogstate.Prepare(a.catalog.panel.State, in)
	if err != nil {
		return nil, err
	}
	v := &catalogPanelIntent{id: id, key: a.catalogPanelKey(), before: a.catalog.panel.State, after: plan.After, drafts: cloneCatalogDrafts(a.catalog.panel.Drafts), profiles: cloneProfileDrafts(a.catalog.panel.ProfileDrafts), storeBefore: c, sort: args.Sort, persistSort: args.Sort != "" && args.Sort != c.Sort, epoch: a.catalog.panelEpoch, jobGeneration: a.catalog.job.Seq}
	if id == "catalog.select" || id == "catalog.open" && in.Visible {
		raw := v.after.Selected
		if id == "catalog.select" {
			raw = args.Repository
		}
		key, d := a.catalogDraftValue(raw)
		d.Baseline = normalizeCatalogBaseline(d.Baseline)
		if d.Baseline == "" && key != "new" {
			d.Baseline = catalogTargetKey(a.initialCatalogDraft(key))
		}
		if v.drafts == nil {
			v.drafts = map[string]*catalogDraft{}
		}
		if raw != key && v.drafts[raw] != nil && v.drafts[key] == nil {
			delete(v.drafts, raw)
			v.renames = append(v.renames, catalogInputRename{"catalog/" + raw + "/", "catalog/" + key + "/"})
		}
		v.after.Selected = key
		v.drafts[key] = &d
	}
	if id == "catalog.profile.select" || (id == "catalog.open" && in.Visible || id == "catalog.section") && (v.after.Section == "connections" || v.after.Section == "executions") {
		kind, target := "execution", "new"
		if v.after.Section == "connections" {
			kind = "connection"
		}
		if id == "catalog.profile.select" {
			kind, target = args.Kind, args.Target
		} else if prefix := kind + "/"; strings.HasPrefix(v.after.ProfileSelected, prefix) {
			target = strings.TrimPrefix(v.after.ProfileSelected, prefix)
		}
		if v.profiles == nil {
			v.profiles = map[string]*connectionform.Draft{}
		}
		d := a.profileDraftValue(kind, target)
		v.profiles[connectionform.Key(kind, target)] = &d
	}
	v.stopJob = id == "catalog.open" && !in.Visible && a.catalog.fromPanel && a.catalog.job.Busy
	before := catalogPanelFact(v.before, a.catalog.panel.Drafts, a.catalog.panel.ProfileDrafts, v.epoch)
	after := catalogPanelFact(v.after, v.drafts, v.profiles, v.epoch)
	if before.Key != after.Key {
		v.epoch++
		after.Session = v.epoch
	}
	v.beforeFact, v.afterFact = before, after
	out := &auxiliaryIntent{catalogPanel: v, before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&v.beforeFact)}}, after: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&v.afterFact)}}}
	if args.Sort != "" {
		before := feature.DescribeCatalog(c)
		after := before
		if v.persistSort {
			planned := c.Clone()
			planned.Sort = v.sort
			planned.Revision++
			after = feature.DescribeCatalog(planned)
		}
		feature.CatalogFact.Set(&out.before, &before)
		feature.CatalogFact.Set(&out.after, &after)
	}
	return out, nil
}
func (a *App) applyCatalogPanel(e *cmdexec.Execution, v *catalogPanelIntent) error {
	if a.closing || a.catalogPanelKey() != v.key || a.catalog.job.Seq != v.jobGeneration {
		return fmt.Errorf("仓库管理状态已变化，请重新查询")
	}
	effects := []cmdkernel.Effect{}
	if v.persistSort {
		if a.catalog.store == nil {
			return fmt.Errorf("仓库目录不可用")
		}
		if err := a.catalog.store.Update(v.storeBefore.Revision, nil, func(c *repocatalog.Catalog) error { c.Sort = v.sort; return nil }); err != nil {
			return err
		}
		b, z := feature.DescribeCatalog(v.storeBefore), feature.DescribeCatalog(a.catalog.store.Snapshot())
		effects = append(effects, cmdkernel.Effect{Kind: "catalog.sorted", Before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.CatalogFact.Of(&b)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{feature.CatalogFact.Of(&z)}}})
	}
	focusCatalog := v.id == "catalog.open" && v.after.Open && a.managementSection != "catalog"
	if v.beforeFact != v.afterFact || focusCatalog {
		after := v.afterFact
		after.FocusRequested = focusCatalog
		kind := "catalog.panel.changed"
		if v.before.Open != v.after.Open {
			kind = "panel.closed"
			if v.after.Open {
				kind = "panel.opened"
			}
		}
		effects = append(effects, cmdkernel.Effect{Kind: kind, Before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&v.beforeFact)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&after)}}})
	}
	if v.stopJob {
		before := feature.TaskSummary{Name: "catalog", Generation: v.jobGeneration}
		after := before
		after.Requested = true
		effects = append(effects, cmdkernel.Effect{Kind: "task.cancel.requested", Before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.TaskFact.Of(&before)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{feature.TaskFact.Of(&after)}}})
	}
	if len(effects) > 0 {
		if err := e.Kernel.CommitGuard(cmdkernel.Guard{}, cmdkernel.Guard{}, effects, func() cmdkernel.StateToken {
			a.installCatalogPanelPlan(v)
			if focusCatalog {
				a.managementSection = "catalog"
			}
			return a.uiStateToken()
		}); err != nil {
			return err
		}
	}
	a.releaseCatalogPanelTask(v)
	if v.id == "catalog.open" && v.after.Open {
		a.coordinatePanelClose(e, "commands")
		a.coordinatePanelClose(e, "ssh")
		a.coordinatePanelClose(e, "navigator")
	}
	return nil
}
func (a *App) installCatalogPanelPlan(v *catalogPanelIntent) {
	a.catalog.panel.interactionError = ""
	a.catalog.panel.interactionRequest = ""
	if v.before.Open != v.after.Open || v.before.Selected != v.after.Selected || v.before.ProfileSelected != v.after.ProfileSelected || v.before.Section != v.after.Section {
		a.catalog.inputSession++
	}
	a.catalog.panel.State = v.after
	a.catalog.panel.Drafts = v.drafts
	a.catalog.panel.ProfileDrafts = v.profiles
	a.catalog.panelEpoch = v.epoch
	a.installCatalogInputRenames(v.renames)
}
func (a *App) releaseCatalogPanelTask(v *catalogPanelIntent) {
	if v != nil && v.stopJob && a.catalog.job.Seq == v.jobGeneration {
		a.catalog.job.Stop()
	}
}
func (a *App) installCatalogInputRenames(renames []catalogInputRename) {
	if a.resume == nil {
		return
	}
	for _, r := range renames {
		for _, positions := range []map[string]inputPosition{a.resume.inputs, a.resume.restoreInputs} {
			for key, pos := range positions {
				if next := catalogstate.RemapInputKey(key, r.from, r.to); next != key {
					positions[next] = pos
					delete(positions, key)
				}
			}
		}
		for _, key := range []*string{&a.resume.focus, &a.resume.restoreFocus, &a.keyboard.pending} {
			*key = catalogstate.RemapInputKey(*key, r.from, r.to)
		}
	}
}
