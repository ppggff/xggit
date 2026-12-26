// Cross-feature coordination. Bridge this owner's checkpoint to the
// original workspace schema without replaying its commands.
package app

import (
	"xggit/internal/feature/compare"
	"xggit/internal/workspacesnapshot"
)

func captureComparisonInputs(p *page, v *pageInputs) {
	v.savedComparisonInputs = p.compare.Inputs().Save()
}

func installComparisonInputs(p *page, v *pageInputs) {
	p.compare = p.compare.WithInputs(compare.RestoreInputs(v.savedComparisonInputs))
}

func encodeComparisonInputs(v *pageInputs, out *workspacesnapshot.AppPageInputs) {
	out.CompareA = v.CompareA
	out.CompareB = v.CompareB
	out.ComparisonFind = v.ComparisonFind
}

func decodeComparisonInputs(v *workspacesnapshot.AppPageInputs, out *pageInputs) {
	out.CompareA = v.CompareA
	out.CompareB = v.CompareB
	out.ComparisonFind = v.ComparisonFind
}

func installEndComparisonVisit(p *page, v *savedPage) {
	p.endVisit()
}

func capturePageComparison(p *page, v *savedPage) {
	v.savedComparison = p.comparison().Save()
}

func installPageComparison(p *page, v *savedPage) {
	p.compare = p.comparison().Restored(v.savedComparison)
}

func encodePageComparison(v *savedPage, out *workspacesnapshot.AppSavedPage) {
	out.ComparisonOnly = v.ComparisonOnly
	out.ComparisonCompact = v.ComparisonCompact
	out.ComparisonMetadata = v.ComparisonMetadata
	out.ComparisonHistoryOpen, out.ComparisonCommon, out.ComparisonFileHistory = v.ComparisonHistoryOpen, v.ComparisonCommon, v.ComparisonFileHistory
}

func decodePageComparison(v *workspacesnapshot.AppSavedPage, out *savedPage) {
	out.ComparisonOnly = v.ComparisonOnly
	out.ComparisonCompact = v.ComparisonCompact
	out.ComparisonMetadata = v.ComparisonMetadata
	out.ComparisonHistoryOpen, out.ComparisonCommon, out.ComparisonFileHistory = v.ComparisonHistoryOpen, v.ComparisonCommon, v.ComparisonFileHistory
}

// A comparison visit temporarily covers another page. Save its input
// edits on the underlying document, keeping that document's commit list.
func coveredPage(p *page) (savedPage, bool) {
	if p.compare.Visiting() {
		v := *p.compared
		if v.Inputs != nil {
			inputs := *v.Inputs
			inputs.savedComparisonInputs = p.compare.Inputs().Save()
			v.Inputs = &inputs
		}
		// The commits that are listed belong to what was shown before the visit.
		only := v.ComparisonOnly
		v.savedComparison = p.comparison().Save()
		v.ComparisonOnly = only
		return v, true
	}
	return savedPage{}, false
}
