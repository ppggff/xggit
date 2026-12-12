package graph

import (
	"container/heap"

	"xggit/internal/gitread"
)

// FoldIndex shares ancestry and incoming edges for a fixed commit window.
// Scratch marks are reused; use one instance on one worker, never concurrently.
type FoldIndex struct {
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
	f.parents.offsets = f.parents.offsets[:len(f.ids)+1]
	f.parents.allocate()
	// Boundary parents need incoming links and a rank, but cannot be
	// hidden themselves. Only commits present in the window have an ID row.
	// Leave a little space for the tips just beyond a partial window.
	const boundarySlack = 16
	f.children.offsets = make([]int, len(f.ids)+1, len(f.ids)+1+boundarySlack)
	for i := range cs {
		node := i
		if len(f.ids) != len(cs) {
			node = f.by[cs[i].OID]
		}
		for _, oid := range cs[i].Parents {
			parent, ok := f.by[oid]
			if !ok {
				parent = len(f.by)
				f.by[oid] = parent
				f.children.offsets = append(f.children.offsets, 0)
			}
			f.parents.add(node, parent)
			f.children.offsets[parent+1]++
		}
	}
	f.children.allocate()
	for child := range f.ids {
		for _, parent := range f.parents.at(child) {
			f.children.add(parent, child)
		}
	}
	// Distances from a root or window boundary strictly decrease along parent
	// edges, regardless of date ordering or which commits are loaded.
	n := len(f.by)
	rank := make([]int, n)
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
	f.frontier.rank = rank
	f.marks = make([]uint32, n)
	return f
}

// CanFold checks eligibility without materializing the hidden OID set.
func (f *FoldIndex) CanFold(id string) bool {
	return len(f.foldSide(id)) != 0
}

func (f *FoldIndex) Foldable(id string) map[string]bool {
	side := f.foldSide(id)
	if len(side) == 0 {
		return nil
	}
	result := make(map[string]bool, len(side))
	for _, i := range side {
		result[f.ids[i]] = true
	}
	return result
}

// The result borrows scratch space until the next call on this index.
func (f *FoldIndex) foldSide(id string) []int {
	m, ok := f.by[id]
	if !ok || len(f.parents.at(m)) != 2 {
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
	parents := f.parents.at(m)
	first, second := parents[0], parents[1]
	// Any other child of the side tip is outside the side subgraph.
	for _, child := range f.children.at(second) {
		if child != m {
			return nil
		}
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
		for f.marks[i] != mark && f.frontier.Len() > 0 && f.frontier.rank[f.frontier.nodes[0]] > f.frontier.rank[i] {
			node := heap.Pop(&f.frontier).(int)
			for _, parent := range f.parents.at(node) {
				if f.marks[parent] != mark && f.marks[parent] != sideMark {
					f.marks[parent] = mark
					heap.Push(&f.frontier, parent)
				}
			}
		}
		if f.marks[i] == mark {
			continue
		}
		parents := f.parents.at(i)
		if len(parents) == 0 {
			return nil
		}
		f.marks[i] = sideMark
		f.side = append(f.side, i)
		stack = append(stack, parents...)
	}
	for _, i := range f.side {
		for _, child := range f.children.at(i) {
			if child != m && f.marks[child] != sideMark {
				return nil
			}
		}
	}
	return f.side
}

// ancestryFrontier expands the nearest generation first.
type ancestryFrontier struct{ nodes, rank []int }

func (h ancestryFrontier) Len() int           { return len(h.nodes) }
func (h ancestryFrontier) Less(i, j int) bool { return h.rank[h.nodes[i]] > h.rank[h.nodes[j]] }
func (h ancestryFrontier) Swap(i, j int)      { h.nodes[i], h.nodes[j] = h.nodes[j], h.nodes[i] }
func (h *ancestryFrontier) Push(x any)        { h.nodes = append(h.nodes, x.(int)) }
func (h *ancestryFrontier) Pop() any {
	i := len(h.nodes) - 1
	x := h.nodes[i]
	h.nodes = h.nodes[:i]
	return x
}
