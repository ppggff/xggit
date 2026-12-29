package app

// Cross-feature coordination. Resolve the page's displayed diff options against its reading
// preferences.

import (
	"xggit/internal/feature/body"
	"xggit/internal/filereading"
)

func (a *App) pageDiffContext(p *page) string {
	return p.fileBody.EffectiveContext(a.effectiveReadingOptions(p).Context)
}

func (a *App) fileBodyDiffOptions(p *page) filereading.DiffOptions {
	v := a.effectiveReadingOptions(p)
	return p.fileBody.DiffOptions(v.Layout, v.Context)
}
func (a *App) configurePageDiff(p *page) {
	if p != nil && p.fileBody.Model() != nil {
		p.fileBody = p.fileBody.WithPageContext(a.effectiveReadingOptions(p).Context)
	}
}

type UIDiffSource = body.UIDiffSource
type UIDiffState = body.UIDiffState

func (p *page) diffSources() []UIDiffSource {
	if p.repo == nil {
		return nil
	}
	return body.DiffSources(p.ReadingTarget(), p.File(), p.CurrentPath(), p.repo.EmptyTree)
}

func (a *App) diffUIState(p *page) *UIDiffState {
	if detailTargetPending(p) || !p.hasDiff() {
		return nil
	}
	return p.fileBody.DiffReport(p.fileBodyReadingValue(), a.fileBodyDiffOptions(p), a.diffReadingToken(p), a.pageDiffContext(p), p.diffSources())
}
