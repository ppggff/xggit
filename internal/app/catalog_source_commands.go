package app

import (
	"fmt"
	"maps"
	"slices"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

// A source transition owns the catalog choice and the exact runtime collection
// it may retire. Resolving it never borrows a saved UI draft or executes reads.
type catalogSourceIntent struct {
	id                      string
	args                    cmdexec.Args
	store                   *repocatalog.Store
	before                  repocatalog.Catalog
	base, target            repocatalog.Reference
	candidate, submitted    catalogDraft
	location, expected      string
	validatedIdentity       string
	executor                gitread.Executor
	binding                 *gitread.Binding
	firstGeneration         uint64
	owners                  []*catalogSourceOwner
	foreground              *session
	origin                  *page
	draftKey, panelKey      string
	fromPanel, ownsDraft    bool
	archived, focusCanceled bool
	saved, installed        bool
	choiceKey               string
	owner                   *session
	page                    *page
	installation            *catalogSourceInstallation
	navigation              bool
	result                  catalogSourceResult
}

type catalogSourceResult struct {
	EntryID               string `json:"entryId"`
	SourceID              string `json:"sourceId"`
	Validated             bool   `json:"validated"`
	CatalogSaved          bool   `json:"catalogSaved"`
	SnapshotSaved         bool   `json:"snapshotSaved"`
	PreviousSnapshotSaved bool   `json:"previousSnapshotSaved"`
	ReusedSession         bool   `json:"reusedSession"`
	Retired               int    `json:"retired"`
	Installed             bool   `json:"installed"`
	ReadingReady          bool   `json:"readingReady"`
}

type catalogSourceOwner struct {
	owner       *session
	ref         repocatalog.Reference
	active      *page
	pages       []*page
	workPages   map[string]*page
	unavailable *savedSession
	fences      map[*page]catalogSourcePageFence
}

type catalogSourcePageFence struct {
	guard cmdkernel.Guard
	key   string
}

func catalogSourceCommand(id string) bool {
	return id == "repo.source.configure" || id == "repo.source.select"
}

func errSourceChanged() error { return fmt.Errorf("仓库身份已变化，原配置和页面保持") }

func catalogSourcePageKey(p *page) string {
	return cmdkernel.Key(struct {
		Kind, Revision, Path string
		Comparison           gitread.Comparison
		Mode, Side, Parent   int
		Selection            uint64
		Query                gitread.Query
	}{string(p.kind), p.sourceRev, p.currentPath, p.Comparison, p.mode, p.Side, p.parent, p.selected.revision, p.query})
}

func (a *App) resolveCatalogSource(id string, args cmdexec.Args) (*catalogSourceIntent, error) {
	if !catalogSourceCommand(id) {
		return nil, fmt.Errorf("未知来源命令")
	}
	if reason := a.catalogChangeDisabled(); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	if a.win == nil && a.uiPost == nil {
		return nil, fmt.Errorf("此命令需要应用窗口")
	}
	if args.ProjectionToken != "" && args.ProjectionToken != a.catalogPanelToken() {
		return nil, fmt.Errorf("仓库管理状态已变化，请重新查询")
	}
	args.Present = maps.Clone(args.Present)
	if args.Favorite != nil {
		value := *args.Favorite
		args.Favorite = &value
	}
	c := a.catalog.store.Snapshot()
	base, entry, _, err := c.Lookup(args.Repository)
	if err != nil {
		return nil, err
	}
	v := &catalogSourceIntent{id: id, args: args, store: a.catalog.store, before: c, base: base, draftKey: base.SourceID, archived: entry.Archived, fromPanel: a.catalog.panel.Open, firstGeneration: a.catalog.job.Seq + 1, foreground: a.current()}
	if v.foreground != nil {
		v.origin = v.foreground.current()
	}
	key := base.SourceID
	if id == "repo.source.select" {
		source, ok := entry.Sources[args.Target]
		if !ok {
			return nil, fmt.Errorf("来源不属于此仓库")
		}
		key, v.expected = source.ID, source.CanonicalIdentity
		v.target = repocatalog.Reference{EntryID: base.EntryID, SourceID: source.ID}
	}
	d := a.initialCatalogDraft(key)
	if id == "repo.source.select" {
		if saved, ok := a.catalogReading(v.target); ok {
			d.Path = gitread.Placeholder(saved.Path).Path
		}
	} else {
		if args.Present["kind"] && args.Kind != d.Kind {
			d.Connection, d.Execution = "", ""
			d.Adapter = "local"
			if args.Kind == "ssh-git" {
				d.Adapter = "ssh-native"
			}
		}
		for field, value := range map[string]*string{"kind": &d.Kind, "path": &d.Path, "host": &d.Host, "user": &d.User, "port": &d.Port, "git": &d.Git, "python": &d.Python, "adapter": &d.Adapter, "connection": &d.Connection, "execution": &d.Execution, "name": &d.Name, "group": &d.Group} {
			if args.Present[field] {
				*value = catalogArgumentText(args, field)
			}
		}
		if args.Favorite != nil {
			d.Favorite = *args.Favorite
		}
		// An explicit program/endpoint edit detaches the corresponding shared
		// choice unless that choice was itself explicitly selected in this batch.
		if !args.Present["execution"] && (args.Present["git"] || args.Present["python"] || args.Present["adapter"]) {
			d.Execution = ""
		}
		if !args.Present["connection"] && (args.Present["host"] || args.Present["user"] || args.Present["port"]) {
			d.Connection = ""
		}
	}
	v.candidate, v.submitted = d, d
	v.location, v.executor, err = a.catalogCandidate(d)
	if err != nil {
		return nil, err
	}
	if ref, ok := c.Resolve(v.location); ok {
		if ref.EntryID != base.EntryID {
			return nil, fmt.Errorf("目标已由其他仓库条目管理")
		}
		v.target = ref
		v.expected = c.Entries[ref.EntryID].Sources[ref.SourceID].CanonicalIdentity
	}
	seen := map[string]bool{}
	for _, s := range a.sessions.All() {
		ref, ok := a.catalogRefForSession(s)
		if !ok || ref.EntryID != base.EntryID {
			continue
		}
		if seen[ref.SourceID] {
			return nil, fmt.Errorf("同一来源的会话集合不唯一，原现场已保留")
		}
		seen[ref.SourceID] = true
		if s.undo.busy {
			return nil, fmt.Errorf("请等待撤销或重做结束，原来源已保留")
		}
		if s.current() == nil || s.pages.Len() == 0 {
			return nil, fmt.Errorf("来源页面合同不完整")
		}
		owner := &catalogSourceOwner{owner: s, ref: ref, active: s.current(), pages: s.pages.Snapshot(), workPages: maps.Clone(s.workPages), unavailable: s.unavailable, fences: map[*page]catalogSourcePageFence{}}
		for _, p := range append(s.pages.Snapshot(), slices.Collect(maps.Values(s.workPages))...) {
			if p == nil {
				return nil, fmt.Errorf("来源工作区页面合同不完整")
			}
			owner.fences[p] = catalogSourcePageFence{guard: a.historyOwnerGuard(s, p), key: catalogSourcePageKey(p)}
		}
		v.owners = append(v.owners, owner)
	}
	selected := a.catalog.panel.Selected
	if ref, ok := c.Resolve(selected); ok {
		selected = ref.SourceID
	}
	if id == "repo.source.configure" && a.catalog.panel.Open && (a.catalog.panel.Section == "" || a.catalog.panel.Section == "repositories") && selected == v.draftKey {
		if raw := a.catalog.panel.Drafts[v.draftKey]; raw != nil && sameCatalogDraft(*raw, v.submitted) {
			v.ownsDraft = true
		}
	}
	v.panelKey = a.catalogWritePanelKey(v.draftKey)
	v.binding, err = a.bindingForTask(v.executor)
	if err != nil {
		return nil, err
	}
	v.result = catalogSourceResult{EntryID: base.EntryID, SourceID: v.target.SourceID}
	return v, nil
}

func (a *App) catalogSourceOwnersValid(v *catalogSourceIntent) bool {
	live := 0
	for _, s := range a.sessions.All() {
		ref, ok := a.catalogRefForSession(s)
		if !ok || ref.EntryID != v.base.EntryID {
			continue
		}
		live++
		var original *catalogSourceOwner
		for _, candidate := range v.owners {
			if candidate.owner == s {
				original = candidate
				break
			}
		}
		if original == nil || original.ref != ref || s.current() != original.active || s.unavailable != original.unavailable || s.undo.busy || !slices.Equal(s.pages.Snapshot(), original.pages) || !maps.Equal(s.workPages, original.workPages) {
			return false
		}
		for p, fence := range original.fences {
			if !fence.guard.Matches(a.historyOwnerGuard(s, p)) || fence.key != catalogSourcePageKey(p) {
				return false
			}
		}
	}
	return live == len(v.owners)
}

// Prepare only the actually validated target. This calculation neither saves
// the catalog nor installs/retires sessions, and omitted metadata stays applied.
func (a *App) prepareObservedCatalogSource(v *catalogSourceIntent, r *gitread.Repo) (repocatalog.Catalog, repocatalog.Reference, error) {
	if v == nil || r == nil || !v.result.Validated || v.validatedIdentity == "" || v.validatedIdentity != r.Identity() {
		return repocatalog.Catalog{}, repocatalog.Reference{}, fmt.Errorf("缺少实际来源验证事实")
	}
	if v.expected != "" && r.Identity() != v.expected {
		return repocatalog.Catalog{}, repocatalog.Reference{}, errSourceChanged()
	}
	next := v.before.Clone()
	d := v.candidate
	execution, connection, err := a.installCandidateProfiles(&next, d, v.executor)
	if err != nil {
		return repocatalog.Catalog{}, repocatalog.Reference{}, err
	}
	source := repocatalog.Source{Kind: repocatalog.Kind(d.Kind), ExecutionID: execution, CanonicalIdentity: r.Identity(), TargetObserved: true, WorktreeLocations: []string{v.location, r.Location()}}
	if source.Kind == repocatalog.LocalGit {
		source.Local = &repocatalog.LocalLocation{Path: r.Path}
	} else {
		source.SSH = &repocatalog.SSHLocation{ConnectionID: connection, Path: r.Path}
	}
	ref, err := next.BindSource(v.base.SourceID, source, []string{v.location, r.Location()})
	if err != nil {
		return repocatalog.Catalog{}, repocatalog.Reference{}, err
	}
	if v.id == "repo.source.configure" {
		var name, group *string
		if v.args.Present["name"] {
			name = &d.Name
		}
		if v.args.Present["group"] {
			group = &d.Group
		}
		if _, err := next.Manage(ref.SourceID, name, group, v.args.Favorite, "", nil); err != nil {
			return repocatalog.Catalog{}, repocatalog.Reference{}, err
		}
	}
	return next, ref, nil
}

func catalogSourceChoiceKey(c repocatalog.Catalog, ref repocatalog.Reference) string {
	entry, ok := c.Entries[ref.EntryID]
	if !ok || entry.DefaultSourceID != ref.SourceID {
		return ""
	}
	source, ok := entry.Sources[ref.SourceID]
	if !ok {
		return ""
	}
	execution, ok := c.Executions[source.ExecutionID]
	if !ok {
		return ""
	}
	var connection repocatalog.ConnectionProfile
	if source.SSH != nil {
		connection, ok = c.Connections[source.SSH.ConnectionID]
		if !ok {
			return ""
		}
	}
	return cmdkernel.Key(struct {
		Source     repocatalog.Source
		Execution  repocatalog.ExecutionProfile
		Connection repocatalog.ConnectionProfile
		Default    string
		Archived   bool
	}{source, execution, connection, entry.DefaultSourceID, entry.Archived})
}

func (a *App) catalogSourceValid(v *catalogSourceIntent) error {
	if v == nil || a.closing || v.store == nil || a.catalog.store != v.store {
		return fmt.Errorf("来源目录或存储已变化")
	}
	if !v.saved {
		if v.store.Snapshot().Revision != v.before.Revision {
			return fmt.Errorf("来源目录已变化，请重新查询")
		}
		if v.fromPanel && a.catalogWritePanelKey(v.draftKey) != v.panelKey {
			return fmt.Errorf("原来源管理会话或草稿已变化")
		}
	} else if v.choiceKey == "" || catalogSourceChoiceKey(v.store.Snapshot(), v.target) != v.choiceKey {
		return fmt.Errorf("已保存的来源选择已变化")
	}
	if !v.installed {
		if !a.catalogSourceOwnersValid(v) {
			return fmt.Errorf("原来源页面或运行身份已变化")
		}
		if v.focusCanceled {
			for _, owner := range v.owners {
				if a.current() == owner.owner {
					return fmt.Errorf("原来源已有较晚导航，请重新提交切换")
				}
			}
		}
		return nil
	}
	if v.owner == nil || v.page == nil || v.owner.unavailable != nil || a.liveOpenPageGuard(v.owner, v.page).SourceEpoch == 0 {
		return fmt.Errorf("已安装的来源页面已关闭或替换")
	}
	return nil
}
