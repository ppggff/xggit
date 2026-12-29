package app

// Cross-feature coordination. Publication updates the page, records the original undo context
// and starts a traversal over the current references.

import (
	"xggit/internal/feature/history"
	"xggit/internal/preferences"
)

type referenceScopeIntent = history.ScopeChange
type referenceScopeSummary = history.ScopeSummary

var referenceScopeFact = history.ScopeFact

const referenceScopeSummaryBytes = history.SummaryBytes

type UIReferenceScopeState = history.ReferenceState

func pageReferenceScopeState(p *page) *UIReferenceScopeState {
	if p == nil {
		return nil
	}
	return p.timeline.ReferenceState(p.Kind(), p.ID(), p.primaryJob.Busy, p.primaryJob.Err)
}

func prepareReferenceScope(id string, args history.Plan, s *session, p *page) (*referenceScopeIntent, error) {
	if !history.ScopeCommand(id) {
		return nil, nil
	}
	return p.timeline.PlanScope(id, args, historyConditionsFor(p), p.Kind(), s.refs, english.Text(nil))
}
func (a *App) applyReferenceScope(v *readLifecycleIntent) error {
	s, p := v.owner, v.origin
	// Admission steering may have canceled an Undo and restored its pre-state.
	// Resolve the transform from that real pre-state, not its transient input.
	scope, err := prepareReferenceScope(v.id, v.historyPlan, s, p)
	if err != nil {
		return err
	}
	v.referenceScope = scope
	if scope == nil {
		// Canceling an Undo can remove the last reference condition. An all
		// action still clears any remaining text/path conditions normally.
		return a.applyHistoryConfiguration(v)
	}
	if !scope.HasChanges() {
		return nil
	}
	if a.foregroundPage(s, p) {
		s.locateJob.Stop()
		s.stopWorktreeRead()
	}
	before, after := a.lifecycleValue(s, p, p.repo, "reading"), a.lifecycleValue(s, p, p.repo, "scope-applied")
	b, z := scope.Targets(before, after)
	if !a.publishReadModel(a.commands.active, "history.scope.applied", b, z, func() {
		p.timeline = p.timeline.WithScope(scope)
	}) {
		return nil
	}
	q, all := scope.Refresh(v.historyPlan.Target, p.conditionBase(), p.Kind(), s.tips(p), preferences.HistoryPageSize(a.prefs.HistoryBatch), a.prefs.HistoryBatch == 0)
	a.historyMode(s, p, false, all, q)
	return nil
}
