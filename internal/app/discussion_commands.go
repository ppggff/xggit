package app

// Cross-feature coordination. Bind each invocation to the live repository, its editor and
// displayed contents, or to the catalog alone.

import (
	"iter"

	"xggit/internal/collaboration"
	"xggit/internal/feature"
	"xggit/internal/feature/discussion"
	"xggit/internal/pagekind"
)

func discussionCommandHost(t availabilityContext) discussion.Host {
	h := &discussionHost{featureHost: featureHost{t.App}}
	if t.capture != nil && t.capture.caller != nil {
		h.caller = *t.capture.caller
	}
	if h.caller.Actor == nil {
		h.caller.IntentID = t.intentID
	}
	return h
}

type discussionHost struct {
	caller discussion.Caller
	featureHost
	owner *session
	page  *page
}

func (h *discussionHost) Resources() discussion.Environment {
	a := h.a
	c := &a.collaboration
	return discussion.Environment{Store: c.store, Catalog: a.catalog.Store(), Failure: c.err, Destination: a.managementDestination(), Caller: h.caller, Local: c.local}
}
func (h *discussionHost) Page(command string, r collaboration.Request) (discussion.Page, error) {
	s, p, err := h.a.collaborationOwner(r.Repository, r.Page)
	if err != nil {
		return discussion.Page{}, err
	}
	h.owner, h.page = s, p
	space := h.a.collaborationSpace(s)
	mark, err := discussion.ResolveMark(space, r, func(r collaboration.Request) (collaboration.TodoItem, error) {
		return h.a.resolveNativeMarkSave(s, p, command, r)
	})
	if err != nil {
		return discussion.Page{}, err
	}
	return discussion.Page{ID: p.ID(), Space: space, Mark: mark, Location: p.repo.Location(), Kind: p.Kind(), Notes: p.notes, Content: discussionContent(p), Refs: s.refs, Commits: p.timeline.All(), Commit: p.CommitID(), FindSerial: h.a.todoFindSerial}, nil
}
func (h *discussionHost) Editors(space string) iter.Seq[discussion.Editor] {
	return h.a.discussionWorkspaces().Editors(space, h.owner, h.page, h.a.foregroundPage, func(p *page) string { return p.notes.Editing() }, func(s *session, p *page) *discussion.Input {
		input, ok := h.a.captureCollaborationInput(s, p)
		if !ok {
			return nil
		}
		return &discussion.Input{Request: input.Request, Editing: input.Editing, BeforeBody: input.BeforeBody, BeforeTitle: input.BeforeTitle, Composing: input.Composing, Queued: input.Queued}
	})
}
func (h *discussionHost) Lookup(id string, r collaboration.Request) discussion.Observation {
	a := h.a
	owner, _, err := a.collaborationOwner(r.Repository, r.Page)
	if err != nil || a.collaboration.store == nil {
		return discussion.Observation{}
	}
	return discussion.Observe(a.collaboration.store, a.collaborationSpace(owner), h.caller.Actor != nil, id, r.Target)
}
func (h *discussionHost) FindHits(v discussion.List) discussion.Matches {
	projection, indexKey := h.a.todoFindProjection(h.owner, h.page, v)
	p := h.page
	_, hits := p.todoFindCache.FindRows(projection, &p.collaborationRows, v, p.collaborationIndex, indexKey)
	return hits
}
func (h *discussionHost) Panel(target string) discussion.PanelReading {
	a, s, p := h.a, h.owner, h.page
	reading := discussion.PanelReading{Line: a.displayedLineDiscussion(s, p, target), Anchor: a.displayedCollaborationAnchor(s, p)}
	if p.Kind() == pagekind.Working {
		reading.Status = a.workingCommentRow(s, p, target).Status
	}
	return reading
}
func (h *discussionHost) Handoff(active bool) error {
	p := h.page
	if active {
		p = h.owner.current()
	}
	return h.a.handoffCollaborationInput(h.owner, p)
}
func (h *discussionHost) Coordinate(plan discussion.Plan) (feature.Intent[discussion.Host], error) {
	if plan.Change == nil {
		v, err := h.a.prepareDiscussionRead(plan)
		if err != nil {
			return nil, err
		}
		return coordinateRead[discussion.Host](h.a, v), nil
	}
	return h.bind(plan.Change), nil
}
func (h *discussionHost) bind(change *discussion.Change) feature.Intent[discussion.Host] {
	v := &collaborationIntent{change: change, owner: h.owner, page: h.page}
	return coordinateDiscussion[discussion.Host](h.a, v)
}

// Only the discussion adapter passes page caches to the projection.
func (p *page) todoPosition(projection *collaborationProjection, indexKey, current string) discussion.FindPosition {
	return p.todoFindCache.Position(projection, &p.collaborationRows, p.todoListValue(), p.collaborationIndex, indexKey, current)
}
