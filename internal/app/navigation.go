package app

// Cross-feature coordination. One trail per repository, shared by its tabs. Page pointers
// keep loaded view state alive. Closing a tab removes its trail entries.

import (
	"xggit/internal/feature/body"
	"xggit/internal/feature/history"
	"xggit/internal/feature/navigator"
	"xggit/internal/gitread"
)

// The trail owns a visit's frozen values. Its opaque handles are bound to
// this application's page, saved workspace and immutable history series.
type visit = navigator.ReadingStop[*page, savedPage, history.Series]
type navigation = navigator.Trail[*page, visit]

// A frozen reading can only move inside the same installed document.
// Pending transitions still own the identity of their original checkpoint.
func visitDocuments(p *page, saved *savedPage) (body.Documents, bool) {
	if saved == nil || saved.Reading == nil || p.repo == nil || p.fileBody.Model() == nil || p.restoreUnfinished() || p.detail.Pending() || p.compare.Visiting() ||
		p.ID() != saved.PageID || p.repo.Location() != saved.Path || p.CommitID() != saved.Commit || p.bodyCheckpointTarget() != saved.bodyCheckpointTarget() {
		return body.Documents{}, false
	}
	return readVerifiedDocumentsFields(saved.Reading), true
}

// A line reveal reaches its actual position during layout, after the visit
// was recorded. The handoff captures the validated pose before losing focus.
func departingViewport(p *page, saved *savedPage) *savedPage {
	prior, ok := visitDocuments(p, saved)
	if !ok {
		return saved
	}
	docs, moved := prior.AtViewport(p.fileBody, p.bodyViewport, p.bodySurface())
	if !moved {
		return saved
	}
	next, reading := *saved, *saved.Reading
	writeVerifiedDocumentsFields(&reading, docs)
	next.Reading = &reading
	return &next
}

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
