package app

// Cross-feature coordination. Keep per-page display choices across settings changes and
// detail reads.

import "xggit/internal/preferences"

// Reading options are a value snapshot, not a live link to application defaults.
// Typography remains an application setting.
type pageReadingOptions struct {
	Layout                           int
	Wrap, SourceWrap, ShowWhitespace bool
	Context                          string
}

func readingOptionsFromPrefs(v prefs) pageReadingOptions {
	return pageReadingOptions{Layout: v.Layout, Wrap: v.Wrap, SourceWrap: preferences.SourceWraps(v.Wrap, v.SourceWrap), ShowWhitespace: v.ShowWhitespace, Context: preferences.DiffContext(v.DiffContext)}
}
func (a *App) effectiveReadingOptions(p *page) pageReadingOptions {
	value := readingOptionsFromPrefs(a.prefs)
	if p != nil {
		if p.readingOptions != nil {
			value = *p.readingOptions
		}
		if p.fileBody.Context() != "" {
			value.Context = preferences.DiffContext(p.fileBody.Context())
		}
		if p.fileBody.Full() {
			value.Context = "full"
		}
	}
	return value
}
func (a *App) initializePageReadingOptions(p, origin *page) {
	if p == nil || p.readingOptions != nil {
		return
	}
	v := a.effectiveReadingOptions(origin)
	p.readingOptions = &v
}
func (a *App) initializeSessionReadingOptions(s *session) {
	for _, p := range s.pages.All() {
		a.initializePageReadingOptions(p, nil)
	}
	for _, p := range s.workPages {
		a.initializePageReadingOptions(p, nil)
	}
}

// Install the selected page's effective values. Other open pages keep the
// options they inherited when they were created.
func (a *App) installEditorOverride(p *page, value pageReadingOptions, context string) {
	p.readingOptions = &value
	if context != "" {
		p.installBodyState(p.fileBody.WithContext(context, context == "full"))
	}
	a.configurePageDiff(p)
}

// installOpeningOptions takes the original detached options when a new
// destination joins the roster.
func (p *page) installOpeningOptions(options *pageReadingOptions) { p.readingOptions = options }
