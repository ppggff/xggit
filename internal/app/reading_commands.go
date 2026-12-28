package app

// Cross-feature coordination. Derive available reading actions from the page, selected file
// and detail conditions.

import (
	"xggit/internal/feature/detail"
	"xggit/internal/pagekind"
	"xggit/internal/repopath"
)

func readingPage(p *page) bool {
	return p != nil && p.Kind().Traits().Reading
}
func detailConditions(p *page) detail.Conditions {
	if !readingPage(p) {
		return detail.Conditions{}
	}
	return detail.Conditions{Readable: true, Restoring: p.restoreUnfinished(), NeedsCommit: hasHistory(p) && p.CommitID() == "", Focused: p.info.Focused(), Working: p.Kind() == pagekind.Working, HasFile: p.CurrentPath() != "", HasSides: p.Scope() == "conflicts" || p.Comparison().Old != "", Notice: p.fileBody.Large() || p.fileBody.Module() != nil, Busy: p.primaryJob.Busy || p.detailJob.Busy, FileBusy: p.fileJob.Busy}
}
func readingPageDisabled(p *page, id string) string { return detailConditions(p).Disabled(id) }
func validateReadingPath(name string) error         { return repopath.Validate(name) }

func availableReadingViews(p *page) []string {
	out := []string{}
	if p.hasDiff() {
		out = append(out, "diff")
	}
	if p.hasSource() {
		out = append(out, "source")
	}
	if p.fileBody.CanPreview(p.CurrentPath(), p.md != nil) {
		out = append(out, "preview")
	}
	return out
}
