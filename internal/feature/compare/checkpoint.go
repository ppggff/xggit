package compare

import (
	"xggit/internal/workspacesnapshot"
)

func EncodePageComparison(v *Saved, out *workspacesnapshot.AppSavedPage) {
	out.ComparisonOnly = v.ComparisonOnly
	out.ComparisonCompact = v.ComparisonCompact
	out.ComparisonMetadata = v.ComparisonMetadata
	out.ComparisonHistoryOpen, out.ComparisonCommon, out.ComparisonFileHistory = v.ComparisonHistoryOpen, v.ComparisonCommon, v.ComparisonFileHistory
}

func DecodePageComparison(v *workspacesnapshot.AppSavedPage, out *Saved) {
	out.ComparisonOnly = v.ComparisonOnly
	out.ComparisonCompact = v.ComparisonCompact
	out.ComparisonMetadata = v.ComparisonMetadata
	out.ComparisonHistoryOpen, out.ComparisonCommon, out.ComparisonFileHistory = v.ComparisonHistoryOpen, v.ComparisonCommon, v.ComparisonFileHistory
}

func EncodeComparisonInputs(v SavedInputs, out *workspacesnapshot.AppPageInputs) {
	out.CompareA = v.CompareA
	out.CompareB = v.CompareB
	out.ComparisonFind = v.ComparisonFind
}

func DecodeComparisonInputs(v *workspacesnapshot.AppPageInputs) (out SavedInputs) {
	out.CompareA = v.CompareA
	out.CompareB = v.CompareB
	out.ComparisonFind = v.ComparisonFind
	return out
}

func (s Page) SavedUnderVisit(previous Saved) Saved {
	next := s.Save()
	next.ComparisonOnly = previous.ComparisonOnly
	return next
}
