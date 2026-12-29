package app

// Cross-feature coordination. One trail per repository, shared by its tabs. Page pointers
// keep loaded view state alive. Closing a tab removes its trail entries.

import (
	"xggit/internal/feature/navigator"

	"xggit/internal/feature/history"
	"xggit/internal/gitread"
)

// The trail owns a visit's frozen values. Its opaque handles are bound to
// this application's page, saved workspace and immutable history series.
type visit = navigator.ReadingStop[*page, savedPage, history.Series]
type navigation = navigator.Trail[*page, visit]

// The workspace remains opaque to the trail. Detach request headers
// before sharing a tip slice on a provisional restore snapshot.
func freezeVisit(n navigation, v visit) visit {
	if v.Page.repo == nil {
		return v
	}
	return v.Freeze(n, v.Page.compare.Visiting(), largeVisitTips,
		func(p *page) *savedPage { snapshot := capturePage(p); snapshot.Inputs = nil; return &snapshot },
		func(v *savedPage) navigator.FrozenTips { return navigator.FrozenTips{Path: v.Path, Tips: v.Query.Tips} },
		shareVisitTips)
}
func shareVisitTips(saved *savedPage, previous []string, cold bool) *savedPage {
	if cold {
		snapshot := *saved
		if request := snapshot.RequestedQuery; request != nil {
			copy := *request
			snapshot.RequestedQuery = &copy
		}
		if failure := snapshot.FailedQuery; failure != nil {
			copy := *failure
			snapshot.FailedQuery = &copy
		}
		saved = &snapshot
	}
	saved.shareFrozenTips(previous)
	return saved
}
func releaseSupersededWindows(n navigation, p *page) navigation {
	if p.repo == nil {
		return n
	}
	current := navigator.InstalledWindow[*page, history.Series]{Page: p, Window: p.timeline.Series(), Remote: p.repo.Endpoint.Host != "", History: hasHistory(p), Restoring: p.restorePending(), Comparing: p.compare.Visiting(), PageID: p.ID(), Location: p.repo.Location()}
	return navigator.ReleaseWindows(n, current, func(saved *savedPage) navigator.SavedWindow {
		return navigator.SavedWindow{PageID: saved.PageID, Path: saved.Path, Commit: saved.Commit, Count: saved.LoadedCount, Target: saved.target()}
	}, func(stop visit) bool { return navigationContextChanged(p, stop) })
}
func shareWindow(n navigation, v visit) navigation {
	return navigator.ShareWindow(n, v, v.Page.timeline.Series(), history.ParkedCommits, releaseSupersededWindows)
}

func replaceVisit(n navigation, index int, v visit) navigation {
	n = shareWindow(n, v)
	return n.Replaced(index, freezeVisit(n, v))
}
func pushVisit(n navigation, v visit) navigation {
	return navigator.PushReading(n, v, freezeVisit, shareWindow)
}

// workPages is the explicit worktree-main registry; content kind is not a role.
// An additional ordinary history tab must never replace the primary slot.
func (s *session) isWorktreeMain(p *page) bool {
	if p == nil || p.repo == nil {
		return false
	}
	return s.workPages[p.repo.Path] == p || p.restoreParked() && s.workPages[gitread.Placeholder(p.restoreLocation()).Path] == p
}
