package app

// Cross-feature coordination. Keep comparison inputs and the page visited before inspecting a
// commit.

import (
	"xggit/internal/feature/compare"
	"xggit/internal/workspacesnapshot"
)

// The two endpoints follow the history fields in inputDrafts.
func (v *pageInputs) setComparisonInputs(saved compare.SavedInputs) {
	v.ComparisonFind, v.CompareA, v.CompareB = saved.ComparisonFind, saved.CompareA, saved.CompareB
}

func captureComparisonInputs(p *page, v *pageInputs) {
	v.setComparisonInputs(p.compare.Inputs().Save())
}

func installComparisonInputs(p *page, v *pageInputs) {
	saved := compare.SavedInputs{ComparisonFind: v.ComparisonFind, CompareA: v.CompareA, CompareB: v.CompareB}
	p.compare = p.compare.WithInputs(compare.RestoreInputs(saved))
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
			inputs.setComparisonInputs(p.compare.Inputs().Save())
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
