package app

// Cross-feature coordination. Keep comparison inputs and the page visited before inspecting a
// commit.

import (
	"xggit/internal/feature/compare"
)

func captureComparisonInputs(p *page, v *pageInputs) {
	writeComparisonInputsFields(v, p.compare.Inputs().Save())
}

func installComparisonInputs(p *page, v *pageInputs) {
	p.compare = p.compare.WithInputs(compare.RestoreInputs(readComparisonInputsFields(v)))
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

// A comparison visit temporarily covers another page. Save its input
// edits on the underlying document, keeping that document's commit list.
func coveredPage(p *page) (savedPage, bool) {
	if p.compare.Visiting() {
		v := *p.compared
		if v.Inputs != nil {
			inputs := *v.Inputs
			writeComparisonInputsFields(&inputs, p.compare.Inputs().Save())
			v.Inputs = &inputs
		}
		v.savedComparison = p.comparison().SavedUnderVisit(v.savedComparison)
		return v, true
	}
	return savedPage{}, false
}

func readComparisonInputsFields(v *pageInputs) compare.SavedInputs {
	return compare.SavedInputs{
		CompareA: v.CompareA, CompareB: v.CompareB, ComparisonFind: v.ComparisonFind,
	}
}

func writeComparisonInputsFields(v *pageInputs, s compare.SavedInputs) {
	v.CompareA, v.CompareB, v.ComparisonFind = s.CompareA, s.CompareB, s.ComparisonFind
}
