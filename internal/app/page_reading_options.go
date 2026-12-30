package app

// Cross-feature coordination. Keep per-page display choices across settings changes and
// detail reads.

import (
	"xggit/internal/feature/pages"
)

type pageReadingOptions = pages.ReadingOptions

func (a *App) effectiveReadingOptions(p *page) pageReadingOptions {
	defaults := pages.DefaultReading(a.prefs.Values())
	if p == nil {
		return defaults
	}
	return defaults.ForPage(p.readingOptions, p.fileBody.Context(), p.fileBody.Full())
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
