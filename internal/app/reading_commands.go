package app

// Cross-feature coordination. Derive available reading actions from the page, selected file
// and detail conditions.

import (
	"xggit/internal/feature/detail"
)

func readingPage(p *page) bool {
	return p != nil && p.Kind().Traits().Reading
}
func detailConditions(p *page) detail.Conditions {
	if p == nil {
		return detail.Conditions{}
	}
	return (detail.Availability{Kind: p.Kind(), Target: p.ReadingTarget(), Commit: p.CommitID(), Path: p.CurrentPath(), Restoring: p.restoreUnfinished(), History: hasHistory(p), Focused: p.info.Focused(), Large: p.fileBody.Large(), Module: p.fileBody.HasModule(), Primary: p.primaryJob.Busy, Detail: p.detailJob.Busy, File: p.fileJob.Busy}).Conditions()
}

func availableReadingViews(p *page) []string {
	return p.fileBody.Views(p.CurrentPath(), p.md != nil)
}
