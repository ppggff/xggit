package search

import (
	"slices"
	"xggit/internal/pagekind"
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func EncodeMatchReading(v *Saved, out *workspacesnapshot.AppPageReading) {
	out.Matches = workspacecodec.EncodeListPosition(v.Matches)
	out.MatchesAnchor = workspacecodec.Pointer(v.MatchesAnchor, workspacecodec.EncodeSearchTarget)
	out.SearchX = v.SearchX
	out.SearchY = v.SearchY
	out.MatchSelected = slices.Clone(v.MatchSelected)
	out.MatchRow = v.MatchRow
	out.MatchTarget = workspacecodec.Pointer(v.MatchTarget, workspacecodec.EncodeSearchTarget)
	out.MatchSelectedTargets = workspacecodec.Slice(v.MatchSelectedTargets, workspacecodec.EncodeSearchTarget)
}

func DecodeMatchReading(v *workspacesnapshot.AppPageReading, out *Saved) {
	out.Matches = workspacecodec.DecodeListPosition(v.Matches)
	out.MatchesAnchor = workspacecodec.Pointer(v.MatchesAnchor, workspacecodec.DecodeSearchTarget)
	out.SearchX = v.SearchX
	out.SearchY = v.SearchY
	out.MatchSelected = slices.Clone(v.MatchSelected)
	out.MatchRow = v.MatchRow
	out.MatchTarget = workspacecodec.Pointer(v.MatchTarget, workspacecodec.DecodeSearchTarget)
	out.MatchSelectedTargets = workspacecodec.Slice(v.MatchSelectedTargets, workspacecodec.DecodeSearchTarget)
}

func EncodePageSearch(v *SavedQuery, out *workspacesnapshot.AppSavedPage) {
	out.SearchSubset = workspacecodec.Slice(v.SearchSubset, workspacecodec.EncodeSearchTarget)
	out.SearchApplied = v.SearchApplied
	out.AppliedSearch = v.AppliedSearch
	out.AppliedSearchRegexp = v.AppliedSearchRegexp
}

func DecodePageSearch(v *workspacesnapshot.AppSavedPage, out *SavedQuery) {
	out.SearchSubset = workspacecodec.Slice(v.SearchSubset, workspacecodec.DecodeSearchTarget)
	out.SearchApplied = v.SearchApplied
	out.AppliedSearch = v.AppliedSearch
	out.AppliedSearchRegexp = v.AppliedSearchRegexp
}

func EncodeSearchRecordInputs(v *SavedPanel, out *workspacesnapshot.AppPageInputs) {
	out.SearchRecordsOpen = v.SearchRecordsOpen
	out.SearchRecordsFilter = v.SearchRecordsFilter
}

func DecodeSearchRecordInputs(v *workspacesnapshot.AppPageInputs, out *SavedPanel) {
	out.SearchRecordsOpen = v.SearchRecordsOpen
	out.SearchRecordsFilter = v.SearchRecordsFilter
}

// Only search pages without an input record predate separate applied
// and draft text. Modern pages must be allowed to keep an empty query.
func (v SavedQuery) WithLegacySearch(kind pagekind.Kind, hasInputs bool, text, query string) SavedQuery {
	if kind == pagekind.Search && !hasInputs {
		return v.FromLegacy(text, query)
	}
	return v
}
