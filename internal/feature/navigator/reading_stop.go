package navigator

import (
	"reflect"
	"slices"
	"xggit/internal/gitread"
	"xggit/internal/readtarget"
)

// ReadingStop owns the navigation-specific values. O is a live page
// identity, S an opaque checkpoint and W a published history window.
// Persistence continues to use SavedTrail, never these runtime handles.
type ReadingStop[O comparable, S any, W any] struct {
	SelectionRevision uint64         `json:"-"`
	HistoryGeneration uint64         `json:"-"`
	Saved             *S             `json:"-"`
	NeedsRestore      bool           `json:"-"`
	Commits           W              `json:"-"`
	Query             gitread.Query  `json:"-"`
	Start             int            `json:"-"`
	More              bool           `json:"-"`
	Page              O              `json:"-"`
	Commit            gitread.Commit `json:"-"`
	readtarget.ReadingTarget
	Selected []string `json:"-"`
	Cursor   string   `json:"-"`
	Parent   int      `json:"-"`
}

func (v ReadingStop[O, S, W]) Stop() Stop[O] {
	return Stop[O]{Page: v.Page, Commit: v.Commit.OID, Target: v.ReadingTarget, Start: v.Start, Query: v.Query}
}

type SavedReading struct {
	Commit, Cursor string
	Target         readtarget.ReadingTarget
	Query          gitread.Query
	Selected       []string
	Parent         int
}

func (v ReadingStop[O, S, W]) WithComparison(co gitread.Commit, parent int, selected []string) ReadingStop[O, S, W] {
	v.Commit, v.Parent = co, parent
	v.Selected = slices.Clone(selected)
	v.Cursor = co.OID
	return v
}

// A cold page can be a destination before the list or a file has loaded.
func (v ReadingStop[O, S, W]) Captured(saved S, reading SavedReading) ReadingStop[O, S, W] {
	v.Saved = &saved
	v = v.withReading(reading)
	v.Query, v.Start = reading.Query, reading.Query.Skip
	v.Selected = slices.Clone(reading.Selected)
	v.Cursor = VisitCursor(reading.Cursor, reading.Commit)
	return v
}
func (v ReadingStop[O, S, W]) Restored(reading SavedReading) ReadingStop[O, S, W] {
	v.Query = reading.Query.Clone()
	v = v.withReading(reading)
	v.Selected = append([]string(nil), reading.Selected...)
	return v
}
func (v ReadingStop[O, S, W]) Observed(current Stop[O], sameRows, more bool, generation, selection uint64, cursor string) bool {
	return sameRows && v.More == more && v.HistoryGeneration == generation && reflect.DeepEqual(v.Query, current.Query) &&
		v.Stop().SameTarget(current) && v.Start == current.Start && v.SelectionRevision == selection && v.Cursor == cursor
}

// withReading is the only destination installation for a saved stop.
func (v ReadingStop[O, S, W]) withReading(reading SavedReading) ReadingStop[O, S, W] {
	v.Commit.OID, v.ReadingTarget, v.Parent = reading.Commit, reading.Target, reading.Parent
	return v
}
