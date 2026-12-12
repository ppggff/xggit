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

// Only the visible rows need expanded edges. Keep a snapshot of the
// arriving paths every 32 rows and the lane changes between snapshots.
const checkpointRows = 32

type edgePath struct {
	source, target int // visible row numbers
	firstTo        int
}

type Row struct {
	ColorKey string
	Commit   *gitread.Commit // Read-only for the life of this layout.
	Lane     int
	Boundary bool
	Hidden   int
	incoming int // number of lanes before this row
	shift    int // parents inserted at Lane minus the removed node
	first    int // start of this row's outgoing paths
}

type Layout struct {
	Rows        []Row
	Lanes       int
	paths       []edgePath
	checkpoints [][]int // path indexes for the complete frontier at each checkpoint
	segments    int
	ordered     bool // all commits visible, unique, and before their loaded parents
}

func (l Layout) outgoing(i int) []edgePath {
	end := len(l.paths)
	if i+1 < len(l.Rows) {
		end = l.Rows[i+1].first
	}
	return l.paths[l.Rows[i].first:end]
}

// Walk one incoming lane backwards until we find its first child or the
// nearest checkpoint. Only the node's position changes the frontier: paths
// to its left stay in place, and paths on the right shift as a group.
func (l Layout) arriving(row, lane int) edgePath {
	start := row - row%checkpointRows
	for i := row - 1; i >= start; i-- {
		r := &l.Rows[i]
		if lane < r.Lane {
			continue
		}
		if lane > r.Lane+r.shift {
			lane -= r.shift
			continue
		}
		// This lane was inserted here. Parents already on the frontier
		// can appear anywhere in the outgoing list, so use their columns.
		for _, path := range l.outgoing(i) {
			if path.firstTo == lane {
				return path
			}
		}
		panic("graph: inserted lane has no outgoing path")
	}
	return l.paths[l.checkpoints[start/checkpointRows][lane]]
}

// Edges are derived from immutable rows without a shared mutable cursor.
func (l Layout) Edge(row, i int) Edge {
	r := &l.Rows[row]
	var path edgePath
	e := Edge{From: i, To: i, End: 1}
	if i >= r.incoming {
		path = l.paths[r.first+i-r.incoming]
		e.From, e.To, e.Start = r.Lane, path.firstTo, .5
	} else {
		path = l.arriving(row, i)
		if i == r.Lane {
			e.End = .5
		} else if i > r.Lane {
			e.To += r.shift
		}
	}
	e.Key = l.Rows[path.target].ColorKey
	e.Source = l.Rows[path.source].Commit.OID
	e.Target = l.Rows[path.target].Commit.OID
	return e
}

func (l Layout) EdgeCount(row int) int {
	return l.Rows[row].incoming + len(l.outgoing(row))
}

// ParentLink enumerates visible child-parent pairs once, in child row
// order. Passing lane segments do not introduce additional links.
func (l Layout) ParentLink(i int) (child, parent int, ok bool) {
	if i < 0 || i >= len(l.paths) {
		return 0, 0, false
	}
	return l.paths[i].source, l.paths[i].target, true
}

// OutgoingTarget skips passing paths when indexing visible parents.
func (l Layout) OutgoingTarget(row, edge int) (string, bool) {
	r := &l.Rows[row]
	if edge < r.incoming {
		return "", false
	}
	return l.Rows[l.paths[r.first+edge-r.incoming].target].Commit.OID, true
}

// Keep charging the full expanded segment count to the branch cache.
func (l Layout) EdgeCapacity() int { return l.segments }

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

	out := Layout{Lanes: 1}
	if len(cs) == 0 {
		return out
	}
	out.Rows = make([]Row, 0, len(cs)-len(hidden))
	parentCount := 0
	for i := range cs {
		c := &cs[i]
		if !hidden[c.OID] {
			parentCount += len(c.Parents)
			out.Rows = append(out.Rows, Row{Commit: c, Boundary: c.Shallow, Hidden: counts[c.OID]})
		}
	}

	index := IndexRows(out.Rows)
	out.ordered = len(hidden) == 0 && index.unique == len(cs)
	out.paths = make([]edgePath, 0, parentCount)
	out.checkpoints = make([][]int, 0, (len(out.Rows)+checkpointRows-1)/checkpointRows)
	type vertex struct {
		color  string
		path   int // one-based first child path, zero when unknown
		column int // one-based, zero when absent from the frontier
	}
	vertices := make([]vertex, len(out.Rows))
	var lanes, scratch, parentIDs []int
	for i, row := range out.Rows {
		c := row.Commit
		id := i
		if index.unique != len(out.Rows) {
			id, _ = index.Lookup(c.OID)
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
		row.ColorKey, row.Lane = node.color, pos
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
			parentID, ok := index.Lookup(oid)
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
		row.incoming, row.first, row.shift = width, len(out.paths), len(after)-len(before)
		out.segments += width + len(parentIDs)
		if i%checkpointRows == 0 {
			checkpoint := make([]int, width)
			for j, k := range before[:width] {
				checkpoint[j] = vertices[k].path - 1
			}
			out.checkpoints = append(out.checkpoints, checkpoint)
		}
		node.path = 0
		for _, k := range parentIDs {
			if k <= i {
				out.ordered = false
			}
			v := &vertices[k]
			out.paths = append(out.paths, edgePath{source: i, target: k, firstTo: v.column - 1})
			if v.path == 0 {
				v.path = len(out.paths)
			}
		}
		out.Lanes = max(out.Lanes, max(len(before), len(after)))
		out.Rows[i] = row
		lanes, scratch = after, before
	}
	return out
}
