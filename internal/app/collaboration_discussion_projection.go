package app

import (
	"xggit/internal/collaboration"
)

// Owned by the published repository projection, never by an editor or command.
// Summary lookup does not build comment bodies; expanded content is lazy.
type collaborationDiscussionIndex struct {
	threads  []collaboration.Thread
	anchors  map[collaboration.Anchor][]collaboration.Thread
	comments map[string][]string
}

func collaborationAnchorIndexKey(a collaboration.Anchor) (collaboration.Anchor, bool) {
	k := collaboration.Anchor{Kind: a.Kind}
	switch a.Kind {
	case "commit":
		k.OID = a.OID
	case "comparison":
		k.Old, k.New = a.Old, a.New
	case "working":
		k.OID, k.Source, k.Snapshot = a.OID, a.Source, a.Snapshot
		k.Worktree = a.Worktree
	case "line":
		k.Path, k.Side, k.Line, k.EndLine, k.Old, k.New, k.Context, k.Snapshot = a.Path, a.Side, a.Line, a.EndLine, a.Old, a.New, a.Context, a.Snapshot
		k.Worktree, k.Source = a.Worktree, a.Source
	case "todo":
		k.Todo = a.Todo
	case "repo":
	default:
		return collaboration.Anchor{}, false
	}
	return k, true
}

func (c *collaborationProjection) discussionIndex() *collaborationDiscussionIndex {
	if c.discussions != nil {
		return c.discussions
	}
	d := &collaborationDiscussionIndex{anchors: map[collaboration.Anchor][]collaboration.Thread{}}
	missing := map[string]collaboration.Comment{}
	for _, th := range c.state.Threads {
		if th.Root == "" {
			missing[th.ID] = collaboration.Comment{}
		}
	}
	if len(missing) > 0 {
		for _, co := range c.state.Comments {
			root, ok := missing[co.Thread]
			if ok && co.Parent == "" && (root.ID == "" || co.Created < root.Created || co.Created == root.Created && co.ID < root.ID) {
				missing[co.Thread] = co
			}
		}
	}
	for _, th := range c.state.Threads {
		if th.Root == "" {
			th.Root = missing[th.ID].ID
		}
		d.threads = append(d.threads, th)
		if k, ok := collaborationAnchorIndexKey(th.Anchor); ok {
			d.anchors[k] = append(d.anchors[k], th)
		}
	}
	c.discussions = d
	return d
}
func (c *collaborationProjection) appendDiscussionComments(dst []collaboration.Comment, th collaboration.Thread) []collaboration.Comment {
	d := c.discussionIndex()
	if d.comments == nil {
		d.comments = map[string][]string{}
		for key, co := range c.state.Comments {
			d.comments[co.Thread] = append(d.comments[co.Thread], key)
		}
	}
	for _, key := range d.comments[th.ID] {
		co := c.state.Comments[key]
		if co.Parent == "" && co.ID != th.Root {
			co.Parent = th.Root
		}
		co.History = nil
		dst = append(dst, co)
	}
	return dst
}
