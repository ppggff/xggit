package discussion

import (
	"iter"
	"maps"
	"slices"
	"sort"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/collaborationview"
)

// Session-owned, detached published values. Never used by commands or writes.
// Replaced on Store identity or repository content generation changes.
type Projection struct {
	store       *collaboration.Store
	space       string
	generation  uint64
	state       collaboration.State
	entries     []collaboration.Entry
	anchorKey   string
	search      *collaboration.EntrySearch
	builds      uint64
	discussions *threadIndex
}

// Published is a read-only view. Projectors may share its backing maps,
// but the application can only iterate scalar anchors or request a copy.
type Published struct{ state collaboration.State }

func (v Published) LineAnchors(space string) iter.Seq2[string, collaboration.Anchor] {
	return func(yield func(string, collaboration.Anchor) bool) {
		for _, th := range v.state.Threads {
			if th.Space == space && th.Anchor.Kind == "line" && !yield(th.ID, th.Anchor) {
				return
			}
		}
	}
}
func (v Published) WorkingAnchors(worktree string) map[string]collaboration.Anchor {
	anchors := map[string]collaboration.Anchor{}
	for id, th := range v.state.Threads {
		if Working(th.Anchor) && (th.Anchor.Worktree == "" || th.Anchor.Worktree == worktree) {
			anchors[id] = th.Anchor
		}
	}
	return anchors
}
func Current(c *Projection, store *collaboration.Store, space string, local Local) (Published, *Projection) {
	if c == nil || c.store != store || c.space != space {
		c = &Projection{store: store, space: space}

	}
	fresh, generation := c.store.View(space, c.generation)
	if c.generation != generation {
		c.state = fresh
		c.generation = generation
		c.state.Drafts = nil
		c.state.Grants = nil
		c.state.Receipts = nil
		c.entries = nil
		c.anchorKey = ""
		c.search = nil
		c.discussions = nil
		c.builds++
	}
	state := c.state
	state.Revision = fresh.Revision
	state.Drafts = fresh.Drafts
	state.Grants = fresh.Grants
	for id, d := range local.Drafts() {
		if d.Space == space {
			state.Drafts[id] = d
		}
	}
	return Published{state: state}, c
}

func (c *Projection) listEntries() []collaboration.Entry {
	if c.entries == nil {
		c.entries = collaboration.Entries(c.state, c.space)
		c.search = collaboration.NewEntrySearch(c.entries)
		oids := map[string]bool{}
		for _, e := range c.entries {
			if e.Anchor.OID != "" {
				oids[e.Anchor.OID] = true
			}
		}
		keys := make([]string, 0, len(oids))
		for oid := range oids {
			keys = append(keys, oid)
		}
		sort.Strings(keys)
		c.anchorKey = cmdkernel.Key(keys)
	}
	return c.entries
}

type listKey struct {
	generation                                          uint64
	query, filter, tag, selected, thread, branch, index string
	ready                                               bool
	notice                                              string
	expanded                                            bool
}
type ListCache struct {
	projection *Projection
	key        listKey
	model      collaborationview.Model
	builds     uint64
}

// Copy mutable collections at the UI boundary, never lend the cached model to UI.
func copyCollaborationList(dst *collaborationview.Model, src collaborationview.Model) {
	dst.Entries = slices.Clone(src.Entries)
	dst.Todos = slices.Clone(src.Todos)
	for i := range dst.Todos {
		dst.Todos[i].ThreadIDs = slices.Clone(dst.Todos[i].ThreadIDs)
	}
	dst.Threads = slices.Clone(src.Threads)
	for i := range dst.Threads {
		dst.Threads[i].TodoIDs = slices.Clone(dst.Threads[i].TodoIDs)
	}
	dst.Comments = slices.Clone(src.Comments)
	for i := range dst.Comments {
		dst.Comments[i].History = slices.Clone(dst.Comments[i].History)
	}
	dst.TodoTitles = maps.Clone(src.TodoTitles)
	dst.TodoReferences = slices.Clone(src.TodoReferences)
	dst.ReferenceChoices = slices.Clone(src.ReferenceChoices)
	if src.SelectedEntry != nil {
		v := *src.SelectedEntry
		dst.SelectedEntry = &v
	}
	if src.SelectedTodo != nil {
		v := *src.SelectedTodo
		v.ThreadIDs = slices.Clone(v.ThreadIDs)
		dst.SelectedTodo = &v
	}
	dst.NewTarget = src.NewTarget
	dst.FilterNotice = src.FilterNotice
}

type RowsCache struct {
	projection         *Projection
	generation         uint64
	query, filter, tag string
	entries            []collaboration.Entry
	builds             uint64
}

func (c *RowsCache) rows(projection *Projection, query, filter, tag string) []collaboration.Entry {
	if c.projection != projection || c.generation != projection.generation || c.query != query || c.filter != filter || c.tag != tag {
		c.entries = projection.search.Filter(query, filter, tag)
		c.projection = projection
		c.generation = projection.generation
		c.query = query
		c.filter = filter
		c.tag = tag
		c.builds++
	}
	return slices.Clone(c.entries)
}

func (c *Projection) Generation() uint64      { return c.generation }
func (c *Projection) Builds() uint64          { return c.builds }
func (c *Projection) HasEntries() bool        { return c.entries != nil }
func (c *Projection) HasPrivateRecords() bool { return c.state.Drafts != nil || c.state.Grants != nil }
func (c *Projection) IndexKey() string        { c.listEntries(); return c.anchorKey }
func (c ListCache) Builds() uint64            { return c.builds }
func (c RowsCache) Builds() uint64            { return c.builds }
func FromEntries(rows []collaboration.Entry) *Projection {
	return &Projection{entries: slices.Clone(rows), search: collaboration.NewEntrySearch(rows)}
}
