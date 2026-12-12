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
	rows             []graph.Row
	byOID            map[string]int
	foldable, folded map[string]bool
	subject, author  *regexp.Regexp
}

// Freeze detaches mutable inputs, including the parents of each commit.
func Freeze(rows []graph.Row, foldable, folded map[string]bool, subject, author *regexp.Regexp) Document {
	rows = slices.Clone(rows)
	byOID := make(map[string]int, len(rows))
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
		byOID[row.Commit.OID] = i
		n := copy(parentArena, row.Commit.Parents)
		if row.Commit.Parents != nil {
			row.Commit.Parents = parentArena[:n:n]
		}
		parentArena = parentArena[n:]
	}
	return FromPublished(rows, byOID, foldable, folded, subject, author)
}

// FromPublished shares one immutable graph generation. The producer must
// replace rows, parent slices and the matching index together, never edit
// them in place. Fold choices and matchers remain independent of the graph.
func FromPublished(rows []graph.Row, byOID map[string]int, foldable, folded map[string]bool, subject, author *regexp.Regexp) Document {
	d := Document{rows: rows, byOID: byOID, foldable: maps.Clone(foldable), folded: maps.Clone(folded)}
	if subject != nil {
		d.subject = subject.Copy()
	}
	if author != nil {
		d.author = author.Copy()
	}
	return d
}

func (d Document) Count() int                   { return len(d.rows) }
func (d Document) Index(oid string) (int, bool) { i, ok := d.byOID[oid]; return i, ok }
func (d Document) OID(i int) string             { return d.rows[i].Commit.OID }
func (d Document) Commit(i int) gitread.Commit {
	c := *d.rows[i].Commit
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
