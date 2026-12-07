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
	known             []bool
	parents, children [][]int
	marks             []uint32
	frontier          ancestryFrontier
	generation        uint32
}

func NewFoldIndex(cs []gitread.Commit) *FoldIndex {
	f := &FoldIndex{by: make(map[string]int, len(cs))}
	add := func(id string) int {
		if i, ok := f.by[id]; ok {
			return i
		}
		i := len(f.ids)
		f.ids = append(f.ids, id)
		f.by[id] = i
		f.known = append(f.known, false)
		f.parents = append(f.parents, nil)
		f.children = append(f.children, nil)
		return i
	}
	for _, co := range cs {
		add(co.OID)
	}
	for _, co := range cs {
		i := f.by[co.OID]
		f.known[i] = true
		for _, p := range co.Parents {
			j := add(p)
			f.parents[i] = append(f.parents[i], j)
			f.children[j] = append(f.children[j], i)
		}
	}
	// Distances from a root or window boundary strictly decrease along parent
	// edges, regardless of date ordering or which commits are loaded.
	rank := make([]int, len(f.ids))
	remaining := make([]int, len(f.ids))
	var ready []int
	for i, parents := range f.parents {
		remaining[i] = len(parents)
		if len(parents) == 0 {
			ready = append(ready, i)
		}
	}
	for n := 0; n < len(ready); n++ {
		i := ready[n]
		for _, child := range f.children[i] {
			rank[child] = max(rank[child], rank[i]+1)
			remaining[child]--
			if remaining[child] == 0 {
				ready = append(ready, child)
			}
		}
	}
	f.frontier.rank = rank
	f.marks = make([]uint32, len(f.ids))
	return f
}
func (f *FoldIndex) Foldable(id string) map[string]bool {
	m, ok := f.by[id]
	if !ok || !f.known[m] || len(f.parents[m]) != 2 {
		return nil
	}
	f.generation++
	if f.generation == 0 {
		clear(f.marks)
		f.generation = 1
	}
	mark := f.generation
	first, second := f.parents[m][0], f.parents[m][1]
	// Any other child of the side tip is outside the side subgraph.
	for _, child := range f.children[second] {
		if child != m {
			return nil
		}
	}
	f.frontier.nodes = append(f.frontier.nodes[:0], first)
	f.marks[first] = mark
	side := map[int]bool{}
	stack := []int{second}
	for len(stack) > 0 {
		i := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if side[i] {
			continue
		}
		// Visit the first parent's ancestry only as far back as this candidate.
		// Once the frontier is no newer, an unmarked candidate is outside it.
		for f.marks[i] != mark && f.frontier.Len() > 0 && f.frontier.rank[f.frontier.nodes[0]] > f.frontier.rank[i] {
			node := heap.Pop(&f.frontier).(int)
			for _, parent := range f.parents[node] {
				if f.marks[parent] != mark {
					f.marks[parent] = mark
					heap.Push(&f.frontier, parent)
				}
			}
		}
		if f.marks[i] == mark {
			continue
		}
		if !f.known[i] || len(f.parents[i]) == 0 {
			return nil
		}
		side[i] = true
		stack = append(stack, f.parents[i]...)
	}
	if len(side) == 0 {
		return nil
	}
	for i := range side {
		for _, child := range f.children[i] {
			if child != m && !side[child] {
				return nil
			}
		}
	}
	result := make(map[string]bool, len(side))
	for i := range side {
		result[f.ids[i]] = true
	}
	return result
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
