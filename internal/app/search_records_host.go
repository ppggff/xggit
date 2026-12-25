package app

import (
	"maps"

	"xggit/internal/feature/search"
)

type searchRecordsHost struct{ repositoryHost }

func (t availabilityContext) searchRecordsHost() search.Host {
	return searchRecordsHost{t.repositoryHost()}
}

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
	return func() { h.a.prefs.Searches = stored.Searches }, nil
}
