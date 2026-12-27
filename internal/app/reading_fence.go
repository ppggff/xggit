package app

// Cross-feature coordination. Check the page, history selection, result list and focus before
// allowing navigation.

import (
	"xggit/internal/cmdkernel"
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
type readingSelectionFence struct {
	guard     cmdkernel.Guard
	selection uint64
	result    string
}

func (a *App) captureReadingSelection(s *session, p *page) readingSelectionFence {
	f := readingSelectionFence{guard: a.historyOwnerGuard(s, p), selection: p.timeline.Selected().Revision()}
	if p.kind.Traits().ResultList() {
		f.result = resultSelectionToken(p)
	}
	return f
}

func (f readingSelectionFence) matchesSelection(p *page) bool {
	return p.timeline.Selected().Revision() == f.selection && (f.result == "" || f.result == resultSelectionToken(p))
}

func (a *App) readingFence(s *session, p *page) readingFence {
	return readingFence{focus: a.navigationFocus(), readingSelectionFence: a.captureReadingSelection(s, p)}
}

func (f readingFence) current(a *App, s *session, p *page) bool {
	return !a.closing && a.foregroundPage(s, p) && f.focus == a.navigationFocus() &&
		f.guard.Matches(a.liveOpenPageGuard(s, p)) && f.matchesSelection(p)
}

func (a *App) canActivateDestination(v *readLifecycleIntent) bool {
	s := v.owner
	return v.activate && v.fence.current(a, s, v.focus) && s.locateJob.Seq == v.focusLocate && s.workJob.Seq == v.focusWork && s.recentJob.Seq == v.focusRecent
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
