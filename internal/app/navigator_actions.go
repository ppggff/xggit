package app

// Cross-feature coordination. Route a candidate to its owning command and remember confirmed
// arrivals.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/feature/navigator"
	"xggit/internal/gitread"
)

func (a *App) rememberNavigator(v navCandidate) {
	e := a.commands.active
	if !v.Recordable(e != nil && navigationOf(e) != nil) {
		return
	}
	if b, ok := a.navigatorVisit(v); ok {
		a.installNavigatorVisit(b)
	}
}
func (a *App) navigatorVisit(v navCandidate) (navVisit, bool) {
	return v.Visit(func(p *page) navigator.VisitedPage {
		id := pageIdentityFor(p)
		if id.Key == "" {
			return navigator.VisitedPage{}
		}
		return navigator.VisitedPage{Identity: id, Kind: p.Kind(), Worktree: p.repo.Path, Location: p.repo.Location()}
	}, func(s *session) string { return s.repo.Location() }, a.navigatorSourceID)
}
func (a *App) navigatorArrived(s *session, kind, target string) {
	if s == nil || s.repo == nil {
		return
	}
	next, completed, ok := a.navPending.Consume(s, kind, target, s.repo.Path)
	if ok {
		a.navPending = next
		a.rememberNavigator(completed)
	}
}
func (a *App) validateNav(v navCandidate) error {
	return v.Validate(navigator.LiveTargets[*session, *page]{
		Sessions: a.sessions.All(), Current: a.current, Read: func(s *session) navigator.OwnerView[*page] {
			return navigator.OwnerView[*page]{Repository: s.repo, Unavailable: s.unavailable.Present(), Pages: s.pages.All(), Refs: s.refs, Worktrees: s.worktrees}
		},
		Source: a.navigatorSourceID, Identity: pageIdentityFor, Text: a.tr,
		Recent: func(s *session, id string) error { _, err := a.recentPageVisit(s, id); return err },
	})
}
func (a *App) executeNavigator(v navCandidate) {
	if err := a.validateNav(v); err != nil {
		a.navigator = a.navigator.Failed(err.Error())
		return
	}
	id, args := navigatorActivation(v)
	if id == "" {
		a.navigator = a.navigator.Failed(a.tr("未知命令"))
		return
	}
	if d, ok := findCommand(id); ok && commandNeedsPage(d, commandInput{Kind: args.Kind}) && args.Page == "" {
		owner := v.PageOwner(a.navigator.Context(), a.current)
		if owner != nil && owner.current() != nil {
			args.Page = owner.current().ID()
		}
	}
	candidate := v.ActivationCandidate(id)
	request := UICommandRequest{Version: UICommandSchema, ID: id, Arguments: cmdexec.EncodeArgs(args), Source: "palette"}
	if candidate != nil {
		request.capture = &commandCapture{candidate: candidate}
	}
	result := a.ExecuteUICommand(request)
	if result.Error != nil {
		a.navigator = a.navigator.Failed(result.Error.Message)
	}
}

func (a *App) rememberLoadedReadingPage(p *page) {
	for _, s := range a.sessions.All() {
		if s.current() != p || p.restorePending() {
			continue
		}
		reading := navigator.LoadedReading{Kind: p.Kind(), PrimaryBusy: p.primaryJob.Busy, DetailBusy: p.detailJob.Busy,
			Completed: p.primaryJob.Completed, PrimaryError: p.primaryJob.Err, DetailError: p.detailJob.Err,
			TagLoaded: p.tagContent.Loaded(), BlameShown: p.blame.Shown(), Rows: p.timeline.Len(),
			Commit: p.CommitID(), Subject: p.CommitSubject(), Title: p.Title(), Repository: p.repo,
		}
		if candidate, ok := navigator.LoadedCandidate(reading, s, p); ok {
			a.rememberNavigator(candidate)
		}
		return
	}
}

func navigatorCommand(v navCandidate) (string, feature.Destination) {
	id, target := v.ResolveCommand(func(id string) bool { _, ok := findCommand(id); return ok }, (*session).current, candidateReferences)
	args := target.Input
	if target.Stored {
		args.Repository = v.Common
	}
	if target.Owner != nil {
		args.Repository = target.Owner.repo.Identity()
	}
	if target.Destination != nil {
		args.Page = target.Destination.ID()
	}
	return id, args
}

func (s *session) reportRecentReadError(message string) { s.recentJob.ReportError(message) }
func (s *session) stopRecentRead()                      { s.recentJob.Stop() }
func (s *session) recentReadSlot() *cmdexec.Slot        { return &s.recentJob }
func (s *session) invalidateWorktreeRead(status string) { s.workJob.Invalidate(status) }
func (s *session) stopWorktreeRead()                    { s.workJob.Stop() }
func (s *session) worktreeReadSlot() *cmdexec.Slot      { return &s.workJob }

func (a *App) invalidateNavigator()     { a.navigator = a.navigator.WithDirty(true) }
func (a *App) closeNavigatorPanel()     { a.navigator = a.navigator.Closed() }
func (a *App) cancelPendingNavigation() { a.navPending = navPending{} }

func (a *App) navigatorSourceID(location string) (string, bool) {
	ref, ok := a.catalogLookup(location)
	if !ok {
		return "", false
	}
	return ref.SourceID, true
}

func candidateReferences(owner *session) []gitread.Ref { return owner.refs }
