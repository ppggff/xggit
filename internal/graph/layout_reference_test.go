package graph

import "xggit/internal/gitread"

type referenceRow struct {
	ColorKey string
	Commit   gitread.Commit
	Lane     int
	edges    []Edge
	Boundary bool
	Hidden   int
}

type referenceGraph struct {
	Rows  []referenceRow
	Lanes int
}

func expandedLayout(layout Layout) referenceGraph {
	out := referenceGraph{Lanes: layout.Lanes}
	for i, row := range layout.Rows {
		r := referenceRow{ColorKey: row.ColorKey(), Commit: *row.Commit, Lane: row.Lane, Boundary: row.Boundary, Hidden: layout.HiddenCount(i)}
		for j := range layout.EdgeCount(i) {
			r.edges = append(r.edges, layout.Edge(i, j))
		}
		out.Rows = append(out.Rows, r)
	}
	return out
}

// Independent lane-list layout for exact geometry and ancestry comparisons.
func referenceLayout(cs []gitread.Commit, folds map[string]bool) referenceGraph {
	hidden := map[string]bool{}
	counts := map[string]int{}
	var foldIndex *FoldIndex
	if len(folds) > 0 {
		foldIndex = NewFoldIndex(cs)
	}
	for _, c := range cs {
		if folds[c.OID] {
			for k := range foldIndex.Foldable(c.OID) {
				hidden[k] = true
				counts[c.OID]++
			}
		}
	}
	visible := map[string]bool{}
	for _, c := range cs {
		if !hidden[c.OID] {
			visible[c.OID] = true
		}
	}
	colors := map[string]string{}
	origins := map[string]string{}
	var lanes []string
	out := referenceGraph{Lanes: 1}
	index := func(xs []string, k string) int {
		for i, v := range xs {
			if v == k {
				return i
			}
		}
		return -1
	}
	for _, c := range cs {
		if hidden[c.OID] {
			continue
		}
		pos := index(lanes, c.OID)
		exists := pos >= 0
		if !exists {
			pos = len(lanes)
			lanes = append(lanes, c.OID)
		}
		if colors[c.OID] == "" {
			colors[c.OID] = c.OID
		}
		row := referenceRow{ColorKey: colors[c.OID], Commit: c, Lane: pos, Hidden: counts[c.OID], Boundary: c.Shallow}
		before := append([]string(nil), lanes...)
		after := append([]string(nil), lanes[:pos]...)
		after = append(after, lanes[pos+1:]...)
		parents := c.Parents
		if row.Hidden > 0 {
			parents = parents[:1]
		}
		insertion := pos
		for pi, p := range parents {
			if colors[p] == "" {
				colors[p] = p
				if pi == 0 {
					colors[p] = row.ColorKey
				}
			}
			if !visible[p] {
				row.Boundary = true
				continue
			}
			if index(after, p) < 0 {
				i := min(insertion, len(after))
				after = append(after, "")
				copy(after[i+1:], after[i:])
				after[i] = p
				insertion++
			}
		}
		for i, k := range before {
			if k == c.OID {
				if exists {
					row.edges = append(row.edges, Edge{i, pos, 0, .5, colors[k], origins[k], k})
				}
				continue
			}
			j := index(after, k)
			if j >= 0 {
				row.edges = append(row.edges, Edge{i, j, 0, 1, colors[k], origins[k], k})
			}
		}
		for _, p := range parents {
			j := index(after, p)
			if j >= 0 {
				row.edges = append(row.edges, Edge{pos, j, .5, 1, colors[p], c.OID, p})
			}
		}
		out.Lanes = max(out.Lanes, max(len(before), len(after)))
		out.Rows = append(out.Rows, row)
		for _, id := range after {
			if origins[id] == "" {
				origins[id] = c.OID
			}
		}
		delete(origins, c.OID)
		lanes = after
	}
	return out
}
