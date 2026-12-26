package app

import (
	"iter"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/feature"
	"xggit/internal/feature/discussion"
	"xggit/internal/pagekind"
)

// Cross-feature coordination. Bind each invocation to the live repository,
// its editor and displayed contents, or to the catalog alone.
type discussionHost struct {
	featureHost
	owner *session
	page  *page
}

func (h *discussionHost) Resources() discussion.Environment {
	a := h.a
	c := &a.collaboration
	return discussion.Environment{Store: c.store, Catalog: a.catalog.Store(), Failure: c.err, Destination: a.managementDestination(), Actor: c.actor, StatusAllowed: c.statusAllowed, CLIPublication: c.cliPublication, CLISourceRef: c.cliSourceRef, CLICompositeKey: c.cliCompositeKey, Local: c.local}
}
func (h *discussionHost) Page(command string, r collaboration.Request) (discussion.Page, error) {
	s, p, err := h.a.collaborationOwner(r.Repository, r.Page)
	if err != nil {
		return discussion.Page{}, err
	}
	h.owner, h.page = s, p
	space := h.a.collaborationSpace(s)
	var mark *collaboration.TodoItem
	if r.MarkNumber != 0 && space != "" {
		r.Repository = space
		item, err := h.a.resolveNativeMarkSave(s, p, command, r)
		if err != nil {
			return discussion.Page{}, err
		}
		mark = &item
	}
	return discussion.Page{ID: p.id, Space: space, Mark: mark, Location: p.repo.Location(), Kind: p.kind, Notes: p.notes, Content: discussionContent(p), Refs: s.refs, Commits: p.timeline.All(), Commit: p.commit.OID, FindSerial: h.a.todoFindSerial}, nil
}
func (h *discussionHost) Editors(space string) iter.Seq[discussion.Editor] {
	return func(yield func(discussion.Editor) bool) {
		a := h.a
		for _, s := range a.sessions.All() {
			if a.collaborationSpace(s) != space {
				continue
			}
			for _, p := range s.pages.All() {
				editor := discussion.Editor{Page: p.id, Editing: p.notes.Editing(), SameSource: s == h.owner, Target: p == h.page, Active: a.current() == s && s.current() == p}
				if editor.Active {
					if input, ok := a.captureCollaborationInput(s, p); ok {
						editor.Input = &discussion.Input{Request: input.Request, Editing: input.Editing, BeforeBody: input.BeforeBody, BeforeTitle: input.BeforeTitle, Composing: input.Composing, Queued: input.Queued}
					}
				}
				if !yield(editor) {
					return
				}
			}
		}
	}
}
func (h *discussionHost) Lookup(id string, r collaboration.Request) discussion.Observation {
	a := h.a
	owner, _, err := a.collaborationOwner(r.Repository, r.Page)
	if err != nil || a.collaboration.store == nil {
		return discussion.Observation{}
	}
	out := discussion.Observation{Ready: true, Space: a.collaborationSpace(owner), External: a.collaboration.actor != nil}
	if id == "todo.get" || id == "thread.get" {
		out.State = a.collaboration.store.ObjectContext(out.Space, id, r.Target)
	} else {
		out.State = a.collaboration.store.NumberedSnapshot()
	}
	return out
}
func (h *discussionHost) FindHits(v discussion.List) discussion.Matches {
	projection, indexKey := h.a.todoFindProjection(h.owner, h.page, v)
	rows, _ := h.page.todoListRows(projection, v, indexKey)
	return h.page.todoFindResults(projection, rows, v, indexKey)
}
func (h *discussionHost) Panel(target string) discussion.PanelReading {
	a, s, p := h.a, h.owner, h.page
	reading := discussion.PanelReading{Line: a.displayedLineDiscussion(s, p, target), Anchor: a.displayedCollaborationAnchor(s, p)}
	if p.kind == pagekind.Working {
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
		args := cmdexec.Args{Repository: plan.Repository, Page: plan.Page, Target: plan.Target, Mode: plan.Mode, Source: plan.Source, Revision: plan.Revision}
		v, err := h.a.resolveReadLifecycle(plan.Command, args)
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
