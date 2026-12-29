package app

// Cross-feature coordination. Preserve the requested and applied history separately across a
// restored traversal.

import (
	"xggit/internal/feature/history"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

func captureHistoryInputs(p *page, v *pageInputs) {
	writeHistoryInputsFields(v, p.timeline.Inputs().SaveForPage(p.Kind(), p.CurrentPath()))
}

func installHistoryInputs(p *page, v *pageInputs) {
	p.timeline = p.timeline.WithInputs(history.RestoreInputs(readHistoryInputsFields(v)))
}

func captureHistoryPosition(p *page, v *pageReading) {
	pose := p.timeline.Reading().Save()
	if !hasHistory(p) {
		pose.HistoryCursor = v.HistoryCursor
	}
	if native, ok := p.historyComponentPose(); ok {
		versions := history.ReadingVersions{List: p.historyReadingVersion, Graph: p.historyGraphReadingVersion, Conditions: p.historyConditionReadingVersion}
		pose = pose.WithReport(native.Reading, versions)
	}
	writeHistoryPositionFields(v, pose)
}

func installHistoryPosition(p *page, v *pageReading) {
	if h := p.historyState(); h != nil {
		h.timeline = h.timeline.Positioned(history.RestoreReading(readHistoryPositionFields(v)))
		h.historyConditionReadingVersion++
		h.restoreHistoryPosition(v.History)
		h.historyGraphReadingVersion++
	}
}

func captureRequestedHistory(p *page, v *savedPage) {
	v.RelatedOrigin, v.RequestedQuery, v.FailedQuery = p.relatedOrigin, p.queries.SavedRequest(), failedQuery(p)
}

func installRequestedHistory(p *page, v *savedPage) {
	p.inputsRestored = true
	p.relatedOrigin = v.RelatedOrigin
	p.installQueries(history.RestoreQueries(v.FailedQuery, v.RequestedQuery))
}

func captureAppliedHistory(p *page, v *savedPage) {
	// Take the anchor from the captured viewport, including for a
	// background page which has never been mounted.
	saved := p.timeline.Checkpoint(v.Reading.History.Row).Save()
	saved.AppliedFilter = history.SubmittedFilter(saved.AppliedFilter)
	saved.Included, saved.Hidden = history.ActiveFlags(saved.Included), history.ActiveFlags(saved.Hidden)
	saved.SearchText = p.savedSearchText()
	writeAppliedHistoryFields(v, saved)
}

func installAppliedHistory(p *page, v *savedPage) {
	// A legacy commit tab also needs its scope before its first read.
	saved := readAppliedHistoryFields(v)
	saved.Query.Path = history.SavedPath(v.Kind, v.Query.Path, v.historyInputs())
	saved.AppliedFilter = history.SubmittedFilter(saved.AppliedFilter)
	saved.Included, saved.Hidden = history.ActiveFlags(saved.Included), history.ActiveFlags(saved.Hidden)
	checkpoint := history.Restore(saved)
	p.timeline = p.timeline.Restored(checkpoint, hasHistory(p) || p.Kind() == pagekind.Commit && v.Commit != "", p.Kind() == pagekind.History)
}

func installLegacyFilterDraft(p *page, v *savedPage) {
	p.timeline = p.timeline.WithLegacyDraft(v.historyInputs(), v.Inputs != nil, hasHistory(p), p.Kind() == pagekind.File)
}

func captureMainTraversal(s *session, v *savedSession) {
	first := s.pages.At(0)
	inputs := captureInputs(first)
	if v.Pages[0].Inputs != nil {
		inputs = v.Pages[0].Inputs
	}
	v.Text, v.Kind, v.QueryPath, v.Since, v.Until = inputs.Text, inputs.Kind, inputs.Path, inputs.Since, inputs.Until
	v.Folds = first.timeline.Folds()
}

func installMainTraversal(s *session, v *savedSession) {
	saved := readMainTraversalFields(v)
	p := s.pages.At(0)
	if saved.Included != nil || saved.Hidden != nil {
		s.current().timeline = s.current().timeline.RestoreReferences(saved)
	}
	p.timeline = p.timeline.RestoreTraversal(saved)
}

func captureWaitingReferences(p *page, v *savedPage) {
	v.ReferenceMode, v.Included, v.Hidden = p.timeline.ReferenceMode(), history.ActiveFlags(p.timeline.Included()), history.ActiveFlags(p.timeline.Hidden())
}

func captureWaitingText(p *page, v *savedPage) {
	if p.inputsRestored {
		v.SearchText, v.SearchKind, v.SearchRegexp = p.savedSearchText(), p.timeline.Draft().Kind(), p.timeline.Draft().Regexp()
	}
}

func (v *savedPage) historyInputs() history.SavedInputs {
	if v.Inputs == nil {
		return history.SavedInputs{}
	}
	return readHistoryInputsFields(v.Inputs)
}

func restoreHistoryQuery(s *session, p *page, v savedPage, batch int) gitread.Query {
	return p.savedHistoryRange(&v).Resume(p.repo, s.refs, s.worktrees, batch)
}
func restoreHistoryReading(p *page, v savedPage) {
	if v.Reading == nil {
		return
	}
	saved := readHistoryPositionFields(v.Reading)
	p.timeline = p.timeline.RestoreViewport(saved)
	p.historyGraphReadingVersion++
	p.restoreHistoryPosition(p.timeline.AnchorPosition(saved, v.TopCommit))
}

func readHistoryInputsFields(v *pageInputs) history.SavedInputs {
	return history.SavedInputs{
		EditingTerm: v.EditingTerm, Find: v.Find, Text: v.Text,
		Kind: v.Kind, Path: v.Path, Since: v.Since,
		Until: v.Until, Regexp: v.Regexp, Follow: v.Follow,
		Filters: v.Filters, FilterDraft: v.FilterDraft, FiltersOpen: v.FiltersOpen,
		ConditionsHidden: v.ConditionsHidden,
	}
}

func writeHistoryInputsFields(v *pageInputs, s history.SavedInputs) {
	v.EditingTerm, v.Find, v.Text = s.EditingTerm, s.Find, s.Text
	v.Kind, v.Path, v.Since = s.Kind, s.Path, s.Since
	v.Until, v.Regexp, v.Follow = s.Until, s.Regexp, s.Follow
	v.Filters, v.FilterDraft, v.FiltersOpen = s.Filters, s.FilterDraft, s.FiltersOpen
	v.ConditionsHidden = s.ConditionsHidden
}

func readHistoryPositionFields(v *pageReading) history.SavedReading {
	return history.SavedReading{
		History: v.History, GraphX: v.GraphX, ConditionX: v.ConditionX,
		ConditionY: v.ConditionY, HistoryCursor: v.HistoryCursor,
	}
}

func writeHistoryPositionFields(v *pageReading, s history.SavedReading) {
	v.History, v.GraphX, v.ConditionX = s.History, s.GraphX, s.ConditionX
	v.ConditionY, v.HistoryCursor = s.ConditionY, s.HistoryCursor
}

func readAppliedHistoryFields(v *savedPage) history.Saved {
	return history.Saved{
		AppliedFilter: v.AppliedFilter, ReferenceMode: v.ReferenceMode, Included: v.Included,
		Hidden: v.Hidden, LoadedCount: v.LoadedCount, SearchRegexp: v.SearchRegexp,
		SearchKind: v.SearchKind, SearchText: v.SearchText, Selected: v.Selected,
		TopCommit: v.TopCommit, Query: v.Query, Folds: v.Folds,
	}
}

func writeAppliedHistoryFields(v *savedPage, s history.Saved) {
	v.AppliedFilter, v.ReferenceMode, v.Included = s.AppliedFilter, s.ReferenceMode, s.Included
	v.Hidden, v.LoadedCount, v.SearchRegexp = s.Hidden, s.LoadedCount, s.SearchRegexp
	v.SearchKind, v.SearchText, v.Selected = s.SearchKind, s.SearchText, s.Selected
	v.TopCommit, v.Query, v.Folds = s.TopCommit, s.Query, s.Folds
}

func readRequestedHistoryFields(v *savedPage) history.Requested {
	return history.Requested{
		RelatedOrigin: v.RelatedOrigin, RequestedQuery: v.RequestedQuery, FailedQuery: v.FailedQuery,
	}
}

func writeRequestedHistoryFields(v *savedPage, s history.Requested) {
	v.RelatedOrigin, v.RequestedQuery, v.FailedQuery = s.RelatedOrigin, s.RequestedQuery, s.FailedQuery
}

func readMainTraversalFields(v *savedSession) history.Traversal {
	return history.Traversal{
		Included: v.Included, Hidden: v.Hidden, Text: v.Text,
		Kind: v.Kind, QueryPath: v.QueryPath, Since: v.Since,
		Until: v.Until, Folds: v.Folds,
	}
}

func writeMainTraversalFields(v *savedSession, s history.Traversal) {
	v.Included, v.Hidden, v.Text = s.Included, s.Hidden, s.Text
	v.Kind, v.QueryPath, v.Since = s.Kind, s.QueryPath, s.Since
	v.Until, v.Folds = s.Until, s.Folds
}
