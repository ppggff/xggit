package collaboration

import (
	"maps"
	"reflect"
	"slices"
)

// Clone preserves nil collections and detaches every mutable collection. Strings
// and the remaining scalar records are immutable values, including large patches.
func Clone(s State) State {
	v := s
	v.Todos = maps.Clone(s.Todos)
	for id, t := range v.Todos {
		t.ThreadIDs = slices.Clone(t.ThreadIDs)
		t.Items = slices.Clone(t.Items)
		v.Todos[id] = t
	}
	v.Threads = maps.Clone(s.Threads)
	for id, t := range v.Threads {
		t.TodoIDs = slices.Clone(t.TodoIDs)
		v.Threads[id] = t
	}
	v.Comments = maps.Clone(s.Comments)
	for id, c := range v.Comments {
		c.History = slices.Clone(c.History)
		v.Comments[id] = c
	}
	v.Drafts = maps.Clone(s.Drafts)
	v.Grants = maps.Clone(s.Grants)
	v.Authors = maps.Clone(s.Authors)
	v.Receipts = maps.Clone(s.Receipts)
	return v
}

// Context returns detached records for admission checks, never a write candidate.
// Include the owning thread of a comment so callers can check repository identity.
func (s *Store) Context(ids, drafts []string) State {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := NewState()
	v.Revision = s.state.Revision
	for _, id := range ids {
		if t, ok := s.state.Todos[id]; ok {
			t.ThreadIDs = slices.Clone(t.ThreadIDs)
			t.Items = slices.Clone(t.Items)
			v.Todos[id] = t
		}
		if t, ok := s.state.Threads[id]; ok {
			t.TodoIDs = slices.Clone(t.TodoIDs)
			v.Threads[id] = t
		}
		if c, ok := s.state.Comments[id]; ok {
			c.History = slices.Clone(c.History)
			v.Comments[id] = c
			if t, ok := s.state.Threads[c.Thread]; ok {
				t.TodoIDs = slices.Clone(t.TodoIDs)
				v.Threads[c.Thread] = t
			}
		}
	}
	for _, id := range drafts {
		if d, ok := s.state.Drafts[id]; ok {
			v.Drafts[id] = d
		}
	}
	return v
}

// Prepare prepares a detached candidate directly from the protected current
// version. It never executes a command, calls the UI or persists the candidate.
// The boolean preserves the existing exact no-change comparison semantics.
func (s *Store) Prepare(expected uint64, command string, r Request, actor Actor, allowed bool) (State, Result, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || expected != s.state.Revision {
		return State{}, Result{}, false, ErrConflict
	}
	next, result, err := Prepare(s.state, command, r, actor, allowed)
	if err != nil {
		return State{}, Result{}, false, err
	}
	return next, result, !reflect.DeepEqual(s.state, next), nil
}

// Authenticate checks the current grants while locked; no cached authorization
// or user drafts are copied into the external request path.
func (s *Store) Authenticate(space, token string) (Actor, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return Actor{}, false, ErrConflict
	}
	return s.state.Authenticate(space, token)
}

// ObjectContext returns only the requested object and, for a thread, its
// comments. Pagination and redaction remain with the existing query formatter.
func (s *Store) ObjectContext(space, kind, target string) State {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := NewState()
	v.Revision = s.state.Revision
	if kind == "todo.get" {
		if t, ok := s.state.Todos[target]; ok && t.Space == space {
			v.Todos[target] = s.numberedTodo(target, t)
		}
		return v
	}
	if kind == "thread.get" {
		if th, ok := s.state.Threads[target]; ok && th.Space == space {
			th.PublicNumber = s.publicNumber("thread", target)
			th.TodoIDs = slices.Clone(th.TodoIDs)
			v.Threads[target] = th
			for id, c := range s.state.Comments {
				if c.Thread == th.ID {
					c.PublicNumber = s.publicNumber("comment", id)
					c.History = slices.Clone(c.History)
					v.Comments[id] = c
				}
			}
		}
	}
	return v
}
