// Cross-feature coordination. Bridge this owner's checkpoint to the
// original workspace schema without replaying its commands.
package app

import (
	"slices"
	"xggit/internal/pagekind"
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func captureSearchRecordInputs(p *page, v *pageInputs) {
	v.savedSearchPanel = p.searchPanel.Save()
}

func installSearchRecordInputs(p *page, v *pageInputs) {
	p.searchPanel = p.searchPanel.Restored(v.savedSearchPanel)
}

func encodeSearchRecordInputs(v *pageInputs, out *workspacesnapshot.AppPageInputs) {
	out.SearchRecordsOpen = v.SearchRecordsOpen
	out.SearchRecordsFilter = v.SearchRecordsFilter
}

func decodeSearchRecordInputs(v *workspacesnapshot.AppPageInputs, out *pageInputs) {
	out.SearchRecordsOpen = v.SearchRecordsOpen
	out.SearchRecordsFilter = v.SearchRecordsFilter
}

func captureMatchReading(p *page, v *pageReading) {
	p.captureSearchComponentPose()
	v.savedMatches = p.search.Save()
}

func installMatchReading(p *page, v *pageReading) {
	p.search = p.search.ScrolledTo(v.savedMatches)
}

func encodeMatchReading(v *pageReading, out *workspacesnapshot.AppPageReading) {
	out.Matches = workspacecodec.EncodeListPosition(v.Matches)
	out.MatchesAnchor = workspacecodec.Pointer(v.MatchesAnchor, workspacecodec.EncodeSearchTarget)
	out.SearchX = v.SearchX
	out.SearchY = v.SearchY
	out.MatchSelected = slices.Clone(v.MatchSelected)
	out.MatchRow = v.MatchRow
	out.MatchTarget = workspacecodec.Pointer(v.MatchTarget, workspacecodec.EncodeSearchTarget)
	out.MatchSelectedTargets = workspacecodec.Slice(v.MatchSelectedTargets, workspacecodec.EncodeSearchTarget)
}

func decodeMatchReading(v *workspacesnapshot.AppPageReading, out *pageReading) {
	out.Matches = workspacecodec.DecodeListPosition(v.Matches)
	out.MatchesAnchor = workspacecodec.Pointer(v.MatchesAnchor, workspacecodec.DecodeSearchTarget)
	out.SearchX = v.SearchX
	out.SearchY = v.SearchY
	out.MatchSelected = slices.Clone(v.MatchSelected)
	out.MatchRow = v.MatchRow
	out.MatchTarget = workspacecodec.Pointer(v.MatchTarget, workspacecodec.DecodeSearchTarget)
	out.MatchSelectedTargets = workspacecodec.Slice(v.MatchSelectedTargets, workspacecodec.DecodeSearchTarget)
}

func capturePageSearch(p *page, v *savedPage) {
	v.savedSearch = p.search.Applied().Save()
}

func installPageSearch(p *page, v *savedPage) {
	p.search = p.search.Within(v.SearchSubset)
}

func encodePageSearch(v *savedPage, out *workspacesnapshot.AppSavedPage) {
	out.SearchSubset = workspacecodec.Slice(v.SearchSubset, workspacecodec.EncodeSearchTarget)
	out.SearchApplied = v.SearchApplied
	out.AppliedSearch = v.AppliedSearch
	out.AppliedSearchRegexp = v.AppliedSearchRegexp
}

func decodePageSearch(v *workspacesnapshot.AppSavedPage, out *savedPage) {
	out.SearchSubset = workspacecodec.Slice(v.SearchSubset, workspacecodec.DecodeSearchTarget)
	out.SearchApplied = v.SearchApplied
	out.AppliedSearch = v.AppliedSearch
	out.AppliedSearchRegexp = v.AppliedSearchRegexp
}

func captureEarlierSearch(p *page, v *savedPage) {
	normalizeLegacySearch(v)
}

func captureWaitingSearch(p *page, v *savedPage) {
	p.saveWaitingSearch(v)
}

func restoreCodeSearch(v savedPage) bool {
	return v.savedSearch.ShouldRestore(v.Inputs != nil)
}
func normalizeLegacySearch(v *savedPage) {
	if v.Kind == pagekind.Search && v.Inputs == nil {
		v.savedSearch = v.savedSearch.FromLegacy(v.SearchText, v.Query.Text)
	}
}
