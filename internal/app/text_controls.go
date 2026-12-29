package app

// Cross-feature coordination. Bind each native editor to the instance of the page or panel
// that supplies its text.

import (
	"iter"
	"maps"

	"xggit/internal/feature/presentation"
)

// Saved caret keys identify the semantic field; native clients additionally
// bind to its current owner instance. Rebuilding the same saved page ID cannot
// deliver an old pending native edit to the replacement page.
func (a *App) textLifetime(key string) string {
	run := a.commandRun()
	source := presentation.FieldSources{
		Page: a.textPage,
		Repository: func(id string) (uint64, bool) {
			_, epoch, ok := presentation.FieldOwner(a.current(), a.sessions.Len(), a.sessions.At, func(s *session) (uint64, bool) {
				return s.commandEpoch, s.repo != nil && s.repo.Identity() == id
			})
			return epoch, ok
		},
		Theme:       func(run, key string) string { return a.themes.State.Field(run, key) },
		Catalog:     func(run string) string { return a.catalog.State.Lifetime(run) },
		Versions:    func(run string) string { return a.versions.State.Lifetime(run) },
		Settings:    func(run string) string { return a.settings.State.Lifetime(run) },
		Form:        func() (uint64, string) { return a.commandPanel.InputSession(), a.commandPanel.ID() },
		Library:     func() uint64 { return a.commandLibrary.Session() },
		Operations:  func() uint64 { return a.operations.State.Session() },
		Diagnostic:  func() uint64 { return a.logs.State.Session() },
		Navigator:   func() uint64 { return a.navigator.InputSession() },
		Connections: func() uint64 { return a.connections.State.Session() },
	}
	return source.Lifetime(run, key)
}

func (a *App) textPage(id string) (presentation.FieldPage, bool) {
	s, p, ok := presentation.FieldOwner(a.current(), a.sessions.Len(), a.sessions.At, func(s *session) (*page, bool) {
		return presentation.FieldTarget(id, s.pages.Len(), s.pages.At, func() iter.Seq2[string, *page] { return maps.All(s.workPages) }, (*page).ID)
	})
	if !ok {
		return presentation.FieldPage{}, false
	}
	v := presentation.FieldPage{Repository: s.commandEpoch, Page: p.commandInstance, Records: p.searchPanel.Input()}
	if o := p.fileBody.Outline(); o != nil {
		v.Outline = o.Instance()
	}
	return v, true
}
