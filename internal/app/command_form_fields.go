package app

// Registration. Provide field adapters shared by command declarations and submission.

import (
	"encoding/json"
	"maps"

	"xggit/internal/feature/pages"
	"xggit/internal/feature/palette"
	"xggit/internal/pagekind"
)

func (a *App) panelList() pagekind.List {
	if s := a.panelOwnerContext(); s != nil {
		return s.current().Kind().Traits().List
	}
	return pagekind.NoList
}
func (a *App) panelCommandArguments(spec UICommandSpec) json.RawMessage {
	f := commandFormFor(spec.ID)
	if f.visible == nil {
		return a.commandPanel.Arguments(spec.Parameters, nil, f.includeEmpty)
	}
	list := a.panelList
	return a.commandPanel.Arguments(spec.Parameters, func(name string, v map[string]string) bool { return f.visible.Shows(name, v, list) }, f.includeEmpty)
}

// Initial values precede the current page's common context. Defaults follow
// it. When a phase needs more than one source, keep the order at the call site.
func fillInOrder(steps ...formDefaults) formDefaults {
	return func(a *App, id string, v map[string]string) {
		for _, set := range steps {
			set(a, id, v)
		}
	}
}
func fixedFields(values map[string]string) formDefaults {
	return func(_ *App, _ string, v map[string]string) { maps.Copy(v, values) }
}
func (a *App) formPage() *page {
	if s := a.current(); s != nil {
		return s.current()
	}
	return nil
}
func withFormPage(fill func(*page, map[string]string)) formDefaults {
	return func(a *App, _ string, v map[string]string) {
		if p := a.formPage(); p != nil {
			fill(p, v)
		}
	}
}
func fileDefaults(history bool) formDefaults {
	return withFormPage(func(p *page, v map[string]string) {
		pages.FileDefaults(v, history, p.NavigationFile(p.repo, p.hasDiff()))
	})
}

func revisionInWorktree(a *App, _ string, v map[string]string) {
	v["revision"] = ""
	if s := a.current(); s != nil {
		v["worktree"] = s.repo.Path
	}
}

// Providers are unbound registrations. Only the window can supply the
// owner, and only after the matching field has been selected.
type suggestionProvider func(a *App, id, name string) []string
type candidateSource func(*App, *palette.Suggestions)

type fieldProvider func(*App, string, string) palette.Candidates
type fieldOffer palette.Offer[fieldProvider]

func (o fieldOffer) For(field string, source suggestionProvider) fieldOffer {
	return fieldOffer(palette.Offer[fieldProvider](o).For(field, func(a *App, id, name string) palette.Candidates {
		return palette.Candidates{IDs: source(a, id, name)}
	}))
}
func offer(field string, source suggestionProvider) fieldOffer {
	return fieldOffer(nil).For(field, source)
}

func ranked(fill candidateSource) suggestionProvider {
	return func(a *App, _, name string) []string {
		return palette.Ranked(a.commandPanel.Value(name), func(out *palette.Suggestions) { fill(a, out) })
	}
}
