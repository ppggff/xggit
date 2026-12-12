// Package graph lays out the visible commit DAG without changing ancestry.
package graph

import (
	"slices"

	"xggit/internal/gitread"
)

type Edge struct {
	From, To       int
	Start, End     float32
	Key            string
	Source, Target string
}

// A child-to-parent path can pass through thousands of rows. Store its
// identity and initial destination once. Passing rows need only a pointer.
type edgePath struct {
	key, source, target string
	firstTo             int
}

type Row struct {
	ColorKey string
	Commit   *gitread.Commit // Read-only for the life of this layout.
	Lane     int
	incoming []*edgePath // Unchanged passing lanes. The node's own lane is a placeholder.
	ending   *edgePath
	outgoing []edgePath
	shift    int
	Boundary bool
	Hidden   int
}

// Edges are immutable once Build publishes a row. Readers can share its
// geometry across snapshots and only receive individual edges by value.
func (r Row) Edge(i int) Edge {
	if i >= len(r.incoming) {
		path := &r.outgoing[i-len(r.incoming)]
		return Edge{From: r.Lane, To: path.firstTo, Start: .5, End: 1, Key: path.key, Source: path.source, Target: path.target}
	}
	path := r.incoming[i]
	to, end := i, float32(1)
	if i == r.Lane {
		path, end = r.ending, .5
	} else if i > r.Lane {
		// Removing the node and inserting its new parents moves every
		// lane to its right by the same amount. Lanes to its left stay put.
		to += r.shift
	}
	return Edge{From: i, To: to, End: end, Key: path.key, Source: path.source, Target: path.target}
}

func (r Row) EdgeCount() int { return len(r.incoming) + len(r.outgoing) }

// Charge shared lanes in full for the existing window cache budget.
func (r Row) EdgeCapacity() int { return cap(r.incoming) + cap(r.outgoing) }

type Layout struct {
	Rows  []Row
	Lanes int
}

// Foldable returns a closed side subgraph. Unknown boundaries, octopus merges
// and edges entering it from another visible commit make it non-foldable.
func Foldable(cs []gitread.Commit, id string) map[string]bool {
	return NewFoldIndex(cs).Foldable(id)
}

// Build snapshots the commit records of a caller-owned slice. Parent lists
// are read-only, as in the input.
func Build(cs []gitread.Commit, folds map[string]bool) Layout {
	return BuildPublished(slices.Clone(cs), folds)
}

// BuildPublished shares the immutable commit window already retained by the
// page. A new traversal replaces the window and its layout as a unit.
func BuildPublished(cs []gitread.Commit, folds map[string]bool) Layout {
	hidden := map[string]bool{}
	counts := map[string]int{}
	if len(folds) > 0 {
		foldIndex := NewFoldIndex(cs)
		for _, c := range cs {
			if folds[c.OID] {
				for k := range foldIndex.Foldable(c.OID) {
					hidden[k] = true
					counts[c.OID]++
				}
			}
		}
	}

	// Resolve Git identities at the boundary. Passing lanes use integer slots
	// for the rest of the layout, including their color and first child.
	visible := make(map[string]int, len(cs)-len(hidden))
	for i := range cs {
		if !hidden[cs[i].OID] {
			visible[cs[i].OID] = i
		}
	}
	type vertex struct {
		color  string
		path   *edgePath
		column int // one-based, zero when absent from the frontier
	}
	vertices := make([]vertex, len(cs))
	var lanes, scratch, parentIDs []int
	var paths []edgePath
	out := Layout{Lanes: 1}
	if len(cs) > 0 {
		out.Rows = make([]Row, 0, len(cs)-len(hidden))
	}
	for i := range cs {
		c := &cs[i]
		id, visibleRow := visible[c.OID]
		if !visibleRow {
			continue
		}
		node := &vertices[id]
		pos := node.column - 1
		exists := pos >= 0
		if !exists {
			pos = len(lanes)
			lanes = append(lanes, id)
		}
		if node.color == "" {
			node.color = c.OID
		}
		row := Row{Boundary: c.Shallow, ColorKey: node.color, Commit: c, Lane: pos, Hidden: counts[c.OID]}
		before := lanes
		after := append(scratch[:0], lanes[:pos]...)
		after = append(after, lanes[pos+1:]...)
		node.column = 0
		parents := c.Parents
		if row.Hidden > 0 {
			parents = parents[:1]
		}
		parentIDs = parentIDs[:0]
		insertion := pos
		for pi, oid := range parents {
			parentID, ok := visible[oid]
			if !ok {
				row.Boundary = true
				continue
			}
			parentIDs = append(parentIDs, parentID)
			parent := &vertices[parentID]
			if parent.color == "" {
				parent.color = oid
				if pi == 0 {
					parent.color = row.ColorKey
				}
			}
			if parent.column == 0 {
				i := min(insertion, len(after))
				after = append(after, 0)
				copy(after[i+1:], after[i:])
				after[i] = parentID
				parent.column = i + 1
				insertion++
			}
		}
		for i, k := range after {
			vertices[k].column = i + 1
		}
		// A new tip sits just beyond the previous frontier and has no
		// incoming segment. The remaining lanes retain their original order.
		width := len(before)
		if !exists {
			width--
		}
		row.shift = len(after) - len(before)
		// Each step splices only the node's lane. With the same incoming
		// width and node position as the previous row, every other path
		// is unchanged, even if this node branches or joins another lane.
		if n := len(out.Rows); n > 0 && out.Rows[n-1].Lane == pos && len(out.Rows[n-1].incoming) == width {
			row.incoming = out.Rows[n-1].incoming
		} else {
			row.incoming = make([]*edgePath, width)
			for i, k := range before[:width] {
				if i != pos {
					row.incoming[i] = vertices[k].path
				}
			}
		}
		row.ending = node.path
		node.path = nil
		// Give each row a disjoint range of a small block. A path can
		// outlive its row when another lane still refers to it.
		if n := len(parentIDs); n > 0 {
			if len(paths) < n {
				paths = make([]edgePath, max(n, min(256, len(cs))))
			}
			row.outgoing, paths = paths[:n:n], paths[n:]
		}
		for i, k := range parentIDs {
			v := &vertices[k]
			path := &row.outgoing[i]
			*path = edgePath{v.color, c.OID, cs[k].OID, v.column - 1}
			// A later child may join this lane without replacing the first
			// child's identity on subsequent passing segments.
			if v.path == nil {
				v.path = path
			}
		}
		out.Lanes = max(out.Lanes, max(len(before), len(after)))
		out.Rows = append(out.Rows, row)
		lanes, scratch = after, before
	}
	return out
}
