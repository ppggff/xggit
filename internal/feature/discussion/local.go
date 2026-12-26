package discussion

import (
	"iter"
	"maps"

	"xggit/internal/collaboration"
)

// Local contains the application's unsaved drafts and the one client
// secret still visible to its creator. Neither belongs to a page checkpoint.
type Local struct {
	pending        map[string]collaboration.Draft
	secret, client string
}

func (s Local) Pending(id string) (collaboration.Draft, bool)  { d, ok := s.pending[id]; return d, ok }
func (s Local) Count() int                                     { return len(s.pending) }
func (s Local) Drafts() iter.Seq2[string, collaboration.Draft] { return maps.All(s.pending) }
func (s Local) WithPending(d collaboration.Draft) Local {
	s.pending = maps.Clone(s.pending)
	if s.pending == nil {
		s.pending = map[string]collaboration.Draft{}
	}
	s.pending[d.ID] = d
	return s
}
func (s Local) WithoutPending(id string) Local {
	if _, ok := s.pending[id]; ok {
		s.pending = maps.Clone(s.pending)
		delete(s.pending, id)
	}
	return s
}
func (s Local) Secret() string                     { return s.secret }
func (s Local) Client() string                     { return s.client }
func (s Local) Issued(client, secret string) Local { s.client, s.secret = client, secret; return s }
func (s Local) Revoked() Local                     { s.secret = ""; return s }

// Management selection and pending draft handoff are application state.
// The draft itself is still owned by the collaboration store or Local.
type Opening struct {
	Request string
	Draft   collaboration.Draft
}
type Management struct {
	client, space string
	explicit      bool
	pending       *Opening
}

func (m Management) Space() (string, bool)           { return m.space, m.explicit }
func (m Management) WithSpace(s string) Management   { m.space, m.explicit = s, true; return m }
func (m Management) Client() string                  { return m.client }
func (m Management) WithClient(id string) Management { m.client = id; return m }
func (m Management) VisibleClient(s collaboration.State) string {
	if g, ok := s.Grants[m.client]; ok && !g.Revoked {
		return g.ID
	}
	first := ""
	for id, g := range s.Grants {
		if !g.Revoked && (first == "" || id < first) {
			first = id
		}
	}
	return first
}
func (m Management) Opening() *Opening {
	if m.pending == nil {
		return nil
	}
	v := *m.pending
	return &v
}
func (m Management) Waiting(request string, d collaboration.Draft) Management {
	m.pending = &Opening{request, d}
	return m
}
func (m Management) Cleared() Management            { m.pending = nil; return m }
func (s Local) Draft(id string) collaboration.Draft { return s.pending[id] }
