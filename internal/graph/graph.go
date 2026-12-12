// Package graph lays out the visible commit DAG without changing ancestry.
package graph

import "xggit/internal/gitread"

type Edge struct {
	From, To       int
	Start, End     float32
	Key            string
	Source, Target string
}

// A child-to-parent path can pass through thousands of rows. Its immutable
// identity is shared, while each segment stores only its destination lane.
type edgePath struct {
	key, source, target string
}

type segment struct {
	path *edgePath
	to   int
}

type Row struct {
	ColorKey string
	Commit   gitread.Commit
	Lane     int
	edges    []segment
	incoming int
	Boundary bool
	Hidden   int
}

// Edges are immutable once Build publishes a row. Readers can share its
// geometry across snapshots and only receive individual edges by value.
func (r Row) Edge(i int) Edge {
	s := r.edges[i]
	e := Edge{From: i, To: s.to, End: 1, Key: s.path.key, Source: s.path.source, Target: s.path.target}
	// Incoming lanes are dense and in column order. Only the node's lane
	// ends at mid-row. Outgoing paths follow and all start at the node.
	if i >= r.incoming {
		e.From, e.Start = r.Lane, .5
	} else if i == r.Lane {
		e.End = .5
	}
	return e
}
func (r Row) EdgeCount() int    { return len(r.edges) }
func (r Row) EdgeCapacity() int { return cap(r.edges) }

type Layout struct {
	Rows  []Row
	Lanes int
}

// Foldable returns a closed side subgraph. Unknown boundaries, octopus merges
// and edges entering it from another visible commit make it non-foldable.
func Foldable(cs []gitread.Commit, id string) map[string]bool {
	return NewFoldIndex(cs).Foldable(id)
}

func Build(cs []gitread.Commit, folds map[string]bool) Layout {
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
	for _, c := range cs {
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
		row.incoming = len(before)
		if !exists {
			row.incoming--
		}
		row.edges = make([]segment, 0, row.incoming+len(parentIDs))
		for i, k := range before[:row.incoming] {
			v := &vertices[k]
			to := v.column - 1
			if k == id {
				to = i
			}
			row.edges = append(row.edges, segment{v.path, to})
		}
		node.path = nil
		for _, k := range parentIDs {
			v := &vertices[k]
			// Allocate stable identities in small blocks. No row keeps the
			// whole input or the transient vertex table alive.
			if len(paths) == 0 {
				paths = make([]edgePath, min(256, len(cs)))
			}
			path := &paths[0]
			paths = paths[1:]
			*path = edgePath{v.color, c.OID, cs[k].OID}
			row.edges = append(row.edges, segment{path, v.column - 1})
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
