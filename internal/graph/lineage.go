package graph

import "xggit/internal/gitread"

// OrderedLineage borrows only the immutable links of a complete window.
// The two walks need every child to precede its parents. A folded layout
// or reordered history needs the caller's full adjacency lists instead.
type OrderedLineage struct {
	paths []edgePath
	rows  []Row
}

func (l Layout) OrderedLineage(commits []gitread.Commit) *OrderedLineage {
	if !l.ordered || len(commits) != len(l.Rows) {
		return nil
	}
	// Equal IDs alone cannot prove parent identity after a Git replacement.
	for i := range commits {
		if l.Rows[i].Commit != &commits[i] {
			return nil
		}
	}
	return &OrderedLineage{paths: l.paths, rows: l.Rows}
}

// Related marks ancestors (bit 1) and descendants (bit 2), including the
// cursor itself. Links are grouped by child, so each direction needs one
// pass and no temporary traversal stack or second copy of the graph.
func (g *OrderedLineage) Related(row int) []uint8 {
	if row < 0 || row >= len(g.rows) {
		return nil
	}
	flags := make([]uint8, len(g.rows))
	flags[row] = 3
	// Only links starting at or below the cursor can reach ancestors.
	// The earlier links cover all possible descendants in reverse order.
	split := g.rows[row].first
	for _, link := range g.paths[split:] {
		flags[link.target] |= flags[link.source] & 1
	}
	for i := split - 1; i >= 0; i-- {
		link := g.paths[i]
		flags[link.source] |= flags[link.target] & 2
	}
	return flags
}
