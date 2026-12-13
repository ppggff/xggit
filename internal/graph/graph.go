// Package graph lays out the visible commit DAG without changing ancestry.
package graph

import (
	"hash/fnv"
	"math"
	"math/bits"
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
const checkpointRows = 32 // one bit per row in laneChanges

// A row splices new lanes over one previous slot, so -1 is the
// smallest real shift. Reserve -2 for one unambiguous continuation.
const (
	directLane = -2
	largeShift = math.MaxInt8
)

// Path and checkpoint entries are positions in this layout, never Git
// IDs or pointers. Choose their width before building the frontier.
type edgePath[T uint32 | int] struct {
	source, target T
	firstTo        T
}

// Width and path offset use the same checked size as the path indices.
type rowSpan[T uint32 | int] struct {
	incoming T // number of lanes before this row
	first    T // first outgoing path
}
type graphPaths[T uint32 | int] struct {
	spans       []rowSpan[T]
	paths       []edgePath[T]
	checkpoints [][]T
}

// A row with its own OID as key needs no second reference. In a row
// copy, that key will follow the copy's own immutable commit.
var ownColor = new(string)

type Row struct {
	color         *string
	Commit        *gitread.Commit // Read-only for the life of this layout.
	Lane          int
	Boundary      bool
	delta         int8 // directLane, the signed width change, or largeShift
	extraChildren uint8
	paletteSlot   uint8 // one-based, zero when no index has been computed
	child         int32 // one-based child, or negative one-based link
}

// ColorKey is shared by all first parents in this lane. The pointed-to
// string is immutable and never exposed for writing.
func (r Row) ColorKey() string {
	if r.color == nil {
		return ""
	}
	if r.color == ownColor && r.Commit != nil {
		return r.Commit.OID
	}
	return *r.color
}

// SetColorKey replaces a writable row's key without changing any other row.
func (r *Row) SetColorKey(key string) {
	if r.Commit != nil && r.Commit.OID == key {
		r.color = ownColor
	} else {
		r.color = new(key)
	}
	r.paletteSlot = 0
}

// ColorIndex assigns the stable five-way lane palette slot. The actual
// colors belong to the current UI theme, never to a graph generation.
func ColorIndex(key string) int {
	h := fnv.New32a()
	h.Write([]byte(key))
	return int(h.Sum32() % 5)
}

// Rows assembled independently, or detached for writing, do not carry
// a trusted index. A published layout's keys never change in place.
func (l *Layout) ColorSlot(i int) int {
	r := &l.Rows[i]
	if r.paletteSlot != 0 && l.publishedPositions() != nil {
		return int(r.paletteSlot) - 1
	}
	return ColorIndex(r.ColorKey())
}

// Each bit represents one row since the checkpoint. Lanes sharing a
// slot can only cause extra visits. The original lane test still decides
// whether a path was replaced, shifted, or unaffected.
type laneChanges [32]uint32

func (c *laneChanges) record(row, first, width, insertions int) {
	// One insertion replaces just the current lane. Any other count
	// also shifts its surviving suffix. A full turn covers every slot.
	count := min(width-first, len(c))
	if insertions == 1 {
		count = 1
	}
	bit := uint32(1) << (row % checkpointRows)
	for i := range count {
		c[uint(first+i)%uint(len(c))] |= bit
	}
}

type Layout struct {
	hidden  *hiddenRows
	changes []laneChanges
	Rows    []Row
	Lanes   int
	graphPaths[uint32]
	wide          *graphPaths[int]
	otherChildren []childLink
	childIndex    bool
	positions     *CommitIndex // only on immutable windows published with their index
	segments      int
	lastWidth     int  // outgoing frontier after the final visible row
	ordered       bool // all commits visible, unique, and before their loaded parents
}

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

func (l *Layout) span(row int) rowSpan[int] {
	if l.wide != nil {
		return l.wide.spans[row]
	}
	// A list of standalone nodes can have no graph attached.
	if len(l.spans) == 0 {
		return rowSpan[int]{}
	}
	s := l.spans[row]
	return rowSpan[int]{int(s.incoming), int(s.first)}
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

// Call only for non-direct rows. Fall back to the exact frontier
// widths for large merges. A new tip adds its own lane before splicing.
func (l *Layout) shift(i int) int {
	if delta := l.Rows[i].delta; delta != largeShift {
		return int(delta)
	}
	after := l.lastWidth
	if i+1 < len(l.Rows) {
		after = l.span(i + 1).incoming
	}
	r := &l.Rows[i]
	return after - max(l.span(i).incoming, r.Lane+1)
}

// Walk one incoming lane backwards until we find its first child or the
// nearest checkpoint. Only the node's position changes the frontier: paths
// to its left stay in place, and paths on the right shift as a group.
func (l *Layout) arriving(row, lane int) edgePath[int] {
	// A direct handoff in a single lane needs no mask lookup.
	if l.Lanes == 1 && row > 0 && l.Rows[row-1].delta == directLane {
		return l.pathAt(l.span(row - 1).first)
	}
	start := row - row%checkpointRows
	block := &l.changes[row/checkpointRows]
	// Follow the most recent possible change. Shifts can move the
	// lane between slots, so consult the mask again after each step.
	limit := (uint32(1) << (row - start)) - 1
	for limit != 0 {
		mask := limit & block[uint(lane)%uint(len(block))]
		if mask == 0 {
			break
		}
		k := bits.Len32(mask) - 1
		limit = (uint32(1) << k) - 1
		i := start + k
		r := &l.Rows[i]
		if r.delta == directLane {
			if lane == r.Lane {
				return l.pathAt(l.span(i).first)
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
		for j, end := l.span(i).first, l.span(i+1).first; j < end; j++ {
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
	s := l.span(row)
	if i >= s.incoming {
		path = l.pathAt(s.first + i - s.incoming)
		e.From, e.To, e.Start = r.Lane, path.firstTo, .5
	} else {
		path = l.arriving(row, i)
		if i == r.Lane {
			e.End = .5
		} else if i > r.Lane && r.delta != directLane {
			e.To += l.shift(row)
		}
	}
	e.Key = l.Rows[path.target].ColorKey()
	e.Source = l.Rows[path.source].Commit.OID
	e.Target = l.Rows[path.target].Commit.OID
	return e, path.target
}

func (l *Layout) EdgeCount(row int) int {
	end := l.pathCount()
	if row+1 < len(l.Rows) {
		end = l.span(row + 1).first
	}
	s := l.span(row)
	return s.incoming + (end - s.first)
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
	r := l.span(row)
	if edge < r.incoming {
		return "", false
	}
	p := l.pathAt(r.first + edge - r.incoming)
	return l.Rows[p.target].Commit.OID, true
}

// Folded layouts keep counts by visible row. A few collapsed merges
// use sparse positions. For many folds a dense array bounds the cost
// to the original single integer per visible row.
type hiddenRows struct {
	sparse map[int]int
	dense  []int
}

func newHiddenRows(visible, folds int) *hiddenRows {
	if folds <= visible/8 {
		return &hiddenRows{sparse: make(map[int]int, folds)}
	}
	return &hiddenRows{dense: make([]int, visible)}
}

func (h *hiddenRows) set(row, count int) {
	if h.dense != nil {
		h.dense[row] = count
	} else {
		h.sparse[row] = count
	}
}

// HiddenCount gives the number of commits represented by a collapsed
// merge. Ordinary graphs have no per-row count storage.
func (l *Layout) HiddenCount(i int) int {
	if l.hidden == nil {
		return 0
	}
	if l.hidden.dense != nil {
		return l.hidden.dense[i]
	}
	return l.hidden.sparse[i]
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
	rows := slices.Clone(l.Rows)
	// A caller can now rebind every commit. Freeze the color values too so
	// they cannot retain the original commits through their OID fields.
	var keys []string
	// A lane only selects a candidate. The source pointer must match
	// before sharing a frozen value, also when lanes shift or wrap.
	var lanes [128]struct{ source, frozen *string }
	for i := range rows {
		r := &rows[i]
		r.paletteSlot = 0
		if r.color == nil || r.color == ownColor {
			continue
		}
		candidate := &lanes[uint(r.Lane)%uint(len(lanes))]
		if r.color == candidate.source {
			r.color = candidate.frozen
			continue
		}
		if len(keys) == 0 {
			keys = make([]string, min(128, len(rows)-i))
		}
		keys[0] = *r.color
		candidate.source, candidate.frozen = r.color, &keys[0]
		r.color = candidate.frozen
		keys = keys[1:]
	}
	l.positions = nil
	l.Rows = rows
	return l
}

func buildLayout(cs []gitread.Commit, folds map[string]bool, indexed bool) Layout {
	hidden := map[string]bool{}
	counts := map[string]int{}
	if len(folds) > 0 {
		foldIndex := NewFoldIndex(cs)
		for _, c := range cs {
			if folds[c.OID] {
				// Consume the distinct side positions before the next
				// traversal reuses them. Nested folds still count their
				// entire side, even for previously hidden commits.
				side := foldIndex.foldSide(c.OID)
				if len(side) > 0 {
					counts[c.OID] += len(side)
					for _, k := range side {
						hidden[foldIndex.oid(k)] = true
					}
				}
			}
		}
	}

	out := Layout{Lanes: 1}
	if len(cs) == 0 {
		return out
	}
	out.Rows = make([]Row, 0, len(cs)-len(hidden))
	if len(hidden) != 0 {
		out.hidden = newHiddenRows(cap(out.Rows), len(counts))
	}
	parentCount := 0
	for i := range cs {
		c := &cs[i]
		if !hidden[c.OID] {
			parentCount += len(c.Parents)
			out.Rows = append(out.Rows, Row{Commit: c, Boundary: c.Shallow})
			if out.hidden != nil {
				if n := counts[c.OID]; n != 0 {
					out.hidden.set(len(out.Rows)-1, n)
				}
			}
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
	out.changes = make([]laneChanges, (len(out.Rows)+checkpointRows-1)/checkpointRows)
	p.paths = make([]edgePath[T], 0, parentCount)
	p.spans = make([]rowSpan[T], len(out.Rows))
	p.checkpoints = make([][]T, 0, (len(out.Rows)+checkpointRows-1)/checkpointRows)
	var room []T
	type vertex struct {
		path   T // one-based first child path, zero when unknown
		column T // one-based, zero when absent from the frontier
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
		pos := int(node.column) - 1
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
				checkpoint[j] = vertices[k].path - 1
			}
			p.checkpoints = append(p.checkpoints, checkpoint)
		}
		// Seed the future row directly. The last occurrence owns the
		// shared color for duplicate IDs until that row is published.
		if out.Rows[id].color == nil {
			out.Rows[id].color = &c.OID
			out.Rows[id].paletteSlot = 0
		}
		row.color, row.paletteSlot, row.Lane = out.Rows[id].color, out.Rows[id].paletteSlot, pos
		node.column, node.path = 0, 0
		parents := c.Parents
		if len(parents) > 1 && out.HiddenCount(i) > 0 {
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
			if parentID > i && out.Rows[parentID].color == nil {
				if pi == 0 {
					// Carry a slot with the first-parent key. Only start hashing
					// when a line crosses other rows where it will be drawn again.
					if row.paletteSlot == 0 && parentID > i+1 && out.positions != nil {
						row.paletteSlot = uint8(ColorIndex(row.ColorKey()) + 1)
					}
					out.Rows[parentID].color, out.Rows[parentID].paletteSlot = row.color, row.paletteSlot
				} else {
					out.Rows[parentID].color = &out.Rows[parentID].Commit.OID
					if parentID > i+1 && out.positions != nil {
						out.Rows[parentID].paletteSlot = uint8(ColorIndex(oid) + 1)
					}
				}
			}
			if parent.column == 0 {
				insert = append(insert, parentID)
				parent.column = T(pos + len(insert))
			}
		}
		// Most commits simply hand their lane to the first parent.
		// Move the suffix once only if the frontier changes width.
		if len(insert) == 1 && pos < width {
			lanes[pos] = insert[0]
		} else {
			lanes = slices.Replace(lanes, pos, min(pos+1, width), insert...)
			for j := pos + len(insert); j < len(lanes); j++ {
				vertices[lanes[j]].column = T(j + 1)
			}
		}
		p.spans[i] = rowSpan[T]{T(width), T(len(p.paths))}
		if len(parentIDs) == 1 && len(insert) == 1 {
			row.delta = directLane
		} else {
			row.delta = int8(min(len(insert)-1, largeShift))
		}
		out.changes[i/checkpointRows].record(i, pos, len(lanes), len(insert))
		out.segments += width + len(parentIDs)
		if row.color == &c.OID {
			row.color = ownColor
		}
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
			p.paths = append(p.paths, edgePath[T]{source: T(i), target: T(k), firstTo: v.column - 1})
			if v.path == 0 {
				v.path = T(len(p.paths))
			}
		}
		out.Lanes = max(out.Lanes, pos+1, len(lanes))
	}
	out.lastWidth = len(lanes)
}
