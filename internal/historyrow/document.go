// Package historyrow freezes the data needed to format arbitrary rows in a virtual history table.
package historyrow

import (
	"maps"
	"regexp"
	"slices"

	"xggit/internal/gitread"
	"xggit/internal/graph"
)

// Document has no repository handle or callbacks. All mutable input containers
// are detached once. Individual edge and commit reads return independent values.
type Document struct {
	rows             []graph.Row
	byOID            map[string]int
	foldable, folded map[string]bool
	subject, author  *regexp.Regexp
}

func Freeze(rows []graph.Row, foldable, folded map[string]bool, subject, author *regexp.Regexp) Document {
	d := Document{rows: slices.Clone(rows), byOID: make(map[string]int, len(rows)), foldable: maps.Clone(foldable), folded: maps.Clone(folded)}
	if subject != nil {
		d.subject = subject.Copy()
	}
	if author != nil {
		d.author = author.Copy()
	}
	parents := 0
	for i := range rows {
		parents += len(rows[i].Commit.Parents)
	}
	parentArena := make([]string, parents)
	for i := range d.rows {
		row := &d.rows[i]
		d.byOID[row.Commit.OID] = i
		n := copy(parentArena, row.Commit.Parents)
		if row.Commit.Parents != nil {
			row.Commit.Parents = parentArena[:n:n]
		}
		parentArena = parentArena[n:]
	}
	return d
}
func (d Document) Count() int                   { return len(d.rows) }
func (d Document) Index(oid string) (int, bool) { i, ok := d.byOID[oid]; return i, ok }
func (d Document) OID(i int) string             { return d.rows[i].Commit.OID }
func (d Document) Commit(i int) gitread.Commit {
	c := d.rows[i].Commit
	c.Parents = slices.Clone(c.Parents)
	return c
}
func (d Document) Lane(i int) (string, int, int, bool, bool, bool) {
	r := &d.rows[i]
	return r.ColorKey, r.Lane, r.Hidden, r.Boundary, d.foldable[r.Commit.OID], d.folded[r.Commit.OID]
}
func (d Document) EdgeCount(i int) int      { return d.rows[i].EdgeCount() }
func (d Document) Edge(i, j int) graph.Edge { return d.rows[i].Edge(j) }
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
