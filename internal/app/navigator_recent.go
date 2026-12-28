package app

// Cross-feature coordination. Bind saved locations to live pages and their reading commands.

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/navigator"
)

type UIRecentPageState struct {
	Target        string         `json:"target"`
	TargetVersion int            `json:"targetVersion"`
	PageTarget    *navPageTarget `json:"targetDetails,omitempty"`
	IdentityOnly  bool           `json:"identityOnly,omitempty"`
	ID            string         `json:"id"`
	Kind          string         `json:"kind"`
	Revision      string         `json:"revision"`
	Path          string         `json:"path"`
	PageID        string         `json:"openPageId,omitempty"`
	Disabled      string         `json:"disabledReason,omitempty"`
}

func (a *App) recentPageVisit(s *session, id string) (navVisit, error) {
	if s == nil || s.repo == nil || s.current() == nil || s != a.current() || s.unavailable.Present() {
		return navVisit{}, fmt.Errorf("当前仓库已变化，请重新选择")
	}
	for _, v := range a.prefs.NavigatorRecent.All() {
		if v.Kind != "page" || navigator.RecordID(v) != id || v.Common != s.repo.Identity() || v.Worktree != s.repo.Path {
			continue
		}
		if v.SourceID != "" {
			ref, ok := a.catalogLookup(s.repo.Location())
			if !ok || ref.SourceID != v.SourceID {
				return v, fmt.Errorf("仓库来源已变化，请重新选择")
			}
		}
		if reason := navigator.InvalidTarget(v); reason != "" {
			return v, fmt.Errorf("%s", reason)
		}
		if !v.PageKind.Traits().ByPath {
			if recentPageMatch(s, v) != nil {
				return v, nil
			}
			if reason := recentTypedRebuildReason(v); reason != "" {
				return v, fmt.Errorf("%s", reason)
			}
			return v, nil
		}
		if !navigator.ValidFile(v) {
			return v, fmt.Errorf("最近页面的版本或路径无效")
		}
		return v, nil
	}
	return navVisit{}, fmt.Errorf("最近页面记录已不存在，请重新选择")
}

func recentPageMatch(s *session, v navVisit) *page {
	if navigator.InvalidTarget(v) != "" {
		return nil
	}
	key := v.ReadingKey()
	return chooseReadingPage(s, s.repo, func(p *page) bool { return p.matchesReading(key) })
}

func (a *App) recentPageStates(s *session) []UIRecentPageState {
	out := []UIRecentPageState{}
	index := recentPageIndex(s, a.prefs.NavigatorRecent)
	for _, v := range a.prefs.NavigatorRecent.All() {
		if v.Kind != "page" || v.Common != s.repo.Identity() || v.Worktree != s.repo.Path {
			continue
		}
		state := UIRecentPageState{ID: navigator.RecordID(v), Kind: string(v.PageKind), Target: v.Target, TargetVersion: v.TargetVersion, Path: v.Path, PageTarget: navigator.CloneTarget(v.PageTarget), IdentityOnly: v.TargetVersion == navigator.TargetVersion && v.PageTarget == nil}
		if v.TargetVersion == 0 {
			state.Revision = v.Target
		} else if v.PageTarget != nil {
			state.Revision = v.PageTarget.Revision
		}
		p, reason := a.recentPageStatus(s, v, index)
		state.Disabled = a.tr(reason)
		if p != nil {
			state.PageID = p.ID()
		}
		out = append(out, state)
	}
	return out
}

// Fixed file and blame visits are resolved by their primary-read command path.
func (a *App) openRecentPage(e *cmdexec.Execution, s *session, target navVisit) {
	if p := recentPageMatch(s, target); p != nil {
		cancelResultOpen(s)
		a.activateRecentReader(e, p, target)
		return
	}
	a.rebuildRecentTypedPage(e, s, target)
}

func (a *App) activateRecentReader(e *cmdexec.Execution, p *page, target navVisit) {
	v := lifecycleOf(e)
	a.whenReadingReady(v, p, func() {
		if recentPageMatch(v.owner, target) != p {
			e.Fail("target_changed", a.tr("页面目标已变化，请重新选择"))
			return
		}
		a.activateLifecyclePage(v.owner, p)
	})
}
