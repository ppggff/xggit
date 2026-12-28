package app

// Cross-feature coordination. Check the page, history selection, result list and focus before
// allowing navigation.

import (
	"xggit/internal/feature/pages"
)

// Capture before dispatch, not after the first read has already completed.
// This value holds no page or repository reference. A tab switch away and
// back, a replaced source, or a new selection invalidates the old request.
type readingFence struct {
	focus navigationFocus
	readingSelectionFence
}

// An explicit in-page read can finish in the background. It still has to match
// the same page and selection before publishing.
type readingSelectionFence = pages.SelectionFence

func (a *App) captureReadingSelection(s *session, p *page) readingSelectionFence {
	f := pages.SelectionFence{Guard: a.historyOwnerGuard(s, p), Revision: p.timeline.Selected().Revision()}
	if p.Kind().Traits().ResultList() {
		f.Result = resultSelectionToken(p)
	}
	return f
}
func (s *session) focusJobs() pages.FocusJobs {
	return pages.FocusJobs{Locate: s.locateJob.Seq, Work: s.workJob.Seq, Recent: s.recentJob.Seq}
}
func (a *App) readingFence(s *session, p *page) readingFence {
	return readingFence{focus: a.navigationFocus(), readingSelectionFence: a.captureReadingSelection(s, p)}
}

func (f readingFence) current(a *App, s *session, p *page) bool {
	return !a.closing && a.foregroundPage(s, p) && f.focus == a.navigationFocus() &&
		f.Guard.Matches(a.liveOpenPageGuard(s, p)) && f.Matches(p.timeline.Selected().Revision(), func() string { return resultSelectionToken(p) })
}

func (a *App) canActivateDestination(v *readLifecycleIntent) bool {
	return v.focusJobs.MayActivate(v.activate, func() bool { return v.fence.current(a, v.owner, v.focus) }, func() pages.FocusJobs { return v.owner.focusJobs() })
}

// Authorization and picker lifetime are additional constraints. Neither may
// replace validation of the visible origin.
func (a *App) readingStillCurrent(v *readLifecycleIntent) bool {
	if v.fixedFile != nil {
		return a.fixedFileFence(v.fixedFile)
	}
	if !v.fence.current(a, v.owner, v.origin) || a.workspaceModalOpen() {
		return false
	}
	return v.cliShow == nil || a.cliShowCurrent(v)
}
