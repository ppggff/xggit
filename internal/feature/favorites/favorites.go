// Package favorites changes the objects that the user has marked in a
// repository: which there are, and the order that the user gives them.
package favorites

import (
	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

// Host is what favorites need from the application. It is bound to the
// repository that a command names.
type Host interface {
	feature.Host
	// Ready says why the repository cannot be changed now.
	Ready() error
	// Guard is empty once the repository is closed.
	Guard() cmdkernel.Guard
	Favorites() []bookmark.Bookmark
	// Listed is what the sidebar of the repository shows of them.
	Listed() Listing
	// Label names an object that came without a name.
	Label(target string) string
	// Save writes the change together with the session, so that a restart finds
	// both or neither. Installing it also offers to undo it.
	Save(*cmdexec.Execution, Change) (install func(), err error)
	// Settle writes the session after the change has been published.
	Settle() error
}

// Listing is the favorites as the sidebar sorts and filters them.
type Listing struct {
	Items   []bookmark.Bookmark
	Visible []int // the places of those that the sidebar shows
	// Before and After describe the sidebar for the receipt of a change that
	// makes it show the order of the user.
	Before, After cmdkernel.FactValue
}

// Change is what a command does to the favorites of a repository.
type Change struct {
	List []bookmark.Bookmark
	// Arranged says that the user has given them an order.
	Arranged bool
	// Undo is nil when the change cannot be undone.
	Undo *Undo
}

// Undo says how it was before.
type Undo struct {
	Bookmark bookmark.Bookmark
	Present  bool
	Index    int
}

// Summary is one object among the favorites, in receipts.
type Summary struct {
	Kind    string `json:"kind"`
	Target  string `json:"target"`
	Path    string `json:"path,omitempty"`
	Present bool   `json:"present"`
	Index   int    `json:"index"`
	Count   int    `json:"count"`
	Key     string `json:"key"`
}

var FavoriteFact = cmdkernel.NewFact[Summary](240, "favorite")

func Describe(list []bookmark.Bookmark, b bookmark.Bookmark) *Summary {
	i := bookmark.Index(list, b)
	return &Summary{Kind: b.Kind, Target: b.Target, Path: b.Path, Present: i >= 0, Index: i, Count: len(list), Key: cmdkernel.Key(list)}
}

// Item is one favorite in ui.state.
type Item struct {
	Kind   string `json:"kind"`
	Target string `json:"target"`
	Path   string `json:"path,omitempty"`
	Name   string `json:"name"`
	Index  int    `json:"index"`
}

// Report is the favorites of a repository in ui.state.
type Report struct {
	Count   int    `json:"count"`
	Key     string `json:"key"`
	Items   []Item `json:"items"`
	Omitted int    `json:"omitted"`
}

const reported = 128

func NewReport(list []bookmark.Bookmark) *Report {
	v := &Report{Count: len(list), Key: cmdkernel.Key(list), Items: make([]Item, 0, min(reported, len(list)))}
	for i, b := range list[:min(reported, len(list))] {
		v.Items = append(v.Items, Item{Kind: b.Kind, Target: b.Target, Path: b.Path, Name: b.Label, Index: i})
	}
	v.Omitted = v.Count - len(v.Items)
	return v
}

// Asks reports whether the form of a command shows an argument, given the
// others. Only files have a path.
func Asks(argument string, values map[string]string) bool {
	return argument != "path" || values["kind"] == "file" || values["kind"] == "blame"
}
