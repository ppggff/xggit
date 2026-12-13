package graph

import "xggit/internal/gitread"

// FoldIndex shares ancestry and incoming edges for a fixed commit window.
// Scratch marks are reused; use one instance on one worker, never concurrently.
type FoldIndex struct {
	positions         *CommitIndex
	complete          *Layout
	ids               []string
	by                map[string]int
	parents, children foldLinks
	marks             []uint32
	side              []int
	frontier          ancestryFrontier
	generation        uint32
}

// Each direction uses one flat array. Count degrees first, then use the
// next offset as a write cursor. After filling it is the end of this node's
// range. Fill in encounter order so merge parents keep their Git order.
type foldLinks struct {
	offsets, nodes []int
}

func (l *foldLinks) allocate() {
	n := 0
	for i, count := range l.offsets[1:] {
		l.offsets[i+1] = n
		n += count
	}
	l.nodes = make([]int, n)
}

func (l foldLinks) add(from, to int) {
	l.nodes[l.offsets[from+1]] = to
	l.offsets[from+1]++
}

func (l foldLinks) at(i int) []int {
	if i+1 >= len(l.offsets) {
		return nil // A parent beyond the window has no known parents.
	}
	return l.nodes[l.offsets[i]:l.offsets[i+1]]
}

func NewFoldIndex(cs []gitread.Commit) *FoldIndex {
	f := &FoldIndex{ids: make([]string, 0, len(cs)), by: make(map[string]int, len(cs))}
	f.parents.offsets = make([]int, len(cs)+1)
	var hasMerge bool
	for i := range cs {
		co := &cs[i]
		node, ok := f.by[co.OID]
		if !ok {
			node = len(f.ids)
			f.ids = append(f.ids, co.OID)
			f.by[co.OID] = node
		}
		f.parents.offsets[node+1] += len(co.Parents)
		hasMerge = hasMerge || f.parents.offsets[node+1] == 2
	}
	if !hasMerge {
		return &FoldIndex{}
	}
	return f.link(cs, len(f.ids), nil)
}

// FoldIndex reuses the visible positions and parent links only if they
// describe every immutable commit in this exact window. Folded, copied
// and duplicate rows need the complete independent ancestry instead.
func (l Layout) FoldIndex(cs []gitread.Commit) *FoldIndex {
	positions := l.publishedPositions()
	if positions == nil || positions.unique != len(cs) || len(l.Rows) != len(cs) {
		return NewFoldIndex(cs)
	}
	hasMerge := false
	edges := 0
	for i := range cs {
		if l.Rows[i].Commit != &cs[i] || l.HiddenCount(i) != 0 {
			return NewFoldIndex(cs)
		}
		hasMerge = hasMerge || len(cs[i].Parents) == 2
		edges += len(cs[i].Parents)
	}
	if !hasMerge {
		return &FoldIndex{}
	}
	f := &FoldIndex{positions: positions}
	// If all parents are known, the published paths and child index
	// already describe both directions. Only ranks and marks are private.
	if l.ordered && l.HasChildIndex() && edges == l.pathCount() {
		f.complete = &l
		f.prepareRanks(len(cs), len(cs), true)
		return f
	}
	f.parents.offsets = make([]int, len(cs)+1)
	for i := range cs {
		f.parents.offsets[i+1] = len(cs[i].Parents)
	}
	return f.link(cs, len(cs), &l)
}

func (f *FoldIndex) lookup(id string) (int, bool) {
	if f.positions != nil {
		return f.positions.Lookup(id)
	}
	i, ok := f.by[id]
	return i, ok
}

func (f *FoldIndex) link(cs []gitread.Commit, count int, layout *Layout) *FoldIndex {
	f.parents.offsets = f.parents.offsets[:count+1]
	f.parents.allocate()
	// Parents outside this window participate in ranks and incoming
	// links but must not enter the published row index.
	boundarySlack := 16
	if layout != nil {
		boundarySlack = min(max(0, len(f.parents.nodes)-layout.pathCount()), max(16, count/32))
	}
	boundaries := map[string]int{}
	f.children.offsets = make([]int, count+1, count+1+boundarySlack)
	ordered := true
	for i := range cs {
		node := i
		if count != len(cs) {
			node = f.by[cs[i].OID]
		}
		for j, oid := range cs[i].Parents {
			var parent int
			if layout != nil && !layout.Rows[i].Boundary {
				// The complete row has an outgoing path per Git parent.
				parent = layout.pathAt(layout.span(i).first + j).target
			} else {
				var ok bool
				parent, ok = f.lookup(oid)
				if !ok {
					parent, ok = boundaries[oid]
					if !ok {
						parent = count + len(boundaries)
						boundaries[oid] = parent
						f.children.offsets = append(f.children.offsets, 0)
					}
				}
			}
			ordered = ordered && node < parent
			f.parents.add(node, parent)
			f.children.offsets[parent+1]++
		}
	}
	f.children.allocate()
	for child := range count {
		for _, parent := range f.parents.at(child) {
			f.children.add(parent, child)
		}
	}
	f.prepareRanks(count, len(f.children.offsets)-1, ordered)
	return f
}

func (f *FoldIndex) prepareRanks(count, n int, ordered bool) {
	rank := make([]int, n)
	if ordered {
		for child := count - 1; child >= 0; child-- {
			for i := range f.parentCount(child) {
				parent := f.parentAt(child, i)
				rank[child] = max(rank[child], rank[parent]+1)
			}
		}
	} else {
		f.rankUnordered(rank)
	}
	f.frontier.rank = rank
	f.marks = make([]uint32, n)
}

