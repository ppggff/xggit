package app

import (
	"maps"
	"slices"
	"sort"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/collaborationui"
)

// Session-owned, detached published values. Never used by commands or writes.
// Replaced on Store identity or repository content generation changes.
type collaborationProjection struct {
	store       *collaboration.Store
	space       string
	generation  uint64
	state       collaboration.State
	entries     []collaboration.Entry
	anchorKey   string
	search      *collaboration.EntrySearch
	builds      uint64
	discussions *collaborationDiscussionIndex
}

func (a *App) collaborationViewState(s *session) (collaboration.State, *collaborationProjection) {
	space := a.collaborationSpace(s)
	c := s.collaborationProjection
	if c == nil || c.store != a.collaboration.store || c.space != space {
		c = &collaborationProjection{store: a.collaboration.store, space: space}
		s.collaborationProjection = c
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
	for id, d := range a.collaboration.pending {
		if d.Space == space {
			state.Drafts[id] = d
		}
	}
	return state, c
}

func (c *collaborationProjection) listEntries() []collaboration.Entry {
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

type collaborationListKey struct {
	generation                                          uint64
	query, filter, tag, selected, thread, branch, index string
	ready                                               bool
	notice                                              string
	expanded                                            bool
}
type collaborationListCache struct {
	projection *collaborationProjection
	key        collaborationListKey
	model      collaborationui.Model
	builds     uint64
}

// Copy mutable collections at the UI boundary, never lend the cached model to UI.
func copyCollaborationList(dst *collaborationui.Model, src collaborationui.Model) {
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

type collaborationRowsCache struct {
	projection         *collaborationProjection
	generation         uint64
	query, filter, tag string
	entries            []collaboration.Entry
	builds             uint64
}

func (c *collaborationRowsCache) rows(projection *collaborationProjection, query, filter, tag string) []collaboration.Entry {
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
