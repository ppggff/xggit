package app

// Capture before dispatch, not after the first read has already completed.
// This value holds no page or repository reference. A tab switch away and
// back, a replaced source, or a new selection invalidates the old request.
type readingFence struct {
	focus     navigationFocus
	guard     commandKernelGuard
	selection uint64
	result    string
}

func (a *App) readingFence(s *session, p *page) readingFence {
	f := readingFence{focus: a.navigationFocus(), guard: a.historyOwnerGuard(s, p), selection: p.selected.revision}
	if p.kind == "search" || p.kind == "blame" {
		f.result = resultSelectionToken(p)
	}
	return f
}
func (f readingFence) current(a *App, s *session, p *page) bool {
	return !a.closing && a.foregroundPage(s, p) && f.focus == a.navigationFocus() &&
		f.guard.matches(a.liveOpenPageGuard(s, p)) && p.selected.revision == f.selection &&
		(f.result == "" || f.result == resultSelectionToken(p))
}

func (a *App) canActivateDestination(v *readLifecycleIntent) bool {
	s := v.owner
	return v.activate && v.fence.current(a, s, v.focus) && s.locateJob.seq == v.focusLocate && s.workJob.seq == v.focusWork && s.recentJob.seq == v.focusRecent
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