// Non-topological sequences require a queue, including boundary parents.
func (f *FoldIndex) rankUnordered(rank []int) {
	n := len(rank)
	remaining := make([]int, n)
	ready := make([]int, 0, n)
	for i := range n {
		parents := f.parents.at(i)
		remaining[i] = len(parents)
		if len(parents) == 0 {
			ready = append(ready, i)
		}
	}
	for head := 0; head < len(ready); head++ {
		i := ready[head]
		for _, child := range f.children.at(i) {
			rank[child] = max(rank[child], rank[i]+1)
			remaining[child]--
			if remaining[child] == 0 {
				ready = append(ready, child)
			}
		}
	}
}

func (f *FoldIndex) parentCount(row int) int {
	if f.complete != nil {
		return len(f.complete.Rows[row].Commit.Parents)
	}
	return len(f.parents.at(row))
}

func (f *FoldIndex) parentAt(row, i int) int {
	if l := f.complete; l != nil {
		return l.pathAt(l.span(row).first + i).target
	}
	return f.parents.nodes[f.parents.offsets[row]+i]
}

// A nonzero mark permits additional children inside the folded side.
// Without a mark the merge must be the only child of its side tip.
func (f *FoldIndex) outsideChild(row, merge int, mark uint32) bool {
	outside := func(child int) bool { return child != merge && (mark == 0 || f.marks[child] != mark) }
	if l := f.complete; l != nil {
		pos := l.Rows[row].child
		for pos < 0 {
			link := l.otherChildren[-pos-1]
			if outside(int(link.child) - 1) {
				return true
			}
			pos = link.prev
		}
		return pos > 0 && outside(int(pos)-1)
	}
	for _, child := range f.children.at(row) {
		if outside(child) {
			return true
		}
	}
	return false
}

// CanFold checks eligibility without materializing the hidden OID set.
func (f *FoldIndex) CanFold(id string) bool {
	return len(f.foldSide(id)) != 0
}

func (f *FoldIndex) oid(i int) string {
	if f.positions != nil {
		return f.positions.oid(i)
	}
	return f.ids[i]
}

func (f *FoldIndex) Foldable(id string) map[string]bool {
	side := f.foldSide(id)
	if len(side) == 0 {
		return nil
	}
	result := make(map[string]bool, len(side))
	for _, i := range side {
		result[f.oid(i)] = true
	}
	return result
}

// The result borrows scratch space until the next call on this index.
func (f *FoldIndex) foldSide(id string) []int {
	m, ok := f.lookup(id)
	if !ok || f.parentCount(m) != 2 {
		return nil
	}
	// Each traversal uses an even mark for the first parent's ancestry
	// and its odd partner for side membership. Zero is always unvisited.
	f.generation += 2
	if f.generation == 0 {
		clear(f.marks)
		f.generation = 2
	}
	mark, sideMark := f.generation, f.generation+1
	first, second := f.parentAt(m, 0), f.parentAt(m, 1)
	// Any other child of the side tip is outside the side subgraph.
	if f.outsideChild(second, m, 0) {
		return nil
	}
	f.frontier.nodes = append(f.frontier.nodes[:0], first)
	f.marks[first] = mark
	f.side = f.side[:0]
	stack := []int{second}
	for len(stack) > 0 {
		i := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if f.marks[i] == sideMark {
			continue
		}
		// Visit the first parent's ancestry only as far back as this candidate.
		// Once the frontier is no newer, an unmarked candidate is outside it.
		for f.marks[i] != mark && len(f.frontier.nodes) > 0 && f.frontier.rank[f.frontier.nodes[0]] > f.frontier.rank[i] {
			node := f.frontier.pop()
			for j := range f.parentCount(node) {
				parent := f.parentAt(node, j)
				if f.marks[parent] != mark && f.marks[parent] != sideMark {
					f.marks[parent] = mark
					f.frontier.push(parent)
				}
			}
		}
		if f.marks[i] == mark {
			continue
		}
		count := f.parentCount(i)
		if count == 0 {
			return nil
		}
		f.marks[i] = sideMark
		f.side = append(f.side, i)
		for j := range count {
			stack = append(stack, f.parentAt(i, j))
		}
	}
	for _, i := range f.side {
		if f.outsideChild(i, m, sideMark) {
			return nil
		}
	}
	return f.side
}

// The frontier expands the nearest generation first. Keep row numbers in
// the integer heap throughout the walk, including push/pop operations.
type ancestryFrontier struct{ nodes, rank []int }

func (h *ancestryFrontier) push(node int) {
	i := len(h.nodes)
	h.nodes = append(h.nodes, node)
	for i > 0 {
		parent := (i - 1) / 2
		if h.rank[h.nodes[parent]] >= h.rank[node] {
			break
		}
		h.nodes[i] = h.nodes[parent]
		i = parent
	}
	h.nodes[i] = node
}

func (h *ancestryFrontier) pop() int {
	root := h.nodes[0]
	last := len(h.nodes) - 1
	tail := h.nodes[last]
	h.nodes = h.nodes[:last]
	if last == 0 {
		return root
	}
	i := 0
	for {
		child := 2*i + 1
		if child >= last {
			break
		}
		if child+1 < last && h.rank[h.nodes[child+1]] > h.rank[h.nodes[child]] {
			child++
		}
		if h.rank[h.nodes[child]] <= h.rank[tail] {
			break
		}
		h.nodes[i] = h.nodes[child]
		i = child
	}
	h.nodes[i] = tail
	return root
}
