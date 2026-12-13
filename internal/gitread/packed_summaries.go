package gitread

import (
	"context"
	"slices"
)

// PackedSummaries is an in-memory alternative to an inactive, immutable
// branch window. The fixed index already owns every ID. Preserve Git's
// exact parent order wherever it differs from the next position.
type PackedSummaries struct {
	ids        []string
	rows       []packedSummary
	exceptions []packedParents
}
type packedSummary struct {
	title, author string
	stamp         int64
}
type packedParents struct {
	slot int
	ids  []string
}

// PackSummaries accepts only complete, reusable summaries from this local
// traversal. The caller must use an immutable, published window.
func (h *HistoryIndex) PackSummaries(ctx context.Context, rows []Commit) *PackedSummaries {
	if !h.TotalKnown() || h.endpoint.Host != "" || h.shallow != nil || !h.query.BranchTraversal() || h.query.Follow ||
		len(rows) == 0 || len(rows) != len(h.ids) || ctx.Err() != nil {
		return nil
	}
	// Verify the representation before allocating. Unexpected rows simply
	// keep their ordinary cache entry, including all extra identity fields.
	count := 0
	for i := range rows {
		if i%1024 == 0 && ctx.Err() != nil {
			return nil
		}
		c := &rows[i]
		if !c.SummaryOnly || !c.originalSummary || c.Shallow || c.OID != h.ids[i] || c.identity != nil || c.commitTime != 0 {
			return nil
		}
		if !hasAdjacentParent(h.ids, i, c.Parents) {
			count++
		}
	}
	if ctx.Err() != nil {
		return nil
	}
	data := &PackedSummaries{ids: h.ids, rows: make([]packedSummary, len(rows)), exceptions: make([]packedParents, 0, count)}
	for i := range rows {
		if i%1024 == 0 && ctx.Err() != nil {
			return nil
		}
		c := &rows[i]
		data.rows[i] = packedSummary{c.Message, c.Author, c.Time}
		if !hasAdjacentParent(h.ids, i, c.Parents) {
			data.exceptions = append(data.exceptions, packedParents{i, slices.Clone(c.Parents)})
		}
	}
	if ctx.Err() != nil {
		return nil
	}
	return data
}

func hasAdjacentParent(ids []string, i int, parents []string) bool {
	return len(parents) == 1 && i+1 < len(ids) && parents[0] == ids[i+1]
}

// Expand returns independent rows. Small blocks share storage only across
// adjacent parents. Taking a single row cannot retain a whole history.
func (s *PackedSummaries) Expand(ctx context.Context) []Commit {
	if s == nil || ctx.Err() != nil {
		return nil
	}
	rows := make([]Commit, len(s.rows))
	next := s.exceptions
	var room []string
	for i := range rows {
		if i%1024 == 0 && ctx.Err() != nil {
			return nil
		}
		r := &s.rows[i]
		c := &rows[i]
		*c = Commit{OID: s.ids[i], SummaryOnly: true, originalSummary: true, Author: r.author, Message: r.title, Time: r.stamp}
		if len(next) > 0 && next[0].slot == i {
			c.Parents = slices.Clone(next[0].ids)
			next = next[1:]
			continue
		}
		if len(room) == 0 {
			room = make([]string, min(32, len(rows)-i))
		}
		room[0] = s.ids[i+1]
		c.Parents = room[:1:1]
		room = room[1:]
	}
	if ctx.Err() != nil {
		return nil
	}
	return rows
}
