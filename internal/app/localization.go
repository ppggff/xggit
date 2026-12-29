package app

// Cross-feature coordination. Use the same locale for the window, page headings and commit
// information.

import (
	_ "embed"
	"encoding/json"

	"xggit/internal/pagekind"
	"xggit/internal/preferences"
	"xggit/internal/uitext"

	"github.com/egoist/mygo/ui"
)

// Catalog keys are UI text only. Repository content and persisted navigation
// identifiers must never pass through translation or be rewritten on language change.
//
//go:embed locale_en.json
var englishCatalog []byte
var english = func() uitext.Catalog {
	var catalog uitext.Catalog
	if err := json.Unmarshal(englishCatalog, &catalog); err != nil {
		panic(err)
	}
	return catalog
}()

func localize(tag, key string) string     { return english.Lookup(tag, key) }
func tr(c *ui.Context, key string) string { return localize(c.Locale(), key) }
func (a *App) tr(key string) string       { return localize(a.prefs.Language, key) }

func (a *App) pageTitle(p *page) string {
	h := pagekind.Heading{Title: p.Title(), Path: p.CurrentPath()}
	traits := p.Kind().Traits()
	if traits.TagObject && p.tagContent.Raw() {
		h.RawTag, h.TagLabel, h.TagID = true, p.tagContent.Label(), a.short(p.tagContent.Info().OID)
	}
	if traits.Comparison {
		if pair, _, paired := p.comparison().Compared(); paired {
			h.Pair, h.Old, h.New = true, a.short(pair.Old), a.short(pair.New)
		}
	}
	return p.Kind().Heading(h, a.tr)
}

func (a *App) short(id string) string {
	return id[:min(len(id), preferences.HashLength(a.prefs.HashLength))]
}
