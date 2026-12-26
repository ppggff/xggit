package app

import (
	"xggit/internal/cmdexec"
	"xggit/internal/feature/history"
	"xggit/internal/pagekind"
)

// Cross-feature coordination. Publication updates the page, records the
// original undo context and starts a traversal over the current references.
type referenceScopeIntent = history.ScopeChange
type referenceScopeSummary = history.ScopeSummary

var referenceScopeFact = history.ScopeFact

const referenceScopeSummaryBytes = history.SummaryBytes

func referenceScopeValue(included, hidden map[string]bool, modes ...string) referenceScopeSummary {
	return history.SummarizeScope(included, hidden, modes...)
}

type UIReferenceScopeState struct {
	Input         referenceScopeSummary  `json:"input"`
	Applied       *referenceScopeSummary `json:"applied,omitempty"`
	HistoryPageID string                 `json:"historyPageId"`
	Loading       bool                   `json:"loading"`
	Error         string                 `json:"error,omitempty"`
}

func referenceScopeState(s *session) *UIReferenceScopeState {
	return pageReferenceScopeState(s.current())
}
func pageReferenceScopeState(p *page) *UIReferenceScopeState {
	if p == nil || !p.dynamicReferences() {
		return nil
	}
	v := &UIReferenceScopeState{Input: pageReferenceScopeValue(p), HistoryPageID: p.id, Loading: p.primaryJob.Busy, Error: p.primaryJob.Err}
	v.Applied = p.timeline.AppliedScope()
	return v
}

func prepareReferenceScope(id string, args cmdexec.Args, s *session, p *page) (*referenceScopeIntent, error) {
	if id != "history.condition.remove" && id != "history.scope" {
		return nil, nil
	}
	var keys []string
	if id == "history.condition.remove" {
		for _, condition := range historyConditions(s, p) {
			keys = append(keys, condition.key)
		}
	}
	return p.timeline.PrepareScope(id, history.ScopeRequest{Mode: args.Mode, Enabled: args.Enabled, Target: args.Target}, historyConditionsFor(p), p.kind == pagekind.History, keys, s.refs)
}
func (a *App) applyReferenceScope(v *readLifecycleIntent) error {
	s, p := v.owner, v.origin
	// Admission steering may have canceled an Undo and restored its pre-state.
	// Resolve the transform from that real pre-state, not its transient input.
	scope, err := prepareReferenceScope(v.id, v.args, s, p)
	if err != nil {
		return err
	}
	v.referenceScope = scope
	if scope == nil {
		// Canceling an Undo can remove the last reference condition. An all
		// action still clears any remaining text/path conditions normally.
		a.applyHistoryConfiguration(v)
		return nil
	}
	changed := scope.HasChanges()
	if !changed {
		return nil
	}
	if a.foregroundPage(s, p) {
		s.locateJob.Stop()
		s.workJob.Stop()
	}
	before, after := a.lifecycleValue(s, p, p.repo, "reading"), a.lifecycleValue(s, p, p.repo, "scope-applied")
	b, z := scope.Targets(before, after)
	if !a.publishReadModel(a.commands.active, "history.scope.applied", b, z, func() {
		p.timeline = p.timeline.WithScope(scope)
	}) {
		return nil
	}
	if changed {
		keys := scope.Removed()
		if v.args.Target == "all" {
			keys = []string{"all"}
		}
		q := withoutHistoryConditions(p, p.conditionBase(), keys...)
		q.Tips, q.Skip, q.Limit = s.tips(p), 0, a.historyBatchSize()
		// Removing mixed reference/text/path conditions retains the existing
		// whole-filter action and Undo semantics.
		a.historyMode(s, p, false, !scope.OnlyReferences() && a.prefs.HistoryBatch == 0, q)
	}
	return nil
}
