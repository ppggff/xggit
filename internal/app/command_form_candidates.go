package app

// Cross-feature coordination. Use the registered suggestions or the current repository and
// page for common fields.

import (
	"xggit/internal/feature/files"
	"xggit/internal/feature/palette"
)

func (a *App) commandSuggestions(id, name string) palette.Candidates {
	sources := palette.Offer[fieldProvider](commandFormFor(id).suggest)
	return sources.Candidates(name, func(source fieldProvider) palette.Candidates { return source(a, id, name) }, a.commandPanel.Value, palette.Sources{
		Repositories: a.sessions.Len(),
		Repository:   func(i int) string { return a.sessions.At(i).repo.Identity() },
		Pages:        func(i int) int { return a.sessions.At(i).pages.Len() },
		Page:         func(i, j int) string { return a.sessions.At(i).pages.At(j).ID() },
		Target:       func() palette.TargetChoices { return formTargets(a.panelOwnerContext()) },
		Paths: func(add func(string)) {
			if s := a.panelOwnerContext(); s != nil && s.current() != nil {
				files.SuggestPaths(s.current().files, add)
			}
		},
		Requests: func() []string { return a.commands.RequestIDs() },
	})
}
func formTargets(s *session) palette.TargetChoices {
	if s == nil {
		return palette.TargetChoices{}
	}
	v := palette.TargetChoices{Refs: s.refs}
	if p := s.current(); p != nil {
		v.HasPage = true
		v.Count = p.timeline.Len()
		v.Commit = func(i int) string { return p.timeline.ID(i) }
		v.Selected, v.Old, v.New = p.CommitID(), p.Comparison().Old, p.Comparison().New
	}
	return v
}
func (a *App) commandSuggestionLabel(id, value string) string {
	label := commandFormFor(id).label
	return palette.SuggestionLabel(value, label != nil, func(key string) string { return label(a, key) })
}
