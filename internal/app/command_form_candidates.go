package app

// Cross-feature coordination. Use the registered suggestions or the current repository and
// page for common fields.

import (
	"xggit/internal/feature/palette"
)

func (a *App) commandSuggestions(id, name string) []string {
	if source := commandFormFor(id).suggest; source != nil {
		if values, ok := source(a, id, name); ok {
			return values
		}
	}
	out := palette.NewSuggestions(a.commandPanel.Value(name))
	switch name {
	case "adapter":
		out.Add("ssh-native", "ssh-helper", "local")
	case "repository":
		for _, s := range a.sessions.All() {
			key := s.repo.Identity()
			out.Add(key)
		}
	case "page":
		for _, s := range a.sessions.All() {
			for _, p := range s.pages.All() {
				out.Add(p.id)
			}
		}
	case "target":
		if s := a.panelOwnerContext(); s != nil {
			for _, ref := range s.refs {
				out.Add(ref.Name)
			}
			if p := s.current(); p != nil {
				for i, c := range p.timeline.All() {
					if i == 100 {
						break
					}
					out.Add(c.OID)
				}
			}
		}
	case "path":
		if s := a.panelOwnerContext(); s != nil && s.current() != nil {
			for _, file := range s.current().files.Files() {
				out.Add(file.Path)
			}
		}
	case "revision":
		if s := a.panelOwnerContext(); s != nil {
			for _, r := range s.refs {
				out.Add(r.OID)
			}
			if p := s.current(); p != nil {
				out.Add(p.commit.OID, p.Comparison.Old, p.Comparison.New)
			}
		}
	case "requestId":
		out.Add(a.commands.RequestIDs()...)
	}
	return out.Values()
}
func (a *App) commandSuggestionLabel(id, value string) string {
	if label := commandFormFor(id).label; label != nil {
		return label(a, value)
	}
	return value
}
