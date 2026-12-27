package app

// Cross-feature coordination. Keep repository records independent of the result page.

import (
	"maps"

	"xggit/internal/feature/search"
)

type searchRecordsHost struct{ repositoryHost }

func (h searchHost) SavedSearches() search.RecordStore {
	return searchRecordsHost{repositoryHost{featureHost: h.featureHost, owner: h.owner, page: h.page}}
}
func (h searchHost) Actions() search.PageActions { return h }

func (h searchRecordsHost) Records() []search.Record {
	return h.a.prefs.Searches[recordKey(h.owner.repo)]
}

func (h searchRecordsHost) Save(list []search.Record) (func(), error) {
	stored := h.a.prefs
	stored.Searches = maps.Clone(h.a.prefs.Searches)
	if stored.Searches == nil {
		stored.Searches = map[string][]search.Record{}
	}
	stored.Searches[recordKey(h.owner.repo)] = list
	if err := h.a.persistPrefs(stored); err != nil {
		return nil, err
	}
	return func() { h.a.installSearchLists(stored.Searches) }, nil
}
