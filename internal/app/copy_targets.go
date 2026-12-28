package app

// Cross-feature coordination. Offer metadata for the file, tree rows and headers currently
// visible.

import (
	"xggit/internal/feature/clipboard"
	"xggit/internal/filereading"
	"xggit/internal/gitread"
)

type UICopyTarget = clipboard.Target
type copyValue = clipboard.Option

func copyPath(p *page, target string) clipboard.Path {
	if p == nil {
		return clipboard.Path{}
	}
	return clipboard.VisiblePath(target, p.CurrentPath(), p.loadingSnapshot, func() (gitread.File, bool, bool) {
		file, listed := p.files.Listed(target)
		return file, listed, p.files.Tree().IsFolder(target)
	})
}
func copyPathKnown(p *page, target string) bool { return copyPath(p, target).Known() }
func copyPathValues(p *page, target string) []copyValue {
	if p == nil {
		return nil
	}
	return copyPath(p, target).Options(p.repo)
}
func (a *App) copyHeaderValues(p *page) []copyValue {
	if p == nil {
		return nil
	}
	return clipboard.HeaderOptions(p.hasDiff(), p.fileJob.Busy, p.loadingSnapshot, func() (filereading.DiffView, error) {
		return p.fileBody.Model().DiffView(p.fileBodyReadingValue(), a.fileBodyDiffOptions(p))
	}, func() string { return a.fileBodyDocumentIdentity(p) }, p.fileBody.Headers())
}
func (a *App) copyMetadata(s *session, p *page, kind, target string) (string, error) {
	return clipboard.ResolveMetadata(kind, target, p.repo, s.refs, s.worktrees, func() []copyValue { return copyPathValues(p, target) }, func() []copyValue { return a.copyHeaderValues(p) })
}
func (a *App) copyTargets(p *page) []UICopyTarget {
	return clipboard.PageTargets(copyPathValues(p, p.CurrentPath()), a.copyHeaderValues(p))
}
