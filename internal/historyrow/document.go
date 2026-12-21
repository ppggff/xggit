// Package historyrow freezes the data needed to format arbitrary rows in a virtual history table.
package historyrow

import (
	"maps"
	"regexp"
	"slices"

	"xggit/internal/gitread"
	"xggit/internal/graph"
)

// Document has no repository handle or callbacks. Individual edge and commit
// reads return independent values. It never exposes its backing rows or index.
type Document struct {
	locateHits       map[string]struct{}
	excludeHits      bool
	previews         map[string]gitread.Commit
	blocks           []map[string]gitread.Commit
	highlights       map[string]*regexp.Regexp
	layout           graph.Layout
	byOID            *graph.CommitIndex
	foldable, folded map[string]bool
	subject, author  *regexp.Regexp
}

// Freeze detaches mutable inputs, including the parents of each commit.
func Freeze(layout graph.Layout, foldable, folded map[string]bool, subject, author *regexp.Regexp) Document {
	layout = layout.CloneRows()
	rows := layout.Rows
	parents := 0
	for i := range rows {
		parents += len(rows[i].Commit.Parents)
	}
	commits := make([]gitread.Commit, len(rows))
	parentArena := make([]string, parents)
	for i := range rows {
		row := &rows[i]
		commits[i] = *row.Commit
		row.Commit = &commits[i]
		n := copy(parentArena, row.Commit.Parents)
		if row.Commit.Parents != nil {
			row.Commit.Parents = parentArena[:n:n]
		}
		parentArena = parentArena[n:]
	}
	return FromPublished(layout, graph.IndexRows(rows), foldable, folded, subject, author)
}

// FromPublished shares one immutable graph generation. The producer must
// replace rows, parent slices and the matching index together, never edit
// them in place. Fold choices and matchers remain independent of the graph.
func FromPublished(layout graph.Layout, byOID *graph.CommitIndex, foldable, folded map[string]bool, subject, author *regexp.Regexp) Document {
	d := Document{layout: layout, byOID: byOID, foldable: maps.Clone(foldable), folded: maps.Clone(folded)}
	if subject != nil {
		d.subject = subject.Copy()
	}
	if author != nil {
		d.author = author.Copy()
	}
	return d
}

func (d Document) Count() int                   { return len(d.layout.Rows) }
func (d Document) Index(oid string) (int, bool) { return d.byOID.Lookup(oid) }
func (d Document) OID(i int) string             { return d.layout.Rows[i].Commit.OID }
func (d Document) Commit(i int) gitread.Commit {
	c := *d.layout.Rows[i].Commit
	if c.SummaryOnly {
		if full, ok := d.previews[c.OID]; ok {
			c = full
		}
	}
	if c.SummaryOnly {
		for _, block := range d.blocks {
			if full, ok := block[c.OID]; ok {
				c = full
				break
			}
		}
	}
	c.Parents = slices.Clone(c.Parents)
	return c
}
func (d Document) Lane(i int) (string, int, int, bool, bool, bool) {
	r := &d.layout.Rows[i]
	return r.ColorKey(), r.Lane, d.layout.HiddenCount(i), r.Boundary, d.foldable[r.Commit.OID], d.folded[r.Commit.OID]
}
func ColorIndex(key string) int             { return graph.ColorIndex(key) }
func (d *Document) ColorSlot(i int) int     { return d.layout.ColorSlot(i) }
func (d Document) EdgeCount(i int) int      { return d.layout.EdgeCount(i) }
func (d Document) Edge(i, j int) graph.Edge { return d.layout.Edge(i, j) }
func (d *Document) EdgeWithTarget(i, j int) (graph.Edge, int) {
	return d.layout.EdgeWithTarget(i, j)
}
func (d Document) HasChildIndex() bool { return d.layout.HasChildIndex() }
func (d *Document) FirstRelatedChild(parent int, flags []uint8) int {
	return d.layout.FirstRelatedChild(parent, flags)
}
func (d Document) ParentLink(i int) (int, int, bool) {
	return d.layout.ParentLink(i)
}
func (d Document) Matches(text string, subject bool) [][]int {
	r := d.author
	if subject {
		r = d.subject
	}
	if r == nil {
		return nil
	}
	return r.FindAllStringIndex(text, -1)
}

// FirstMessageMatch avoids building all match ranges for a long commit body.
func (d Document) FirstMessageMatch(message string) (start, end int) {
	if d.subject != nil {
		if loc := d.subject.FindStringIndex(message); loc != nil {
			return loc[0], loc[1]
		}
	}
	return 0, 0
}

// WithLocate borrows one immutable scan result. Nil allows every row.
// A non-nil set lists the hits, or the non-hits when exclude is true.
func (d Document) WithLocate(hits map[string]struct{}, exclude bool, previews map[string]gitread.Commit) Document {
	d.locateHits, d.excludeHits, d.previews = hits, exclude, previews
	return d
}
func (d Document) Highlight(oid string) bool {
	if d.locateHits == nil {
		return true
	}
	_, ok := d.locateHits[oid]
	return ok != d.excludeHits
}

// WithSearch borrows immutable blocks. Rendering a frame never rebuilds the graph.
func (d Document) WithSearch(blocks []map[string]gitread.Commit, match map[string]*regexp.Regexp) Document {
	d.blocks = slices.Clone(blocks)
	d.highlights = match
	d.subject, d.author = match["subject"], match["author"]
	return d
}
func (d Document) FieldMatches(field, value string) [][]int {
	if m := d.highlights[field]; m != nil {
		return m.FindAllStringIndex(value, -1)
	}
	return nil
}
