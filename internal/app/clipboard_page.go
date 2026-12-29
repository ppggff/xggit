package app

// Cross-feature coordination. Expose only the admitted page to metadata and text selection.

import (
	"xggit/internal/feature/clipboard"
	"xggit/internal/feature/history"
	"xggit/internal/feature/tag"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

type clipboardPage struct {
	a     *App
	owner *session
	page  *page
}

func (v clipboardPage) Number(kind, target string) (uint64, bool) {
	if v.a.collaboration.store == nil {
		return 0, false
	}
	return v.a.collaboration.store.PublicNumber(v.a.collaborationSpace(v.owner), kind, target), true
}
func (v clipboardPage) Commit(target string, parent bool) (gitread.Commit, bool) {
	p := v.page
	if p.Kind() == pagekind.Blame && target != "" {
		return clipboard.Blame(p.blame.All(), target), true
	}
	return clipboard.Commit(p.Commit(), p.timeline.All(), p.comparisonCommit, target, parent), false
}
func (v clipboardPage) Short(oid string) string { return v.a.short(oid) }
func (v clipboardPage) Markdown() (string, bool) {
	if v.page.fileBody.Outline() == nil || v.page.md == nil {
		return "", false
	}
	return v.page.fileBody.Text(), true
}
func (v clipboardPage) File() (string, string) { return v.page.CurrentPath(), v.page.SourceRevision() }
func (v clipboardPage) Metadata(kind, target string) (string, error) {
	return v.a.copyMetadata(v.owner, v.page, kind, target)
}
func (v clipboardPage) Condition(target string) (string, error) {
	p := v.page
	return history.ConditionText(p.timeline, target, func() []history.Condition {
		return p.timeline.PageFilters(p.Kind(), english.Text([]string{v.a.prefs.Language}))
	})
}
func (v clipboardPage) Artifact() (string, string, bool) {
	p := v.page
	if p.Kind() != pagekind.Artifact || !p.hasSource() || p.fileJob.Busy {
		return "", "", false
	}
	return p.ID(), p.fileBody.Text(), true
}
func (v clipboardPage) Tag(object bool) (string, string, error) {
	return tag.CopyID(v.page.tagContent, object)
}
func (v clipboardPage) Module() *gitread.SubmoduleInfo { return v.page.fileBody.Module() }
