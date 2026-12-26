package app

import (
	"fmt"
	"maps"
	"slices"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/catalog"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

// catalogSourceIntent is a command that makes an entry open another source. The
// catalog knows how; the open sessions of the entry are replaced here.
type catalogSourceIntent struct {
	change                *catalog.Rebinding
	binding               *gitread.Binding
	firstGeneration       uint64
	owners                []*catalogSourceOwner
	foreground            *session
	focusCanceled         bool
	installed, navigation bool
	owner                 *session
	page                  *page
	result                catalogSourceResult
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
	unavailable unavailableSession
	fences      map[*page]catalogSourcePageFence
}

type catalogSourcePageFence struct {
	guard cmdkernel.Guard
	key   string
}

func catalogSourceCommand(id string) bool {
	return id == catalog.ConfigureSourceCommand || id == catalog.SelectSourceCommand
}

func catalogSourcePageKey(p *page) string {
	return cmdkernel.Key(struct {
		Kind, Revision, Path string
		Comparison           gitread.Comparison
		Mode, Side, Parent   int
		Selection            uint64
		Query                gitread.Query
	}{string(p.kind), p.sourceRev, p.currentPath, p.Comparison, p.mode, p.Side, p.info.Parent(), p.timeline.Selected().Revision(), p.timeline.Query()})
}

func (a *App) resolveCatalogSource(id string, args cmdexec.Args) (*catalogSourceIntent, error) {
	if reason := a.catalogChangeDisabled(); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	if a.win == nil && a.uiPost == nil {
		return nil, fmt.Errorf("此命令需要应用窗口")
	}
	h, v := a.catalogHost(), &catalogSourceIntent{firstGeneration: a.catalog.Slot().Seq + 1, foreground: a.current()}
	var err error
	switch id {
	case catalog.ConfigureSourceCommand:
		v.change, err = catalog.PrepareConfigured(h, args.Repository, catalogFields(args), args.ProjectionToken)
	case catalog.SelectSourceCommand:
		if v.change, err = catalog.PrepareSelected(h, args.Repository, args.Target, args.ProjectionToken); err == nil {
			if saved, ok := a.catalogReading(v.change.Reference()); ok {
				v.change.Reopen(gitread.Placeholder(saved.Path).Path)
			}
		}
	default:
		err = fmt.Errorf("未知来源命令")
	}
	if err != nil {
		return nil, err
	}
	if err := v.change.Reach(a.gitExecutor()); err != nil {
		return nil, err
	}
	base := v.change.Base()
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
		if s.undoRun.busy {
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
	v.binding, err = a.bindingForTask(v.change.Executor())
	if err != nil {
		return nil, err
	}
	v.result = catalogSourceResult{EntryID: base.EntryID, SourceID: v.change.Reference().SourceID}
	return v, nil
}

func (a *App) catalogSourceOwnersValid(v *catalogSourceIntent) bool {
	live := 0
	for _, s := range a.sessions.All() {
		ref, ok := a.catalogRefForSession(s)
		if !ok || ref.EntryID != v.change.Base().EntryID {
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
		if original == nil || original.ref != ref || s.current() != original.active || !s.unavailable.SameRecord(original.unavailable) || s.undoRun.busy || !slices.Equal(s.pages.Snapshot(), original.pages) || !maps.Equal(s.workPages, original.workPages) {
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

func (a *App) catalogSourceValid(v *catalogSourceIntent) error {
	if err := v.change.Valid(a.catalogHost()); err != nil {
		return err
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
	if v.owner == nil || v.page == nil || v.owner.unavailable.Present() || a.liveOpenPageGuard(v.owner, v.page).SourceEpoch == 0 {
		return fmt.Errorf("已安装的来源页面已关闭或替换")
	}
	return nil
}
