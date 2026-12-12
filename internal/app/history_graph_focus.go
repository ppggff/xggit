package app

import (
	"slices"

	"xggit/internal/gitread"
	"xggit/internal/graph"
)

// Vertex numbers are stable for one published commit slice. Cursor changes
// then visit integer adjacency lists without rebuilding maps of Git IDs.
type historyLineage struct {
	by                *graph.CommitIndex
	parents, children lineageEdges
}

// Adjacent vertices occupy a contiguous range. Long histories otherwise
// allocate two small backing arrays for almost every ordinary commit.
type lineageEdges struct {
	offsets, vertices []int
}

func (e lineageEdges) at(i int) []int {
	return e.vertices[e.offsets[i]:e.offsets[i+1]]
}

func newHistoryLineage(commits []gitread.Commit, visible *graph.CommitIndex) historyLineage {
	n := len(commits)
	g := historyLineage{by: visible}
	if !visible.MatchesOrder(commits) {
		g.by = graph.IndexCommits(commits)
	}
	parentCount := 0
	for i := range commits {
		parentCount += len(commits[i].Parents)
	}
	g.parents = lineageEdges{offsets: make([]int, n+1), vertices: make([]int, 0, parentCount)}
	g.children.offsets = make([]int, n+1)
	for i := range commits {
		for _, id := range commits[i].Parents {
			if j, ok := g.by.Lookup(id); ok {
				g.parents.vertices = append(g.parents.vertices, j)
				g.children.offsets[j+1]++
			}
		}
		g.parents.offsets[i+1] = len(g.parents.vertices)
	}
	for i := range n {
		g.children.offsets[i+1] += g.children.offsets[i]
	}
	g.children.vertices = make([]int, len(g.parents.vertices))
	next := slices.Clone(g.children.offsets[:n])
	for child := range n {
		for _, parent := range g.parents.at(child) {
			g.children.vertices[next[parent]] = child
			next[parent]++
		}
	}
	return g
}
func (g historyLineage) related(cursor string) []uint8 {
	start, ok := g.by.Lookup(cursor)
	if !ok {
		return nil
	}
	flags := make([]uint8, len(g.parents.offsets)-1)
	walk := func(edges lineageEdges, bit uint8) {
		stack := []int{start}
		flags[start] |= bit
		for len(stack) > 0 {
			i := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for _, j := range edges.at(i) {
				if flags[j]&bit == 0 {
					flags[j] |= bit
					stack = append(stack, j)
				}
			}
		}
	}
	walk(g.parents, 1)
	walk(g.children, 2)
	return flags
}
