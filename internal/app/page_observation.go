package app

// Cross-feature coordination. Cache page projection keys and the borrowed selection on the UI
// thread.

import (
	"xggit/internal/feature/history"
)

// A copied page must not reuse another instance's selection cache.
// Borrow only on the owner thread. Public queries and historyview.Reframe
// make their own copies.
type pageObservationCache struct {
	owner    *page
	keys     history.Observation
	selected []string
}

func (p *page) observations() *pageObservationCache {
	c := &p.observation
	if c.owner != p {
		*c = pageObservationCache{owner: p}
	}
	return c
}
func (p *page) observedSelection() []string {
	c := p.observations()
	c.selected = p.timeline.SelectedIDs(&c.keys, c.selected)
	return c.selected
}
func (p *page) observationKeys() (query, selection string) {
	c := p.observations()
	c.selected, query, selection = p.timeline.Fingerprints(&c.keys, c.selected)
	return query, selection
}
