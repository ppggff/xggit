package app

import (
	"fmt"
	"path"
	"strings"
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

func recentPageID(v navVisit) string {
	if v.TargetVersion != 0 {
		return navID("recent-page", v.Common, v.SourceID, v.Worktree, v.PageKind, fmt.Sprint(v.TargetVersion), v.Target, v.Path)
	}
	return navID("recent-page", v.Common, v.SourceID, v.Worktree, v.PageKind, v.Target, v.Path)
}

func (a *App) recentPageVisit(s *session, id string) (navVisit, error) {
	if s == nil || s.repo == nil || s.current() == nil || s != a.current() || s.unavailable != nil {
		return navVisit{}, fmt.Errorf("当前仓库已变化，请重新选择")
	}
	for _, v := range a.prefs.NavigatorRecent {
		if v.Kind != "page" || recentPageID(v) != id || v.Common != s.repo.Identity() || v.Worktree != s.repo.Path {
			continue
		}
		if v.SourceID != "" {
			ref, ok := a.catalogLookup(s.repo.Location())
			if !ok || ref.SourceID != v.SourceID {
				return v, fmt.Errorf("仓库来源已变化，请重新选择")
			}
		}
		if reason := validVisitTarget(v); reason != "" {
			return v, fmt.Errorf("%s", reason)
		}
		if v.PageKind != "file" && v.PageKind != "blame" {
			if recentPageMatch(s, v) != nil {
				return v, nil
			}
			if reason := recentTypedRebuildReason(v); reason != "" {
				return v, fmt.Errorf("%s", reason)
			}
			return v, nil
		}
		if !fixedFileRevision(v.Target) || v.Path == "" || v.Path == "." || path.IsAbs(v.Path) || path.Clean(v.Path) != v.Path || v.Path == ".." || strings.HasPrefix(v.Path, "../") || strings.ContainsRune(v.Path, 0) {
			return v, fmt.Errorf("最近页面的版本或路径无效")
		}
		return v, nil
	}
	return navVisit{}, fmt.Errorf("最近页面记录已不存在，请重新选择")
}

func recentPageMatch(s *session, v navVisit) *page {
	if validVisitTarget(v) != "" {
		return nil
	}
	for _, p := range s.pages.All() {
		if p.kind == v.PageKind && p.repo.Identity() == v.Common && p.repo.Path == v.Worktree && navPageLocator(p) == v.Target && navPagePath(p) == v.Path {
			return p
		}
	}
	return nil
}

func (a *App) recentPageStates(s *session) []UIRecentPageState {
	out := []UIRecentPageState{}
	index := recentPageIndex(s, a.prefs.NavigatorRecent)
	for _, v := range a.prefs.NavigatorRecent {
		if v.Kind != "page" || v.Common != s.repo.Identity() || v.Worktree != s.repo.Path {
			continue
		}
		state := UIRecentPageState{ID: recentPageID(v), Kind: v.PageKind, Target: v.Target, TargetVersion: v.TargetVersion, Path: v.Path, PageTarget: clonePageTarget(v.PageTarget), IdentityOnly: v.TargetVersion == pageTargetVersion && v.PageTarget == nil}
		if v.TargetVersion == 0 {
			state.Revision = v.Target
		} else if v.PageTarget != nil {
			state.Revision = v.PageTarget.Revision
		}
		p, reason := a.recentPageStatus(s, v, index)
		state.Disabled = a.tr(reason)
		if p != nil {
			state.PageID = p.id
		}
		out = append(out, state)
	}
	return out
}

// Fixed file and blame visits are resolved by their primary-read command path.
func (a *App) openRecentPage(e *uiCommandExecution, s *session, target navVisit) {
	if p := recentPageMatch(s, target); p != nil {
		cancelResultOpen(s)
		a.activateRecentReader(e, p, target)
		return
	}
	a.rebuildRecentTypedPage(e, s, target)
}

func (a *App) activateRecentReader(e *uiCommandExecution, p *page, target navVisit) {
	v := e.lifecycle
	a.whenReadingReady(v, p, func() {
		if recentPageMatch(v.owner, target) != p {
			e.fail("target_changed", a.tr("页面目标已变化，请重新选择"))
			return
		}
		a.activateLifecyclePage(v.owner, p)
	})
}
