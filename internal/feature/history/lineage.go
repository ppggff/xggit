package history

import (
	"xggit/internal/gitread"
	"xggit/internal/graph"
)

// Vertex numbers are stable for one published commit slice. Cursor changes
// then visit integer adjacency lists without rebuilding maps of Git IDs.
type Lineage struct {
	by                *graph.CommitIndex
	ordered           *graph.OrderedLineage
	parentCount       int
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

func NewLineage(commits []gitread.Commit, visible *graph.CommitIndex, layout graph.Layout) Lineage {
	n := len(commits)
	g := Lineage{by: visible}
	for i := range commits {
		g.parentCount += len(commits[i].Parents)
	}
	if !visible.MatchesOrder(commits) {
		g.by = graph.IndexCommits(commits)
	} else if g.ordered = layout.OrderedLineage(commits); g.ordered != nil {
		return g
	}
	g.parents = lineageEdges{offsets: make([]int, n+1), vertices: make([]int, 0, g.parentCount)}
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
	// The next offset starts at this parent's first child. Filling the
	// range advances it into the end offset without a separate cursor array.
	total := 0
	for i, count := range g.children.offsets[1:] {
		g.children.offsets[i+1] = total
		total += count
	}
	g.children.vertices = make([]int, total)
	for child := range n {
		for _, parent := range g.parents.at(child) {
			g.children.vertices[g.children.offsets[parent+1]] = child
			g.children.offsets[parent+1]++
		}
	}
	return g
}
func (g Lineage) Related(cursor string) []uint8 {
	start, ok := g.by.Lookup(cursor)
	if !ok {
		return nil
	}
	if g.ordered != nil {
		return g.ordered.Related(start)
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

func (s State) Lineage(visible *graph.CommitIndex) Lineage {
	return NewLineage(s.commits, visible, s.layout())
}
func (g Lineage) ParentCount() int                      { return g.parentCount }
func (g Lineage) Lookup(id string) (int, bool)          { return g.by.Lookup(id) }
func (g Lineage) Uses(by *graph.CommitIndex) bool       { return g.by == by }
func (g Lineage) MatchesOrder(cs []gitread.Commit) bool { return g.by.MatchesOrder(cs) }
func (g Lineage) Ordered() bool                         { return g.ordered != nil }
func (g Lineage) HasParents() bool                      { return g.parents.vertices != nil }
func (g Lineage) HasChildren() bool                     { return g.children.vertices != nil }
