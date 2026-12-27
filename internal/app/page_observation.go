package app

// Cross-feature coordination. Cache page projection keys and the borrowed selection on the UI
// thread.

import (
	"sort"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

// This is derived, owner-thread-only data. It is never persisted or returned.
// Query slices are compared by value, including in-place tail changes. Selection
// uses the existing authoritative revision and is cloned for public queries.
type pageObservationCache struct {
	owner             *page
	query             gitread.Query
	queryKey          string
	menuKey           string
	selectionRevision uint64
	selectionCount    int
	selected          []string
	selectionKey      string
}

func (c *pageObservationCache) bindPage(p *page) {
	if c.owner != p {
		*c = pageObservationCache{owner: p}
	}
}

func (c *pageObservationCache) observeQuery(p *page) {
	c.bindPage(p)
	if c.queryKey == "" || !p.timeline.QueryMatches(c.query) {
		c.query = p.timeline.Query()
		c.queryKey = cmdkernel.Key(c.query)
		c.menuKey = ""
	}
}

func (p *page) navigationQueryToken() string {
	c := &p.observation
	c.observeQuery(p)
	if c.menuKey == "" {
		q := c.query
		q.Skip, q.Limit = 0, 0
		c.menuKey = cmdkernel.Key(q)
	}
	return c.menuKey
}

// Borrowed only by owner-thread projections. Each changed selection gets a
// fresh slice, so older frames keep their original order. Public state and
// historyview.Reframe copy it before exposing any mutable data.
func (c *pageObservationCache) selectedIDs(p *page) []string {
	c.bindPage(p)
	if c.selectionRevision != p.timeline.Selected().Revision() || c.selectionCount != p.timeline.Selected().Len() {
		c.selected = nil
		if p.timeline.Selected().Len() != 0 {
			c.selected = make([]string, 0, p.timeline.Selected().Len())
			for id := range p.timeline.Selected().All() {
				c.selected = append(c.selected, id)
			}
			sort.Strings(c.selected)
		}
		c.selectionRevision, c.selectionCount = p.timeline.Selected().Revision(), p.timeline.Selected().Len()
		c.selectionKey = ""
	}
	return c.selected
}

func (c *pageObservationCache) fingerprints(p *page) (string, string) {
	c.observeQuery(p)
	ids := c.selectedIDs(p)
	if c.selectionKey == "" {
		c.selectionKey = cmdkernel.Key(ids)
	}
	return c.queryKey, c.selectionKey
}

func (p *page) observedSelection() []string       { return p.observation.selectedIDs(p) }
func (p *page) observationKeys() (string, string) { return p.observation.fingerprints(p) }
