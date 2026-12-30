package app

// Cross-feature coordination. Preserve existing page overrides while changing the defaults or
// one editor.

import (
	"xggit/internal/feature"
	"xggit/internal/feature/pages"
	"xggit/internal/feature/presentation"
)

func (a *App) editorPlan(p *page, args presentation.EditorRequest) (before, after feature.PresentationSummary, swap func(), stored *prefs, err error) {
	candidate := a.prefs
	values := candidate.Values()
	before, after, err = args.PlanEditor(&values, p == nil || p.restorePending(), func() presentation.Editor {
		value := a.effectiveReadingOptions(p)
		return presentation.Editor{Layout: value.Layout, Wrap: value.Wrap, SourceWrap: value.SourceWrap, ShowWhitespace: value.ShowWhitespace, DiffContext: a.pageDiffContext(p)}
	})
	if err != nil {
		return
	}
	if args.Defaults() {
		candidate = candidate.WithValues(values)
		stored = &candidate
		swap = func() {
			// Install any initial current-state snapshots before changing defaults.
			for _, s := range a.sessions.All() {
				a.initializeSessionReadingOptions(s)
			}
			a.installPreferences(candidate)
		}
	} else {
		value := pages.DefaultReading(values)
		swap = func() {
			a.installEditorOverride(p, value, args.Context)
		}
	}
	return
}
