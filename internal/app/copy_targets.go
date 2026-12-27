package app

// Cross-feature coordination. Offer metadata for the file, tree rows and headers currently
// visible.

import (
	"xggit/internal/feature/clipboard"
)

type UICopyTarget = clipboard.Target
type copyValue = clipboard.Option

func copyPathKnown(p *page, target string) bool {
	if p == nil || p.loadingSnapshot || target == "" {
		return false
	}
	_, file := p.files.Listed(target)
	dir := p.files.Tree().IsFolder(target)
	return file || dir || target == p.currentPath
}

func copyPathValues(p *page, target string) []copyValue {
	if !copyPathKnown(p, target) {
		return nil
	}

	var old string
	if file, ok := p.files.Listed(target); ok {
		old = file.OldPath
	}
	return clipboard.Paths(target, old, p.files.Tree().IsFolder(target), p.repo)
}
func (a *App) copyHeaderValues(p *page) []copyValue {
	if p == nil || !p.hasDiff() || p.fileJob.Busy || p.loadingSnapshot {
		return nil
	}
	view, err := p.fileBody.Model().DiffView(p.fileBodyReadingValue(), a.fileBodyDiffOptions(p))
	if err != nil {
		return nil
	}

	headers := view.Headers
	if len(view.Visible) > 0 {
		headers = nil
		for _, h := range view.Visible {
			headers = append(headers, p.fileBody.Headers().Header(h))
		}
	}

	if len(headers) == 0 {
		return nil
	}
	return clipboard.Headers(a.fileBodyDocumentIdentity(p), headers)
}
func (a *App) copyMetadata(s *session, p *page, kind, target string) (string, error) {
	var options []copyValue
	switch kind {
	case "file-name", "file-path", "file-absolute", "file-old-path":
		options = copyPathValues(p, target)
	case "hunk-header", "hunk-section":
		options = a.copyHeaderValues(p)
	}
	return clipboard.Metadata(kind, target, options, p.repo, s.refs, s.worktrees)
}
func (a *App) copyTargets(p *page) []UICopyTarget {
	return clipboard.Targets(append(copyPathValues(p, p.currentPath), a.copyHeaderValues(p)...))
}
