package history

import (
	"sort"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

// Observation belongs to one mounted page. It caches derived keys, not
// live page or job handles. The frame owns the sorted IDs. On a cache hit
// the same frame slice is returned. A changed set always gets a fresh one.
type Observation struct {
	query                           gitread.Query
	queryKey, menuKey, selectionKey string
	selectionRevision               uint64
	selectionCount                  int
}

func (o *Observation) observeQuery(s State) {
	if o.queryKey == "" || !s.QueryMatches(o.query) {
		o.query = s.Query()
		o.queryKey = cmdkernel.Key(o.query)
		o.menuKey = ""
	}
}

// Menu identity excludes the loaded window, but not the input query.
func (s State) NavigationQueryToken(o *Observation) string {
	o.observeQuery(s)
	if o.menuKey == "" {
		q := o.query
		q.Skip, q.Limit = 0, 0
		o.menuKey = cmdkernel.Key(q)
	}
	return o.menuKey
}

func (s State) SelectedIDs(o *Observation, previous []string) []string {
	selection := s.Selected()
	if o.selectionRevision == selection.Revision() && o.selectionCount == selection.Len() {
		return previous
	}
	var out []string
	if selection.Len() != 0 {
		out = make([]string, 0, selection.Len())
		for id := range selection.All() {
			out = append(out, id)
		}
		sort.Strings(out)
	}
	o.selectionRevision, o.selectionCount = selection.Revision(), selection.Len()
	o.selectionKey = ""
	return out
}
func (s State) Fingerprints(o *Observation, previous []string) ([]string, string, string) {
	o.observeQuery(s)
	ids := s.SelectedIDs(o, previous)
	if o.selectionKey == "" {
		o.selectionKey = cmdkernel.Key(ids)
	}
	return ids, o.queryKey, o.selectionKey
}
