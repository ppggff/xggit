// Package graph lays out the visible commit DAG without changing ancestry.
package graph

import "xggit/internal/gitread"

type Edge struct {
	From, To       int
	Start, End     float32
	Key            string
	Source, Target string
}
type Row struct {
	ColorKey string
	Commit   gitread.Commit
	Lane     int
	edges    []Edge
	Boundary bool
	Hidden   int
}

// Edges are immutable once Build publishes a row. Readers can share its
// geometry across snapshots and only receive individual edges by value.
func (r Row) Edge(i int) Edge   { return r.edges[i] }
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
		color, origin string
		column        int // one-based, zero when absent from the frontier
	}
	vertices := make([]vertex, len(cs))
	var lanes, scratch, parentIDs []int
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
		row.edges = make([]Edge, 0, len(after)+len(parentIDs))
		for i, k := range before {
			v := &vertices[k]
			if k == id {
				if exists {
					row.edges = append(row.edges, Edge{i, pos, 0, .5, v.color, v.origin, c.OID})
				}
				continue
			}
			row.edges = append(row.edges, Edge{i, v.column - 1, 0, 1, v.color, v.origin, cs[k].OID})
		}
		for _, k := range parentIDs {
			v := &vertices[k]
			row.edges = append(row.edges, Edge{pos, v.column - 1, .5, 1, v.color, c.OID, cs[k].OID})
			if v.origin == "" {
				v.origin = c.OID
			}
		}
		if len(row.edges) == 0 {
			row.edges = nil
		}
		out.Lanes = max(out.Lanes, max(len(before), len(after)))
		out.Rows = append(out.Rows, row)
		node.origin = ""
		lanes, scratch = after, before
	}
	return out
}
