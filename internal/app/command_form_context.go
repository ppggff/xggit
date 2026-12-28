package app

// Cross-feature coordination. Read the current page, connection and editor settings before
// applying declared defaults.

import (
	"xggit/internal/feature/palette"
	"xggit/internal/feature/sequence"
	"xggit/internal/feature/settings"
)

func (a *App) commandFormDefaults(id string) map[string]string {
	spec, _ := a.formDefinition(id)
	if sequence.UserCommand(id) {
		return palette.UserDefaults(spec.Parameters)
	}
	c := palette.FormContext{Server: a.connections.State.Form().Address, Executable: settings.FormExecutable(a.settings.State, a.prefs.GitExecutable), TabWidth: a.prefs.TabSize, Whitespace: a.prefs.ShowWhitespace}
	if s := a.current(); s != nil {
		c.HasRepository, c.Repository = true, s.repo.Identity()
		if p := s.current(); p != nil {
			c.HasPage, c.Page, c.Draft = true, p.ID(), p.timeline.Draft()
			c.Path, c.Revision, c.Context = p.CurrentPath(), codeSearchRevision(s, p), a.pageDiffContext(p)
		}
	}
	f := commandFormFor(id)
	return c.Prefill(spec.Parameters, f.initial.bind(a, id), f.defaults.bind(a, id), f.normalize)
}

func (set formDefaults) bind(a *App, id string) func(map[string]string) {
	if set == nil {
		return nil
	}
	return func(out map[string]string) { set(a, id, out) }
}
