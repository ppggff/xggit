package compare

import (
	"fmt"

	"xggit/internal/gitread"
	"xggit/internal/graph"
)

// Rows is the list that a comparison shows in place of the history. It is the
// same for drawing, searching and moving the cursor.
type Rows struct {
	Layout  graph.Layout
	Shared  map[string]bool // commits of both sides
	Key     string          // changes with the rows
	Mode    string          // what the list is of
	Fixed   bool
	Partial bool // the commits between the two are not all there
}

// Listed finds a commit in the history of the page and tells its place there.
type Listed func(oid string) (int, *gitread.Commit)

// Rows needs a page with a Table. Base is the version of the history.
func (p Page) Rows(base string, listed Listed) Rows {
	pair, commits, _ := p.Compared()
	s := p.State
	out := Rows{Fixed: p.Fixed, Mode: "endpoints"}
	if out.Fixed && s.open {
		status := p.Observe()
		together := status.ShowCommon && !status.FilterFile
		out.Partial = status.Status != "ready" || status.Limited
		out.Mode = "difference:" + status.Path
		if together {
			out.Mode += ":shared"
		}
		out.Key = fmt.Sprintf("%s:%s:%s:%s:%t:%t:%p", out.Mode, status.Status, pair.Old, pair.New, s.shared, status.FilterFile, s.timeline)
		out.Layout = graph.Layout{Lanes: 1}
		if status.Status == "ready" {
			out.Layout = s.timeline.exclusive
			if together {
				out.Layout, out.Shared = s.timeline.common, s.timeline.shared
			}
		}
		return out
	}
	// A dormant page first lists commits that only have an ID. The key changes
	// when either is read or its summary is completed.
	out.Key = fmt.Sprintf("endpoints:%s:%s:%s:%t:%t:%t:%t", base, pair.Old, pair.New,
		commits[0].OID != "", commits[0].SummaryOnly, commits[1].OID != "", commits[1].SummaryOnly)
	ids := [2]string{pair.Old, pair.New}
	for i := range commits {
		if commits[i].OID == "" {
			commits[i].OID = ids[i]
		}
	}
	rows := make([]gitread.Commit, 0, 2)
	if !out.Fixed {
		// The two keep the order they have in the history.
		old, oldCommit := listed(ids[0])
		next, nextCommit := listed(ids[1])
		switch {
		case oldCommit == nil || nextCommit == nil || old == next:
		case old < next:
			rows = append(rows, *oldCommit, *nextCommit)
		default:
			rows = append(rows, *nextCommit, *oldCommit)
		}
	}
	if len(rows) == 0 {
		rows = append(rows, commits[1])
		if ids[0] != ids[1] {
			rows = append(rows, commits[0])
		}
	}
	out.Layout = graph.Build(rows, nil)
	return out
}

// Find returns a commit of these rows.
func (r Rows) Find(oid string) gitread.Commit {
	if oid != "" {
		for _, row := range r.Layout.Rows {
			if row.Commit.OID == oid {
				return *row.Commit
			}
		}
	}
	return gitread.Commit{}
}
