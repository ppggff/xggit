package history

import (
	"maps"
	"slices"
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

type Requested struct {
	RelatedOrigin               string
	RequestedQuery, FailedQuery *QueryFailure
}

func EncodeHistoryInputs(v SavedInputs, out *workspacesnapshot.AppPageInputs) {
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

func DecodeHistoryInputs(v *workspacesnapshot.AppPageInputs) (out SavedInputs) {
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
	return out
}

func EncodeHistoryPosition(v SavedReading, out *workspacesnapshot.AppPageReading) {
	out.History = workspacecodec.EncodeListPosition(v.History)
	out.GraphX = v.GraphX
	out.ConditionX = v.ConditionX
	out.ConditionY = v.ConditionY
	out.HistoryCursor = v.HistoryCursor
}

func DecodeHistoryPosition(v *workspacesnapshot.AppPageReading) (out SavedReading) {
	out.History = workspacecodec.DecodeListPosition(v.History)
	out.GraphX = v.GraphX
	out.ConditionX = v.ConditionX
	out.ConditionY = v.ConditionY
	out.HistoryCursor = v.HistoryCursor
	return out
}

func EncodeAppliedHistory(v Saved, out *workspacesnapshot.AppSavedPage) {
	out.AppliedFilter = workspacecodec.Pointer(v.AppliedFilter, EncodeFilter)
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

func DecodeAppliedHistory(v *workspacesnapshot.AppSavedPage) (out Saved) {
	out.AppliedFilter = workspacecodec.Pointer(v.AppliedFilter, DecodeFilter)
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
	return out
}

func EncodeRequestedHistory(v Requested, out *workspacesnapshot.AppSavedPage) {
	out.RelatedOrigin = v.RelatedOrigin
	out.RequestedQuery = workspacecodec.Pointer(v.RequestedQuery, encodeFailure)
	out.FailedQuery = workspacecodec.Pointer(v.FailedQuery, encodeFailure)
}

func DecodeRequestedHistory(v *workspacesnapshot.AppSavedPage) (out Requested) {
	out.RelatedOrigin = v.RelatedOrigin
	out.RequestedQuery = workspacecodec.Pointer(v.RequestedQuery, decodeFailure)
	out.FailedQuery = workspacecodec.Pointer(v.FailedQuery, decodeFailure)
	return out
}

func EncodeFilter(v Filter) workspacesnapshot.AppFilterState {
	var out workspacesnapshot.AppFilterState
	out.ReferenceMode = v.ReferenceMode
	out.Context = slices.Clone(v.Context)
	out.Query = workspacecodec.EncodeQuery(v.Query)
	out.Included = maps.Clone(v.Included)
	out.Hidden = maps.Clone(v.Hidden)
	return out
}

func DecodeFilter(v workspacesnapshot.AppFilterState) Filter {
	var out Filter
	out.ReferenceMode = v.ReferenceMode
	out.Context = slices.Clone(v.Context)
	out.Query = workspacecodec.DecodeQuery(v.Query)
	out.Included = maps.Clone(v.Included)
	out.Hidden = maps.Clone(v.Hidden)
	return out
}

func encodeFailure(v QueryFailure) workspacesnapshot.AppQueryFailure {
	var out workspacesnapshot.AppQueryFailure
	out.Status = v.Status
	out.Scope = workspacecodec.Pointer(v.Scope, EncodeFilter)
	out.Kind = v.Kind
	out.Query = workspacecodec.EncodeQuery(v.Query)
	out.Revision = v.Revision
	out.All = v.All
	out.Error = v.Error
	return out
}

func decodeFailure(v workspacesnapshot.AppQueryFailure) QueryFailure {
	var out QueryFailure
	out.Status = v.Status
	out.Scope = workspacecodec.Pointer(v.Scope, DecodeFilter)
	out.Kind = v.Kind
	out.Query = workspacecodec.DecodeQuery(v.Query)
	out.Revision = v.Revision
	out.All = v.All
	out.Error = v.Error
	return out
}

// Traversal keeps the main list inputs saved by workspaces predating pages.
type Traversal struct {
	Included, Hidden, Folds             map[string]bool
	Text, Kind, QueryPath, Since, Until string
}

func EncodeMainTraversal(v Traversal, out *workspacesnapshot.AppSavedSession) {
	out.Included = maps.Clone(v.Included)
	out.Hidden = maps.Clone(v.Hidden)
	out.Text = v.Text
	out.Kind = v.Kind
	out.QueryPath = v.QueryPath
	out.Since = v.Since
	out.Until = v.Until
	out.Folds = maps.Clone(v.Folds)
}

func DecodeMainTraversal(v *workspacesnapshot.AppSavedSession) (out Traversal) {
	out.Included = maps.Clone(v.Included)
	out.Hidden = maps.Clone(v.Hidden)
	out.Text = v.Text
	out.Kind = v.Kind
	out.QueryPath = v.QueryPath
	out.Since = v.Since
	out.Until = v.Until
	out.Folds = maps.Clone(v.Folds)
	return out
}

// The active page owns the reference choices. The first page owns the inputs.
func (s State) RestoreReferences(v Traversal) State {
	if v.Included != nil {
		s = s.WithIncluded(v.Included)
	}
	if v.Hidden != nil {
		s = s.WithHidden(v.Hidden)
	}
	return s
}
func (s State) RestoreTraversal(v Traversal) State {
	if v.Folds != nil {
		s = s.WithFolds(v.Folds)
	}
	s = s.WithDraft(s.Draft().WithText(v.Text).WithKind(v.Kind))
	q := s.Query()
	q.Text, q.Kind, q.Regexp = s.ShownSearch()
	q.Path, q.Since, q.Until = v.QueryPath, v.Since, v.Until
	return s.WithQuery(q)
}

func (t Traversal) LegacyScope() (mode string, included, hidden map[string]bool) {
	mode = "all"
	if len(t.Included) > 0 {
		mode = "selected"
	}
	return mode, enabledFlags(t.Included), enabledFlags(t.Hidden)
}
func enabledFlags(v map[string]bool) map[string]bool {
	out := map[string]bool{}
	for id, active := range v {
		if active {
			out[id] = true
		}
	}
	return out
}
