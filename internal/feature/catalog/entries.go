package catalog

import (
	"cmp"
	"slices"
	"strings"

	"xggit/internal/repocatalog"
)

// Entries are the repositories that match a search, in the order of the catalog.
// The mode chooses among normal, archived, all and favorite ones.
func Entries(c repocatalog.Catalog, query, mode string) []repocatalog.Entry {
	query = strings.ToLower(query)
	out := make([]repocatalog.Entry, 0, len(c.Entries))
	for _, e := range c.Entries {
		switch {
		case mode == "archived" && !e.Archived, mode != "archived" && mode != "all" && e.Archived, mode == "favorites" && !e.Favorite:
			continue
		}
		if strings.Contains(strings.ToLower(e.Name+"\n"+e.Group+"\n"+c.SourceDisplay(e.Sources[e.DefaultSourceID])), query) {
			out = append(out, e)
		}
	}
	slices.SortFunc(out, func(x, y repocatalog.Entry) int {
		order := 0
		switch c.Sort {
		case "name":
		case "custom":
			order = cmp.Or(strings.Compare(x.Group, y.Group), cmp.Compare(x.Order, y.Order))
		default:
			order = cmp.Compare(y.LastOpened, x.LastOpened)
		}
		if order != 0 {
			return order
		}
		return cmp.Or(strings.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name)), strings.Compare(x.ID, y.ID))
	})
	return out
}

// OpenChoices uses one snapshot for both ordering and disambiguation.
func (c *Engine) OpenChoices(add func(source, label string)) {
	if c.store == nil {
		return
	}
	snapshot := c.store.Snapshot()
	entries := Entries(snapshot, "", "normal")
	names := make(map[string]int, len(entries))
	for _, entry := range entries {
		names[entry.Label()]++
	}
	for _, entry := range entries {
		label := entry.Label()
		if names[label] > 1 {
			label += " · " + snapshot.SourceDisplay(entry.Sources[entry.DefaultSourceID])
		}
		add(entry.DefaultSourceID, label)
	}
}
