// Cross-feature coordination. Bridge this owner's checkpoint to the
// original workspace schema without replaying its commands.
package app

import (
	"maps"
	"slices"
	"xggit/internal/feature/history"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func captureHistoryInputs(p *page, v *pageInputs) {
	inputs := p.timeline.Inputs().Save()
	if p.kind == pagekind.Blame {
		inputs.Path = p.currentPath
	}
	v.EditingTerm, v.Find, v.Text, v.Kind = inputs.EditingTerm, inputs.Find, inputs.Text, inputs.Kind
	v.Path, v.Since, v.Until = inputs.Path, inputs.Since, inputs.Until
	v.Regexp, v.Follow, v.Filters, v.FilterDraft = inputs.Regexp, inputs.Follow, inputs.Filters, inputs.FilterDraft
	v.FiltersOpen, v.ConditionsHidden = inputs.FiltersOpen, inputs.ConditionsHidden
}

func installHistoryInputs(p *page, v *pageInputs) {
	p.timeline = p.timeline.WithInputs(history.RestoreInputs(history.SavedInputs{EditingTerm: v.EditingTerm, Find: v.Find, Text: v.Text, Kind: v.Kind, Path: v.Path, Since: v.Since, Until: v.Until, Regexp: v.Regexp, Follow: v.Follow, Filters: v.Filters, FilterDraft: v.FilterDraft, FiltersOpen: v.FiltersOpen, ConditionsHidden: v.ConditionsHidden}))
}

func encodeHistoryInputs(v *pageInputs, out *workspacesnapshot.AppPageInputs) {
	out.EditingTerm = v.EditingTerm
	out.Find = v.Find
	out.Text = v.Text
	out.Kind = v.Kind
	out.Path = v.Path
	out.Since = v.Since
	out.Until = v.Until
	out.Regexp = v.Regexp
	out.Follow = v.Follow
	out.Filters = workspacecodec.Slice(v.Filters, workspacecodec.EncodeHistoryFilter)
	out.FilterDraft = workspacecodec.EncodeHistoryFilter(v.FilterDraft)
	out.FiltersOpen = v.FiltersOpen
	out.ConditionsHidden = v.ConditionsHidden
}

func decodeHistoryInputs(v *workspacesnapshot.AppPageInputs, out *pageInputs) {
	out.EditingTerm = v.EditingTerm
	out.Find = v.Find
	out.Text = v.Text
	out.Kind = v.Kind
	out.Path = v.Path
	out.Since = v.Since
	out.Until = v.Until
	out.Regexp = v.Regexp
	out.Follow = v.Follow
	out.Filters = workspacecodec.Slice(v.Filters, workspacecodec.DecodeHistoryFilter)
	out.FilterDraft = workspacecodec.DecodeHistoryFilter(v.FilterDraft)
	out.FiltersOpen = v.FiltersOpen
	out.ConditionsHidden = v.ConditionsHidden
}

func captureHistoryPosition(p *page, v *pageReading) {
	historyPose := p.timeline.Reading().Save()
	v.History, v.GraphX = historyPose.History, historyPose.GraphX
	v.ConditionX, v.ConditionY = historyPose.ConditionX, historyPose.ConditionY
	if hasHistory(p) {
		v.HistoryCursor = historyPose.HistoryCursor
	}
	if native, ok := p.historyComponentPose(); ok {
		if native.Reading.Version == p.historyReadingVersion {
			v.History = native.Reading.Position
		}
		if native.Reading.GraphVersion == p.historyGraphReadingVersion {
			v.GraphX = native.Reading.GraphX
		}
		if native.Reading.ConditionVersion == p.historyConditionReadingVersion {
			v.ConditionX, v.ConditionY = native.Reading.ConditionX, native.Reading.ConditionY
		}
	}
}

func installHistoryPosition(p *page, v *pageReading) {
	if h := p.historyState(); h != nil {
		h.timeline = h.timeline.Positioned(history.RestoreReading(history.SavedReading{ConditionX: v.ConditionX, ConditionY: v.ConditionY, History: v.History, GraphX: v.GraphX, HistoryCursor: v.HistoryCursor}))
		h.historyConditionReadingVersion++
		h.restoreHistoryPosition(v.History)
		h.historyGraphReadingVersion++
	}
}

func encodeHistoryPosition(v *pageReading, out *workspacesnapshot.AppPageReading) {
	out.History = workspacecodec.EncodeListPosition(v.History)
	out.GraphX = v.GraphX
	out.ConditionX = v.ConditionX
	out.ConditionY = v.ConditionY
	out.HistoryCursor = v.HistoryCursor
}

func decodeHistoryPosition(v *workspacesnapshot.AppPageReading, out *pageReading) {
	out.History = workspacecodec.DecodeListPosition(v.History)
	out.GraphX = v.GraphX
	out.ConditionX = v.ConditionX
	out.ConditionY = v.ConditionY
	out.HistoryCursor = v.HistoryCursor
}

func captureRequestedHistory(p *page, v *savedPage) {
	v.RelatedOrigin, v.RequestedQuery, v.FailedQuery = p.relatedOrigin, savedRequestedQuery(p), failedQuery(p)
}

func installRequestedHistory(p *page, v *savedPage) {
	p.inputsRestored = true
	p.failedQuery = cloneQueryFailure(v.FailedQuery)
	p.relatedOrigin = v.RelatedOrigin
	p.requestedQuery = cloneQueryFailure(v.RequestedQuery)
	if p.requestedQuery != nil && (p.requestedQuery.Status == "interrupted" || p.requestedQuery.Status == "failed") {
		p.failedQuery = cloneQueryFailure(p.requestedQuery)
	}
}

func encodeRequestedHistory(v *savedPage, out *workspacesnapshot.AppSavedPage) {
	out.RelatedOrigin = v.RelatedOrigin
	out.RequestedQuery = workspacecodec.Pointer(v.RequestedQuery, encodeAppQueryFailure)
	out.FailedQuery = workspacecodec.Pointer(v.FailedQuery, encodeAppQueryFailure)
}

func decodeRequestedHistory(v *workspacesnapshot.AppSavedPage, out *savedPage) {
	out.RelatedOrigin = v.RelatedOrigin
	out.RequestedQuery = workspacecodec.Pointer(v.RequestedQuery, decodeAppQueryFailure)
	out.FailedQuery = workspacecodec.Pointer(v.FailedQuery, decodeAppQueryFailure)
}

func captureAppliedHistory(p *page, v *savedPage) {
	// Take the anchor from the captured viewport, including for a
	// background page which has never been mounted.
	saved := p.timeline.Checkpoint(v.Reading.History.Row).Save()
	v.AppliedFilter, v.ReferenceMode = cloneFilterState(saved.AppliedFilter), saved.ReferenceMode
	v.Included, v.Hidden = cloneFlags(saved.Included), cloneFlags(saved.Hidden)
	v.LoadedCount, v.SearchRegexp, v.SearchKind = saved.LoadedCount, saved.SearchRegexp, saved.SearchKind
	v.SearchText, v.Selected, v.TopCommit = p.savedSearchText(), saved.Selected, saved.TopCommit
	v.Query, v.Folds = saved.Query, saved.Folds
}

func installAppliedHistory(p *page, v *savedPage) {
	// A legacy commit tab also needs its scope before its first read.
	applied := v.Query
	applied.Path = savedHistoryPath(*v)
	checkpoint := history.Restore(history.Saved{AppliedFilter: cloneFilterState(v.AppliedFilter), ReferenceMode: v.ReferenceMode, Included: cloneFlags(v.Included), Hidden: cloneFlags(v.Hidden), LoadedCount: v.LoadedCount, SearchRegexp: v.SearchRegexp, SearchKind: v.SearchKind, SearchText: v.SearchText, Selected: v.Selected, TopCommit: v.TopCommit, Query: applied, Folds: v.Folds})
	p.timeline = p.timeline.Restored(checkpoint, hasHistory(p) || p.kind == pagekind.Commit && v.Commit != "", p.kind == pagekind.History)
}

func encodeAppliedHistory(v *savedPage, out *workspacesnapshot.AppSavedPage) {
	out.AppliedFilter = workspacecodec.Pointer(v.AppliedFilter, encodeAppFilterState)
	out.ReferenceMode = v.ReferenceMode
	out.Included = maps.Clone(v.Included)
	out.Hidden = maps.Clone(v.Hidden)
	out.LoadedCount = v.LoadedCount
	out.SearchRegexp = v.SearchRegexp
	out.SearchKind = v.SearchKind
	out.SearchText = v.SearchText
	out.Selected = slices.Clone(v.Selected)
	out.TopCommit = v.TopCommit
	out.Query = workspacecodec.EncodeQuery(v.Query)
	out.Folds = maps.Clone(v.Folds)
}

func decodeAppliedHistory(v *workspacesnapshot.AppSavedPage, out *savedPage) {
	out.AppliedFilter = workspacecodec.Pointer(v.AppliedFilter, decodeAppFilterState)
	out.ReferenceMode = v.ReferenceMode
	out.Included = maps.Clone(v.Included)
	out.Hidden = maps.Clone(v.Hidden)
	out.LoadedCount = v.LoadedCount
	out.SearchRegexp = v.SearchRegexp
	out.SearchKind = v.SearchKind
	out.SearchText = v.SearchText
	out.Selected = slices.Clone(v.Selected)
	out.TopCommit = v.TopCommit
	out.Query = workspacecodec.DecodeQuery(v.Query)
	out.Folds = maps.Clone(v.Folds)
}

func installLegacyFilterDraft(p *page, v *savedPage) {
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithFilter(savedFilterDraft(p, *v)))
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
	saved := v
	p := s.pages.At(0)
	if saved.Included != nil {
		s.current().timeline = s.current().timeline.WithIncluded(saved.Included)
	}
	if saved.Hidden != nil {
		s.current().timeline = s.current().timeline.WithHidden(saved.Hidden)
	}
	if saved.Folds != nil {
		p.timeline = p.timeline.WithFolds(saved.Folds)
	}
	// Workspaces without saved pages kept only these inputs of the main list.
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText(saved.Text).WithKind(saved.Kind))
	{
		nextQuery := p.timeline.Query()
		nextQuery.Text, nextQuery.Kind, nextQuery.Regexp = shownHistorySearch(p)
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	{
		nextQuery := p.timeline.Query()
		nextQuery.Path, nextQuery.Since, nextQuery.Until = saved.QueryPath, saved.Since, saved.Until
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
}

func encodeMainTraversal(v *savedSession, out *workspacesnapshot.AppSavedSession) {
	out.Included = maps.Clone(v.Included)
	out.Hidden = maps.Clone(v.Hidden)
	out.Text = v.Text
	out.Kind = v.Kind
	out.QueryPath = v.QueryPath
	out.Since = v.Since
	out.Until = v.Until
	out.Folds = maps.Clone(v.Folds)
}

func decodeMainTraversal(v *workspacesnapshot.AppSavedSession, out *savedSession) {
	out.Included = maps.Clone(v.Included)
	out.Hidden = maps.Clone(v.Hidden)
	out.Text = v.Text
	out.Kind = v.Kind
	out.QueryPath = v.QueryPath
	out.Since = v.Since
	out.Until = v.Until
	out.Folds = maps.Clone(v.Folds)
}

func encodeAppFilterState(v filterState) workspacesnapshot.AppFilterState {
	var out workspacesnapshot.AppFilterState
	out.ReferenceMode = v.ReferenceMode
	out.Context = slices.Clone(v.Context)
	out.Query = workspacecodec.EncodeQuery(v.Query)
	out.Included = maps.Clone(v.Included)
	out.Hidden = maps.Clone(v.Hidden)
	return out
}

func decodeAppFilterState(v workspacesnapshot.AppFilterState) filterState {
	var out filterState
	out.ReferenceMode = v.ReferenceMode
	out.Context = slices.Clone(v.Context)
	out.Query = workspacecodec.DecodeQuery(v.Query)
	out.Included = maps.Clone(v.Included)
	out.Hidden = maps.Clone(v.Hidden)
	return out
}

func encodeAppQueryFailure(v QueryFailure) workspacesnapshot.AppQueryFailure {
	var out workspacesnapshot.AppQueryFailure
	out.Status = v.Status
	out.Scope = workspacecodec.Pointer(v.Scope, encodeAppFilterState)
	out.Kind = v.Kind
	out.Query = workspacecodec.EncodeQuery(v.Query)
	out.Revision = v.Revision
	out.All = v.All
	out.Error = v.Error
	return out
}

func decodeAppQueryFailure(v workspacesnapshot.AppQueryFailure) QueryFailure {
	var out QueryFailure
	out.Status = v.Status
	out.Scope = workspacecodec.Pointer(v.Scope, decodeAppFilterState)
	out.Kind = v.Kind
	out.Query = workspacecodec.DecodeQuery(v.Query)
	out.Revision = v.Revision
	out.All = v.All
	out.Error = v.Error
	return out
}

func captureWaitingReferences(p *page, v *savedPage) {
	v.ReferenceMode, v.Included, v.Hidden = p.timeline.ReferenceMode(), cloneFlags(p.timeline.Included()), cloneFlags(p.timeline.Hidden())
}

func captureWaitingText(p *page, v *savedPage) {
	if p.inputsRestored {
		v.SearchText, v.SearchKind, v.SearchRegexp = p.savedSearchText(), p.timeline.Draft().Kind(), p.timeline.Draft().Regexp()
	}
}

// A file page saved before its first list arrived recorded the path only
// among its inputs.
func savedHistoryPath(v savedPage) string {
	if v.Kind == pagekind.File && v.Query.Path == "" && v.Inputs != nil {
		return v.Inputs.Path
	}
	return v.Query.Path
}

// Older versions could save a path or date that was typed but not applied.
// Offer it in the filter fields, where it takes effect only when submitted.
func savedFilterDraft(p *page, v savedPage) gitread.HistoryFilter {
	if v.Inputs == nil || !hasHistory(p) {
		return p.timeline.Draft().Filter()
	}
	return p.timeline.LegacyFilter(p.kind == pagekind.File, v.Inputs.Path, v.Inputs.Since, v.Inputs.Until)
}

func restoreHistoryQuery(s *session, p *page, v savedPage, batch int) gitread.Query {
	q := p.savedHistoryRange(&v).resolve(s, p.repo)
	q.Limit = batch
	return q
}
func restoreHistoryReading(p *page, v savedPage) {
	reading := v.Reading
	if reading == nil {
		return
	}
	if reading.HistoryCursor != "" {
		remapHistoryGraphCursor(p, reading.HistoryCursor)
	}
	p.timeline = p.timeline.WithGraphX(reading.GraphX)
	p.historyGraphReadingVersion++
	position := reading.History
	if v.TopCommit != "" {
		for i, visibleID := range p.timeline.VisibleIDs() {
			if visibleID == v.TopCommit {
				position.Row = i
				break
			}
		}
	}
	p.restoreHistoryPosition(position)
}
