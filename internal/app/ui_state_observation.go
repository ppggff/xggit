// Cross-feature coordination. Compare live command and history projections on their owner thread.
package app

import (
	"slices"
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

func (a *App) uiStateToken() cmdkernel.StateToken { return a.observeUIState(false).Token }

// Builtins contribute only these four fields, in registry order, to the
// state fingerprint. User definitions retain their full dynamic schema.
type commandObservation struct {
	builtins [][4]string // ID, localized title, kind, disabled reason
	users    []UICommandSpec
}

func (o commandObservation) count() int { return len(o.builtins) + len(o.users) }

// The panel and navigator need labels and live availability, without a copy
// of every command's parameter tree and result contracts.
func (o commandObservation) choice(i int) (id, title, disabled string) {
	if i < len(o.builtins) {
		row := o.builtins[i]
		return row[0], row[1], row[3]
	}
	user := &o.users[i-len(o.builtins)]
	return user.ID, user.Title, user.Disabled
}

func (a *App) commandObservationSpecs() commandObservation {
	n := commandObservationCount()
	builtins := make([][4]string, n)
	for i := range n {
		d := commandObservationDefinition(i)
		kind := "action"
		if d.handler.query() {
			kind = "query"
		}
		builtins[i] = [4]string{d.ID, a.tr(d.Title), kind, a.commandDisabled(d)}
	}
	return commandObservation{builtins: builtins, users: a.userCommandSpecs()}
}

// Clone at the ownership boundary instead of decoding the complete snapshot
// again. Returned mutable containers must never alias application state.
func cloneUIQuery(q gitread.Query) gitread.Query {
	q.Tips = slices.Clone(q.Tips)
	q.Exact = slices.Clone(q.Exact)
	q.Filters = slices.Clone(q.Filters)
	return q
}
