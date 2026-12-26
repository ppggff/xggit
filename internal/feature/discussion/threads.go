package discussion

import (
	"xggit/internal/workingcommentread"

	"xggit/internal/collaboration"
)

// Owned by the published repository projection, never by an editor or command.
// Summary lookup does not build comment bodies; expanded content is lazy.
type threadIndex struct {
	threads  []collaboration.Thread
	anchors  map[collaboration.Anchor][]collaboration.Thread
	comments map[string][]string
}

func AnchorKey(a collaboration.Anchor) (collaboration.Anchor, bool) {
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

func (c *Projection) discussionIndex() *threadIndex {
	if c.discussions != nil {
		return c.discussions
	}
	d := &threadIndex{anchors: map[collaboration.Anchor][]collaboration.Thread{}}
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
		if k, ok := AnchorKey(th.Anchor); ok {
			d.anchors[k] = append(d.anchors[k], th)
		}
	}
	c.discussions = d
	return d
}
func (c *Projection) appendDiscussionComments(dst []collaboration.Comment, th collaboration.Thread) []collaboration.Comment {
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

func (c *Projection) HasCommentsIndex() bool {
	return c.discussions != nil && c.discussions.comments != nil
}
func (c *Projection) IndexedComments(thread string) int {
	if !c.HasCommentsIndex() {
		return 0
	}
	return len(c.discussions.comments[thread])
}

// CurrentLine scans just the threads attached to this line. A missing
// location and an unverified location remain distinguishable to the viewer.
func (c *Projection) CurrentLine(anchor collaboration.Anchor, rows map[string]workingcommentread.Location) workingcommentread.Location {
	var v workingcommentread.Location
	k, _ := AnchorKey(anchor)
	for _, th := range c.discussionIndex().anchors[k] {
		v = rows[th.ID]
		if v.Status == "current" {
			break
		}
	}
	return v
}
