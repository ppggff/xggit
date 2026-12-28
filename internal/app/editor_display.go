package app

// Cross-feature coordination. Preserve existing page overrides while changing the defaults or
// one editor.

import (
	"xggit/internal/feature"
	"xggit/internal/feature/pages"
	"xggit/internal/feature/presentation"
	"xggit/internal/preferences"
)

func (a *App) editorPlan(p *page, args presentation.EditorRequest) (before, after feature.PresentationSummary, swap func(), stored *prefs, err error) {
	candidate := a.prefs
	if args.Scope == "page" && p != nil && !p.restorePending() {
		value := a.effectiveReadingOptions(p)
		candidate.Layout, candidate.Wrap, candidate.ShowWhitespace, candidate.DiffContext = value.Layout, value.Wrap, value.ShowWhitespace, a.pageDiffContext(p)
		candidate.SourceWrap = preferences.SourceWrap(value.Wrap, value.SourceWrap)
	}
	value := presentation.Editor{Layout: candidate.Layout, TabSize: candidate.TabSize, Wrap: candidate.Wrap, SourceWrap: preferences.SourceWraps(candidate.Wrap, candidate.SourceWrap), ShowWhitespace: candidate.ShowWhitespace, DiffContext: candidate.DiffContext}
	updated, e := args.Edit(value, p == nil || p.restorePending())
	if e != nil {
		err = e
		return
	}
	before, after = value.Summary(), updated.Summary()
	candidate.Layout, candidate.TabSize, candidate.Wrap, candidate.ShowWhitespace, candidate.DiffContext = updated.Layout, updated.TabSize, updated.Wrap, updated.ShowWhitespace, updated.DiffContext
	if args.Wrap != nil {
		candidate.SourceWrap = preferences.SourceWrap(updated.Wrap, updated.SourceWrap)
	}
	if args.Scope == "defaults" {
		stored = &candidate
		swap = func() {
			// Install any initial current-state snapshots before changing defaults.
			for _, s := range a.sessions.All() {
				a.initializeSessionReadingOptions(s)
			}
			a.installPreferences(candidate)
		}
	} else {
		value := pages.DefaultReading(candidate.Values)
		swap = func() {
			a.installEditorOverride(p, value, args.Context)
		}
	}
	return
}
