package collaboration

import (
	"maps"
	"slices"
)

// View returns one atomic, detached UI read. Published maps are omitted on a
// generation hit; drafts and grants are always current. This is never a write
// candidate or an authorization source. Generations belong to this Store only.
func (s *Store) View(space string, previous uint64) (State, uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	generation := s.viewGenerations[space] + 1
	v := NewState()
	v.Revision = s.state.Revision
	if previous != generation {
		for id, t := range s.state.Todos {
			if t.Space == space {
				t = s.numberedTodo(id, t)
				t.Anchor.Patch = ""
				v.Todos[id] = t
			}
		}
		for id, t := range s.state.Threads {
			if t.Space == space {
				t.PublicNumber = s.publicNumber("thread", id)
				t.TodoIDs = slices.Clone(t.TodoIDs)
				t.Anchor.Patch = ""
				v.Threads[id] = t
			}
		}
		for id, c := range s.state.Comments {
			if _, ok := v.Threads[c.Thread]; ok {
				c.PublicNumber = s.publicNumber("comment", id)
				c.History = nil
				v.Comments[id] = c
			}
		}
	}
	for id, d := range s.state.Drafts {
		if d.Space == space {
			v.Drafts[id] = d
		}
	}
	for id, g := range s.state.Grants {
		if g.Space == space {
			v.Grants[id] = g
		}
	}
	return v, generation
}

// Management returns detached metadata and drafts without copying any
// published discussion bodies. Callers must project away stored credential hashes.
func (s *Store) Management() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := State{Revision: s.state.Revision}
	v.Drafts = maps.Clone(s.state.Drafts)
	v.Grants = maps.Clone(s.state.Grants)
	return v
}

// Compare the installed values, not command names or caller-supplied revisions.
// All fields count, including legacy edits that do not advance entity revisions.
// Called only after the atomic rename succeeds, under the Store lock.
func (s *Store) invalidateViews(next State) {
	changed := map[string]bool{}
	todoEqual := func(a, b Todo) bool {
		x, y := a.ThreadIDs, b.ThreadIDs
		a.ThreadIDs = nil
		b.ThreadIDs = nil
		return todoScalar(a) == todoScalar(b) && slices.Equal(x, y) && slices.Equal(a.Items, b.Items)
	}
	threadEqual := func(a, b Thread) bool {
		return a.ID == b.ID && a.Space == b.Space && a.Root == b.Root && a.Anchor == b.Anchor && a.Resolved == b.Resolved && a.Revision == b.Revision && a.Created == b.Created && slices.Equal(a.TodoIDs, b.TodoIDs)
	}
	commentEqual := func(a, b Comment) bool {
		return a.ID == b.ID && a.Thread == b.Thread && a.Body == b.Body && a.Parent == b.Parent && a.Actor == b.Actor && a.Revision == b.Revision && a.Created == b.Created && a.Updated == b.Updated && a.Retracted == b.Retracted && slices.Equal(a.History, b.History)
	}
	for id, a := range s.state.Todos {
		b, ok := next.Todos[id]
		if !ok || !todoEqual(a, b) {
			changed[a.Space] = true
			if ok {
				changed[b.Space] = true
			}
		}
	}
	for id, b := range next.Todos {
		if _, ok := s.state.Todos[id]; !ok {
			changed[b.Space] = true
		}
	}
	for id, a := range s.state.Threads {
		b, ok := next.Threads[id]
		if !ok || !threadEqual(a, b) {
			changed[a.Space] = true
			if ok {
				changed[b.Space] = true
			}
		}
	}
	for id, b := range next.Threads {
		if _, ok := s.state.Threads[id]; !ok {
			changed[b.Space] = true
		}
	}
	for id, a := range s.state.Comments {
		b, ok := next.Comments[id]
		if !ok || !commentEqual(a, b) {
			changed[s.state.Threads[a.Thread].Space] = true
			if ok {
				changed[next.Threads[b.Thread].Space] = true
			}
		}
	}
	for id, b := range next.Comments {
		if _, ok := s.state.Comments[id]; !ok {
			changed[next.Threads[b.Thread].Space] = true
		}
	}
	if s.viewGenerations == nil {
		s.viewGenerations = map[string]uint64{}
	}
	for space := range changed {
		s.viewGenerations[space]++
	}
}

type todoValue struct {
	ID, Space, Title, Body, Status string
	Type                           string
	Anchor                         Anchor
	Actor                          Actor
	Revision                       uint64
	Created, Updated               int64
	Archived                       bool
}

func todoScalar(t Todo) todoValue {
	return todoValue{t.ID, t.Space, t.Title, t.Body, t.Status, t.Type, t.Anchor, t.Actor, t.Revision, t.Created, t.Updated, t.Archived}
}
