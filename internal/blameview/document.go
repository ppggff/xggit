// Package blameview contains detached, immutable values for the Blame UI.
package blameview

import (
	"slices"

	"github.com/egoist/mygo/ui/editor"
)

type Row struct {
	Line                                                int
	OID, Author, Email, Committer, CommitterEmail, Text string
	AuthorMenu, CommitterMenu                           string
	Continued, Navigable                                bool
	Tokens                                              []editor.Token
}
type DocumentValues struct{ ID, Path, Revision string }
type Document struct {
	values DocumentValues
	rows   []Row
}

func NewDocument(values DocumentValues, rows []Row) Document {
	out := Document{values: values, rows: slices.Clone(rows)}
	for i := range out.rows {
		out.rows[i].Tokens = slices.Clone(rows[i].Tokens)
	}
	return out
}
func (d Document) Values() DocumentValues { return d.values }

// WithValues names the same rows differently.
func (d Document) WithValues(values DocumentValues) Document {
	d.values = values
	return d
}
func (d Document) Len() int { return len(d.rows) }
func (d Document) Row(index int) (Row, bool) {
	if index < 0 || index >= len(d.rows) {
		return Row{}, false
	}
	row := d.rows[index]
	row.Continued = false
	if index > 0 && row.Navigable && row.OID != "" {
		prev := d.rows[index-1]
		row.Continued = prev.Navigable && prev.OID == row.OID && prev.Author == row.Author && row.Line == prev.Line+1
	}
	row.Tokens = slices.Clone(row.Tokens)
	return row, true
}
