package app

// Reading options are a value snapshot, not a live link to application defaults.
// Typography remains an application setting.
type pageReadingOptions struct {
	Layout                           int
	Wrap, SourceWrap, ShowWhitespace bool
	Context                          string
}

// A missing source override is the pre-split format, where Wrap controlled both views.
func sourceWrapValue(diff bool, source *bool) bool {
	if source == nil {
		return diff
	}
	return *source
}

func sourceWrapOverride(diff, source bool) *bool {
	if diff == source {
		return nil
	}
	return &source
}

func readingOptionsFromPrefs(v prefs) pageReadingOptions {
	return pageReadingOptions{Layout: v.Layout, Wrap: v.Wrap, SourceWrap: sourceWrapValue(v.Wrap, v.SourceWrap), ShowWhitespace: v.ShowWhitespace, Context: defaultDiffContext(v.DiffContext)}
}
func (a *App) effectiveReadingOptions(p *page) pageReadingOptions {
	value := readingOptionsFromPrefs(a.prefs)
	if p != nil {
		if p.readingOptions != nil {
			value = *p.readingOptions
		}
		if p.diffContext != "" {
			value.Context = defaultDiffContext(p.diffContext)
		}
		if p.fullContext {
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
