// Package graph lays out the visible commit DAG without changing ancestry.
package graph

import (
	"math"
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

// Path and checkpoint entries are positions in this layout, never Git
// IDs or pointers. Choose their width before building the frontier.
type edgePath[T uint32 | int] struct {
	source, target T
	firstTo        T
}
type graphPaths[T uint32 | int] struct {
	paths       []edgePath[T]
	checkpoints [][]T
}

type Row struct {
	ColorKey      string
	Commit        *gitread.Commit // Read-only for the life of this layout.
	Lane          int
	Boundary      bool
	straight      bool // a single outgoing path continues this lane
	extraChildren uint16
	child         int32 // one-based child, or negative one-based link
	Hidden        int
	incoming      int // number of lanes before this row
	first         int // start of this row's outgoing paths
}

type Layout struct {
	Rows  []Row
	Lanes int
	graphPaths[uint32]
	wide          *graphPaths[int]
	otherChildren []childLink
	childIndex    bool
	positions     *CommitIndex // only on immutable windows published with their index
	segments      int
	lastWidth     int  // outgoing frontier after the final visible row
	ordered       bool // all commits visible, unique, and before their loaded parents
}

// Child positions fit in the spare space between the flags and Hidden.
// The first child fits in the row. Only parents with several children need
// additional links, in reverse order of insertion.
type childLink struct {
	child int32
	prev  int32
}

// Limit the work for any one visible edge and give up the reverse
// index when a dense graph would need more than about four bytes/row.
const maxExtraChildren = 64

// HasChildIndex reports whether queries can use the bounded reverse links.
// Dense or unusually wide layouts use the forward scan instead.
func (l *Layout) HasChildIndex() bool { return l.childIndex }

func (l *Layout) addExtraChild(r *Row, child int) {
	if r.extraChildren == maxExtraChildren || len(l.otherChildren) >= max(32, len(l.Rows)/2) {
		l.childIndex = false
		l.otherChildren = nil
		return
	}
	l.otherChildren = append(l.otherChildren, childLink{int32(child + 1), r.child})
	r.child = -int32(len(l.otherChildren))
	r.extraChildren++
}

// FirstRelatedChild returns the one-based first visible child sharing
// an ancestry bit with the parent, or zero. Call only with a child index.
func (l *Layout) FirstRelatedChild(parent int, flags []uint8) int {
	if !l.childIndex || uint(parent) >= uint(len(l.Rows)) || parent >= len(flags) {
		return 0
	}
	bits := flags[parent] & 3
	if bits == 0 {
		return 0
	}
	pos := l.Rows[parent].child
	if pos == 0 {
		return 0
	}
	first := 0
	// Newest links are visited first. Earlier matches replace later ones.
	for pos < 0 {
		link := l.otherChildren[-pos-1]
		child := int(link.child)
		if child <= len(flags) && flags[child-1]&bits != 0 {
			first = child
		}
		pos = link.prev
	}
	if int(pos) <= len(flags) && flags[pos-1]&bits != 0 {
		return int(pos)
	}
	return first
}

func (l *Layout) pathCount() int {
	if l.wide != nil {
		return len(l.wide.paths)
	}
	return len(l.paths)
}

func (l *Layout) pathAt(i int) edgePath[int] {
	if l.wide != nil {
		return l.wide.paths[i]
	}
	p := l.paths[i]
	return edgePath[int]{source: int(p.source), target: int(p.target), firstTo: int(p.firstTo)}
}

// The next row records this row's outgoing width. A tip with no
// incoming edge adds its own lane just beyond the previous frontier.
func (l *Layout) shift(i int) int {
	after := l.lastWidth
	if i+1 < len(l.Rows) {
		after = l.Rows[i+1].incoming
	}
	r := &l.Rows[i]
	return after - max(r.incoming, r.Lane+1)
}

// Walk one incoming lane backwards until we find its first child or the
// nearest checkpoint. Only the node's position changes the frontier: paths
// to its left stay in place, and paths on the right shift as a group.
func (l *Layout) arriving(row, lane int) edgePath[int] {
	start := row - row%checkpointRows
	for i := row - 1; i >= start; i-- {
		r := &l.Rows[i]
		if r.straight {
			if lane == r.Lane {
				return l.pathAt(r.first)
			}
			continue
		}
		if lane < r.Lane {
			continue
		}
		shift := l.shift(i)
		if lane > r.Lane+shift {
			lane -= shift
			continue
		}
		// This lane was inserted here. Parents already on the frontier
		// can appear anywhere in the outgoing list, so use their columns.
		for j := r.first; j < l.Rows[i+1].first; j++ {
			path := l.pathAt(j)
			if path.firstTo == lane {
				return path
			}
		}
		panic("graph: inserted lane has no outgoing path")
	}
	if l.wide != nil {
		return l.wide.paths[l.wide.checkpoints[start/checkpointRows][lane]]
	}
	return l.pathAt(int(l.checkpoints[start/checkpointRows][lane]))
}

// Edges are derived from immutable rows without a shared mutable cursor.
func (l *Layout) Edge(row, i int) Edge {
	edge, _ := l.EdgeWithTarget(row, i)
	return edge
}

// EdgeWithTarget returns the row already resolved in this immutable layout.
func (l *Layout) EdgeWithTarget(row, i int) (Edge, int) {
	r := &l.Rows[row]
	var path edgePath[int]
	e := Edge{From: i, To: i, End: 1}
	if i >= r.incoming {
		path = l.pathAt(r.first + i - r.incoming)
		e.From, e.To, e.Start = r.Lane, path.firstTo, .5
	} else {
		path = l.arriving(row, i)
		if i == r.Lane {
			e.End = .5
		} else if i > r.Lane && !r.straight {
			e.To += l.shift(row)
		}
	}
	e.Key = l.Rows[path.target].ColorKey
	e.Source = l.Rows[path.source].Commit.OID
	e.Target = l.Rows[path.target].Commit.OID
	return e, path.target
}

func (l *Layout) EdgeCount(row int) int {
	end := l.pathCount()
	if row+1 < len(l.Rows) {
		end = l.Rows[row+1].first
	}
	return l.Rows[row].incoming + (end - l.Rows[row].first)
}

// ParentLink enumerates visible child-parent pairs once, in child row
// order. Passing lane segments do not introduce additional links. Read
// only the endpoints on this path through the full history, not the lane.
func (l *Layout) ParentLink(i int) (child, parent int, ok bool) {
	if uint(i) < uint(len(l.paths)) {
		p := &l.paths[i]
		return int(p.source), int(p.target), true
	}
	if l.wide != nil && uint(i) < uint(len(l.wide.paths)) {
		p := &l.wide.paths[i]
		return p.source, p.target, true
	}
	return 0, 0, false
}

// OutgoingTarget skips passing paths when indexing visible parents.
func (l *Layout) OutgoingTarget(row, edge int) (string, bool) {
	r := &l.Rows[row]
	if edge < r.incoming {
		return "", false
	}
	p := l.pathAt(r.first + edge - r.incoming)
	return l.Rows[p.target].Commit.OID, true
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
	return buildLayout(cs, folds, false)
}

// BuildIndexed publishes the row positions already computed during layout.
// Only use this for an immutable window that also needs row lookup.
func BuildIndexed(cs []gitread.Commit, folds map[string]bool) Layout {
	return buildLayout(cs, folds, true)
}

// CloneRows starts a separate row generation. Callers that also need
// writable commits must rebind the Commit pointers on their copy.
func (l Layout) CloneRows() Layout {
	l.Rows = slices.Clone(l.Rows)
	l.positions = nil
	return l
}

func buildLayout(cs []gitread.Commit, folds map[string]bool, indexed bool) Layout {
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
	if indexed {
		out.positions = index
	}
	out.ordered = len(hidden) == 0 && index.unique == len(cs)
	// Each lane belongs to a visible row. The parent count bounds every
	// path index, including the ones saved in the checkpoints.
	if uint64(len(out.Rows)) > math.MaxUint32 || uint64(parentCount) > math.MaxUint32 {
		out.wide = &graphPaths[int]{}
		out.wide.build(&out, index, parentCount)
	} else {
		out.graphPaths.build(&out, index, parentCount)
	}
	return out
}

func (p *graphPaths[T]) build(out *Layout, index *CommitIndex, parentCount int) {
	out.childIndex = len(out.Rows) <= math.MaxInt32
	p.paths = make([]edgePath[T], 0, parentCount)
	p.checkpoints = make([][]T, 0, (len(out.Rows)+checkpointRows-1)/checkpointRows)
	var room []T
	type vertex struct {
		path   int // one-based first child path, zero when unknown
		column int // one-based, zero when absent from the frontier
	}
	vertices := make([]vertex, len(out.Rows))
	var lanes, insert, parentIDs []int
	for i, row := range out.Rows {
		c := row.Commit
		id := i
		if index.unique != len(out.Rows) {
			id, _ = index.Lookup(c.OID)
		}
		node := &vertices[id]
		// Save the frontier before replacing this node with its parents.
		// A new tip is just beyond the last incoming lane.
		width := len(lanes)
		pos := node.column - 1
		if pos < 0 {
			pos = width
		}
		if i%checkpointRows == 0 {
			// Neighboring checkpoints share storage, never capacity. Reserve
			// whole frontiers with at most 1,024 positions of lookahead.
			if len(room) < width {
				remaining := cap(p.checkpoints) - len(p.checkpoints)
				n := max(1, min(remaining, 1024/width))
				room = make([]T, n*width)
			}
			checkpoint := room[:width:width]
			room = room[width:]
			for j, k := range lanes {
				checkpoint[j] = T(vertices[k].path - 1)
			}
			p.checkpoints = append(p.checkpoints, checkpoint)
		}
		// Seed the future row directly. The last occurrence owns the
		// shared color for duplicate IDs until that row is published.
		if out.Rows[id].ColorKey == "" {
			out.Rows[id].ColorKey = c.OID
		}
		row.ColorKey, row.Lane = out.Rows[id].ColorKey, pos
		node.column, node.path = 0, 0
		parents := c.Parents
		if row.Hidden > 0 {
			parents = parents[:1]
		}
		parentIDs = parentIDs[:0]
		insert = insert[:0]
		for pi, oid := range parents {
			parentID, ok := index.Lookup(oid)
			if !ok {
				row.Boundary = true
				continue
			}
			parentIDs = append(parentIDs, parentID)
			parent := &vertices[parentID]
			if parentID > i && out.Rows[parentID].ColorKey == "" {
				key := oid
				if pi == 0 {
					key = row.ColorKey
				}
				out.Rows[parentID].ColorKey = key
			}
			if parent.column == 0 {
				insert = append(insert, parentID)
				parent.column = pos + len(insert)
			}
		}
		// Most commits simply hand their lane to the first parent.
		// Move the suffix once only if the frontier changes width.
		if len(insert) == 1 && pos < width {
			lanes[pos] = insert[0]
		} else {
			lanes = slices.Replace(lanes, pos, min(pos+1, width), insert...)
			for j := pos + len(insert); j < len(lanes); j++ {
				vertices[lanes[j]].column = j + 1
			}
		}
		row.incoming, row.first = width, len(p.paths)
		row.straight = len(parentIDs) == 1 && len(insert) == 1
		out.segments += width + len(parentIDs)
		out.Rows[i] = row
		for _, k := range parentIDs {
			if out.childIndex {
				target := &out.Rows[k]
				if target.child == 0 {
					target.child = int32(i + 1)
				} else {
					out.addExtraChild(target, i)
				}
			}
			if k <= i {
				out.ordered = false
			}
			v := &vertices[k]
			p.paths = append(p.paths, edgePath[T]{source: T(i), target: T(k), firstTo: T(v.column - 1)})
			if v.path == 0 {
				v.path = len(p.paths)
			}
		}
		out.Lanes = max(out.Lanes, pos+1, len(lanes))
	}
	out.lastWidth = len(lanes)
}
