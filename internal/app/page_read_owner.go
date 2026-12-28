package app

// Cross-feature coordination. Keep foreground input handoff and restored workspace guards
// with each read.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/feature/pages"
)

// bindReadOwner captures a live page and its foreground eligibility without
// changing focus. Deferred reads and unavailable repositories are dealt with
// only after the feature has checked its operation.
func (a *App) bindReadOwner(v *readLifecycleIntent, owner cmdexec.Address) error {
	s, p, err := a.commandOwnerPage(owner, func(p *page) bool { return p != nil })
	if err != nil {
		return err
	}
	focus := s.current()
	facts := pages.ReadOwner{Member: s.pages.Contains(p), Unavailable: s.unavailable.Present(), Foreground: a.current() == s, Focused: focus == p}
	activate, err := facts.Activate(v.id, owner)
	if err != nil {
		return err
	}
	v.owner, v.origin, v.location = s, p, p.repo.Location()
	v.focus, v.activate = focus, activate
	return nil
}
func (a *App) guardPageRead(v *readLifecycleIntent, across bool) {
	s, p := v.owner, v.origin
	v.originGuard = a.historyOwnerGuard(s, p)
	scope := pages.ReadScope{Restoring: p.restorePending(), Unavailable: s.unavailable.Present(), Across: across, Worktree: p.repo.Path}
	if v.record != nil {
		scope.Recorded, scope.RecordWorktree = true, v.record.Worktree
	}
	prior := pages.ReadBinding{Location: v.location, Application: v.application, Guard: v.guard}
	next := prior.ForRequest(scope, v.originGuard, p.restoreLocation, p.repo.Location)
	v.location, v.application, v.guard = next.Location, next.Application, next.Guard
}

func (a *App) readyRead(v *readLifecycleIntent) (*readLifecycleIntent, error) {
	window := pages.ReadWindow{Mounted: a.win != nil, Posted: a.uiPost != nil, Presentation: v.presentation != nil, Fold: v.fold != nil}
	state, err := window.Request(v.id, v.location, func() error {
		if source := lifecycleCommentHandoffPage(v); source != nil {
			return a.handoffCollaborationInput(v.owner, source)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	v.state = state
	return v, nil
}

func (a *App) readingOrigin(id string, owner cmdexec.Address) (*readLifecycleIntent, error) {
	start, err := pages.StartRead(id, a.closing, a.navigationFocus)
	if err != nil {
		return nil, err
	}
	v := &readLifecycleIntent{id: start.Command, route: start.Route, startFocus: start.Focus}
	if err := a.bindReadOwner(v, owner); err != nil {
		return nil, err
	}
	return v, nil
}
func (a *App) finishReadPreparation(v *readLifecycleIntent) (*readLifecycleIntent, error) {
	v.origin.captureBodyComponentPose()
	return a.readyRead(v)
}
