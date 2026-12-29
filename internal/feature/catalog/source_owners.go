package catalog

import (
	"fmt"
	"iter"
	"maps"

	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

type SourceResult struct {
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

// PageIdentity is checked in addition to the session and page generations.
// A changed selection, comparison or detail mode invalidates a pending switch.
type PageIdentity struct {
	Kind, Revision, Path string
	Comparison           gitread.Comparison
	Mode, Side, Parent   int
	Selection            uint64
	Query                gitread.Query
}

func (p PageIdentity) Key() string { return cmdkernel.Key(p) }

type pageFence struct {
	guard cmdkernel.Guard
	key   string
}

// Inspect the mounted tabs and parked worktrees without borrowing a
// writable slice or map. Capture owns the only stored copies. Current
// can compare a live page order without constructing another snapshot.
type SourceView[S, P comparable, W interface{ SameRecord(W) bool }] struct {
	LiveSessions[S]
	Active        func(S) P
	PageCount     func(S) int
	PageAt        func(S, int) P
	WorkPages     func(S) iter.Seq2[string, P]
	OfflineRecord func(S) W
	Guard         func(S, P) cmdkernel.Guard
	Key           func(P) string
}

// SourceOwner freezes original page identities, including background
// worktrees not represented by any visible tab.
type SourceOwner[S, P comparable, W any] struct {
	session S
	ref     repocatalog.Reference
	active  P
	pages   []P
	work    map[string]P
	offline W
	fences  map[P]pageFence
}

type SourceOwners[S, P comparable, W any] []*SourceOwner[S, P, W]

func (v SourceView[S, P, W]) Capture(entry string) (SourceOwners[S, P, W], error) {
	seen := map[string]bool{}
	var out SourceOwners[S, P, W]
	var none P
	for _, s := range v.All {
		ref, ok := v.Reference(s)
		if !ok || ref.EntryID != entry {
			continue
		}
		if seen[ref.SourceID] {
			return nil, fmt.Errorf("同一来源的会话集合不唯一，原现场已保留")
		}
		seen[ref.SourceID] = true
		if v.UndoBusy(s) {
			return nil, fmt.Errorf("请等待撤销或重做结束，原来源已保留")
		}
		active, count := v.Active(s), v.PageCount(s)
		if active == none || count == 0 {
			return nil, fmt.Errorf("来源页面合同不完整")
		}
		pages := make([]P, count)
		for i := range pages {
			pages[i] = v.PageAt(s, i)
		}
		o := &SourceOwner[S, P, W]{session: s, ref: ref, active: active, pages: pages, work: maps.Collect(v.WorkPages(s)), offline: v.OfflineRecord(s), fences: map[P]pageFence{}}
		capture := func(p P) error {
			if p == none {
				return fmt.Errorf("来源工作区页面合同不完整")
			}
			if _, ok := o.fences[p]; !ok {
				o.fences[p] = pageFence{guard: v.Guard(s, p), key: v.Key(p)}
			}
			return nil
		}
		for _, p := range pages {
			if err := capture(p); err != nil {
				return nil, err
			}
		}
		for _, p := range o.work {
			if err := capture(p); err != nil {
				return nil, err
			}
		}
		out = append(out, o)
	}
	return out, nil
}

func (v SourceView[S, P, W]) samePages(s S, original *SourceOwner[S, P, W]) bool {
	if v.PageCount(s) != len(original.pages) {
		return false
	}
	for i, page := range original.pages {
		if v.PageAt(s, i) != page {
			return false
		}
	}
	count := 0
	for path, page := range v.WorkPages(s) {
		if old, ok := original.work[path]; !ok || old != page {
			return false
		}
		count++
	}
	return count == len(original.work)
}

func (v SourceView[S, P, W]) Current(entry string, owners SourceOwners[S, P, W]) bool {
	live := 0
	for _, s := range v.All {
		ref, ok := v.Reference(s)
		if !ok || ref.EntryID != entry {
			continue
		}
		live++
		var original *SourceOwner[S, P, W]
		for _, candidate := range owners {
			if candidate.session == s {
				original = candidate
				break
			}
		}
		if original == nil || original.ref != ref || v.Active(s) != original.active || !v.OfflineRecord(s).SameRecord(original.offline) || v.UndoBusy(s) || !v.samePages(s, original) {
			return false
		}
		for p, fence := range original.fences {
			if !fence.guard.Matches(v.Guard(s, p)) || fence.key != v.Key(p) {
				return false
			}
		}
	}
	return live == len(owners)
}

func (owners SourceOwners[S, P, W]) Prior(ref repocatalog.Reference) *SourceOwner[S, P, W] {
	for _, candidate := range owners {
		if candidate.ref == ref {
			return candidate
		}
	}
	return nil
}

func (owners SourceOwners[S, P, W]) Validate(installed, canceled bool, current func() bool, front func() S, live func() bool) error {
	if installed {
		if !live() {
			return fmt.Errorf("已安装的来源页面已关闭或替换")
		}
		return nil
	}
	if !current() {
		return fmt.Errorf("原来源页面或运行身份已变化")
	}
	if canceled {
		for _, owner := range owners {
			if owner.session == front() {
				return fmt.Errorf("原来源已有较晚导航，请重新提交切换")
			}
		}
	}
	return nil
}

// Reuse only changes the detached proposal. A single public page ID must
// never select two different live pages.
func (o *SourceOwner[S, P, W]) Reuse(pages []P, work map[string]P, id func(P) string) error {
	oldPages := map[string]P{}
	for p := range o.fences {
		key := id(p)
		if prior, ok := oldPages[key]; ok && prior != p {
			return fmt.Errorf("来源页面身份不唯一，原现场已保留")
		}
		oldPages[key] = p
	}
	for i, p := range pages {
		if prior, ok := oldPages[id(p)]; ok {
			pages[i] = prior
		}
	}
	for path, p := range work {
		if prior, ok := oldPages[id(p)]; ok {
			work[path] = prior
		}
	}
	return nil
}

func (o *SourceOwner[S, P, W]) Session() S                       { return o.session }
func (o *SourceOwner[S, P, W]) Active() P                        { return o.active }
func (o *SourceOwner[S, P, W]) Reference() repocatalog.Reference { return o.ref }

// Release drops all live instances and page fences when the execution ends.
func (owners SourceOwners[S, P, W]) Release() {
	for _, o := range owners {
		*o = SourceOwner[S, P, W]{ref: o.ref}
	}
}
