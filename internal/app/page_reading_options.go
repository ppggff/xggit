package app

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
